"""Worker entry point: python -m crucible_torch --comfy DIR --gguf-parent DIR

Requests arrive one JSON object per line on stdin. hello, memory and
cancel are answered on the reader thread; load, unload and generate run one
at a time on a work thread, so a cancel can interrupt them.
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
    ap.add_argument("--comfy", required=True, help="ComfyUI checkout (its comfy/ engine is used, nothing else)")
    ap.add_argument("--gguf-parent", required=True, help="folder holding the comfyui_gguf package")
    ap.add_argument("--version", default="", help="version string reported to the app")
    opts = ap.parse_args()

    emitter = Emitter()
    logging.basicConfig(level=logging.INFO, stream=sys.stderr, format="%(message)s")
    sys.path[:0] = [opts.comfy, opts.gguf_parent]
    sys.argv = sys.argv[:1]  # ComfyUI's argument parser must not see ours

    from .startup import prepare
    prepare()

    import torch
    from .engine import Engine
    import comfy.model_management as mm

    if os.environ.get("CRUCIBLE_ENGINE_PROBE") == "1":
        import torchvision
        import comfyui_gguf.nodes
        from . import conditioning, loading
        if torch.__version__.split("+")[0] != opts.version.split()[-1]:
            raise RuntimeError("Resolved PyTorch version does not match the requested version")
        if os.path.exists(os.path.join(os.path.dirname(opts.comfy), "..", "cuda")) and not torch.cuda.is_available():
            raise RuntimeError("CUDA is unavailable in the candidate PyTorch build")
        torch.ones(1, device=mm.get_torch_device()).sum().item()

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
            except mm.InterruptProcessingException:
                emitter.emit({"id": rid, "type": "canceled"})
            except Exception as e:
                traceback.print_exc(file=sys.stderr)
                if mm.is_oom(e):
                    # MPS reports this as a plain RuntimeError; is_oom knows both.
                    from . import memory
                    where = engine.phase or req.get("type")
                    emitter.error(rid, req.get("type"), "out of memory while %s: %s · %s" % (
                        where, str(e).split("\n")[0], memory.snapshot()))
                    mm.unload_all_models()
                    engine.loaded = None
                    mm.soft_empty_cache()
                else:
                    emitter.error(rid, req.get("type"), "%s: %s" % (type(e).__name__, e))
            finally:
                current["id"] = None
                engine.phase = ""
                mm.interrupt_current_processing(False)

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
            emitter.emit({"id": rid, "type": "ready", "protocol": PROTOCOL_VERSION, "backend": "torch",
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
    # The app quit, closed stdin or asked to stop: stop now and free the GPU.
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
