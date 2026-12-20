"""Worker entry point: python -m crucible_mlx [--version V]

Requests arrive one JSON object per line on stdin. hello, memory and
cancel are answered on the reader thread; load, unload and generate run one
at a time on a work thread, so a cancel can stop them between steps.
"""
import argparse
import json
import logging
import os
import queue
import sys
import threading
import traceback

from .protocol import PROTOCOL_VERSION, Emitter


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--version", default="", help="version string reported to the app")
    opts = ap.parse_args()

    emitter = Emitter()
    logging.basicConfig(level=logging.INFO, stream=sys.stderr, format="%(message)s")
    os.environ.setdefault("TQDM_DISABLE", "1")

    from .engine import Canceled, Engine

    if os.environ.get("CRUCIBLE_ENGINE_PROBE") == "1":
        from importlib.metadata import version
        import mlx.core as mx
        from mflux.models.common.config.model_config import ModelConfig
        from mflux.utils.exceptions import StopImageGenerationException
        from .models import DEFAULT_ALIAS, model_class
        if version("mflux") != opts.version.split()[-1]:
            raise RuntimeError("Resolved mflux version does not match the requested version")
        for arch, alias in DEFAULT_ALIAS.items():
            model_class(arch, alias)
            if arch.startswith("qwen"):
                model_class(arch, "qwen-image-2.1")
        mx.eval(mx.ones((1,)) + 1)

    engine = Engine(emitter)
    work = queue.Queue()
    current = {"id": None}

    def worker():
        while True:
            req = work.get()
            if req is None:
                return
            rid = req.get("id")
            current["id"] = rid
            try:
                run(engine, emitter, req)
            except Canceled:
                emitter.emit({"id": rid, "type": "canceled"})
            except MemoryError as e:
                emitter.error(rid, req.get("type"), "out of memory while %s: %s" % (engine.phase or req.get("type"), e))
                engine.unload()
            except Exception as e:
                traceback.print_exc(file=sys.stderr)
                emitter.error(rid, req.get("type"), "%s: %s" % (type(e).__name__, e))
            finally:
                current["id"] = None
                engine.phase = ""
                engine.canceled = False

    threading.Thread(target=worker, daemon=True).start()

    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
        except ValueError as e:
            emitter.error("", "bad_request", str(e))
            continue
        kind, rid = req.get("type"), req.get("id")
        if kind == "hello":
            if req.get("protocol") != PROTOCOL_VERSION:
                emitter.error(rid, "protocol_mismatch",
                              "UI speaks protocol %s, worker speaks %d" % (req.get("protocol"), PROTOCOL_VERSION), fatal=True)
                continue
            emitter.emit({"id": rid, "type": "ready", "protocol": PROTOCOL_VERSION, "backend": "mlx",
                          "device": engine.device_name(), "sdcpp_commit": opts.version, "can_cancel": True})
        elif kind == "memory":
            emitter.emit(dict(id=rid, type="memory", **engine.memory()))
        elif kind == "cancel":
            if req.get("target") and req.get("target") == current["id"]:
                engine.interrupt()
        elif kind == "shutdown":
            break
        elif kind in ("load", "unload", "generate"):
            work.put(req)
        else:
            emitter.error(rid, "bad_request", "unknown request " + str(kind))
    engine.interrupt()
    os._exit(0)


def run(engine, emitter, req):
    rid, kind = req.get("id"), req.get("type")
    if kind == "load":
        engine.load(rid, req.get("load") or {})
        emitter.emit({"id": rid, "type": "loaded"})
    elif kind == "unload":
        engine.unload()
        emitter.emit({"id": rid, "type": "unloaded"})
    elif kind == "generate":
        out_dir = req.get("out_dir") or "."
        os.makedirs(out_dir, exist_ok=True)
        params = req.get("params") or {}
        paths, timings = engine.generate(rid, params, out_dir)
        emitter.emit({"id": rid, "type": "result", "paths": paths, "seed": params.get("seed"), "timings": timings})


if __name__ == "__main__":
    main()
