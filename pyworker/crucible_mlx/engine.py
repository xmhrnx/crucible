"""Runs jobs with mflux: builds the model for a load (and again when the
job's LoRAs change, since mflux applies them when it builds the model),
generates with progress from a step callback, and stops between steps on
cancel."""
import gc
import os
import platform
import time

from . import loras as lora_files
from . import models
from .protocol import ns


class Canceled(Exception):
    pass


def lora_cache_dir():
    """Where rewritten LoRA files go (see loras.py)."""
    if os.environ.get("CRUCIBLE_LORA_CACHE"):
        return os.environ["CRUCIBLE_LORA_CACHE"]
    if platform.system() == "Darwin":
        return os.path.expanduser("~/Library/Caches/Crucible/mlx-loras")
    return os.path.join(os.path.expanduser("~"), ".cache", "crucible", "mlx-loras")


def check_folder(folder):
    """Fails with a clear message for a folder mflux can't load, before
    mflux fails somewhere inside its loader."""
    if not os.path.isdir(folder):
        raise ValueError("model folder %s doesn't exist" % folder)
    def has_weights(sub):
        path = os.path.join(folder, sub)
        return os.path.isdir(path) and any(
            n.endswith(".safetensors") and not n.startswith("._") for n in os.listdir(path))

    missing = [d + "/" for d in ("transformer", "text_encoder", "vae") if not has_weights(d)]
    if missing:
        raise ValueError("%s isn't a complete mflux model folder: no .safetensors files in %s (mflux loads the "
                         "diffusers layout that mflux-save writes and Hugging Face repos have)" % (folder, ", ".join(missing)))


class StepReporter:
    """mflux step callback: reports progress and stops a canceled job by
    raising KeyboardInterrupt, which mflux turns into a clean stop."""

    def __init__(self, engine):
        self.engine = engine

    def call_before_loop(self, seed, prompt, latents, config, **_):
        e = self.engine
        e.step, e.total = 0, int(getattr(config.time_steps, "total", 0) or config.num_inference_steps)
        e.phase = "sampling"
        e.last = time.monotonic()
        e.emitter.emit({"id": e.req, "type": "progress", "step": 0, "total": e.total, "phase": "sample"})
        if e.canceled:
            raise KeyboardInterrupt

    def call_in_loop(self, t, seed, prompt, latents, config, time_steps):
        e = self.engine
        now = time.monotonic()
        e.timings["steps"].append(ns(now - e.last))
        e.last = now
        e.step += 1
        e.emitter.emit({"id": e.req, "type": "progress", "step": e.step, "total": e.total, "phase": "sample"})
        if e.canceled:
            raise KeyboardInterrupt

    def call_after_loop(self, seed, prompt, latents, config):
        e = self.engine
        e.phase = "decoding"
        e.emitter.emit({"id": e.req, "type": "progress", "step": 0, "total": 0, "phase": "decode"})

    def call_interrupt(self, t, seed, prompt, latents, config, time_steps):
        pass


class Engine:
    def __init__(self, emitter):
        self.emitter = emitter
        self.spec = None
        self.model = None
        self.loras = None
        self.req = None
        self.phase = ""
        self.canceled = False
        self.step = self.total = 0
        self.last = 0.0
        self.timings = {}

    # --- info --------------------------------------------------------------

    def device_name(self):
        try:
            import mlx.core as mx
            info = mx.device_info() if hasattr(mx, "device_info") else mx.metal.device_info()
            name = info.get("device_name") or info.get("architecture") or ""
            return "MLX · " + (name or str(mx.default_device()))
        except Exception:
            return "MLX · " + platform.machine()

    def memory(self):
        try:
            import mlx.core as mx
            used = mx.get_active_memory() + mx.get_cache_memory()
            info = mx.device_info() if hasattr(mx, "device_info") else mx.metal.device_info()
            total = int(info.get("memory_size") or info.get("max_recommended_working_set_size") or 0)
            return {"mem_used": int(used), "mem_total": total, "mem_known": total > 0}
        except Exception:
            return {"mem_known": False}

    # --- load --------------------------------------------------------------

    def load(self, req_id, spec):
        arch = spec.get("architecture", "")
        if arch not in models.DEFAULT_ALIAS:
            raise ValueError("the MLX backend runs %s, not %s" % (", ".join(models.ARCHITECTURES), arch))
        self.unload()
        self.spec = spec
        self.req = req_id
        self._build(req_id, [])

    def _build(self, req_id, loras):
        from mflux.models.common.config.model_config import ModelConfig

        spec = self.spec
        arch = spec["architecture"]
        options = spec.get("options") or {}
        files = spec.get("files") or {}
        folder = (files.get("model") or files.get("diffusion_model") or [None])[0]
        alias = options.get("mlx_model") or models.DEFAULT_ALIAS[arch]
        base = options.get("mlx_base_model") or None
        if folder:
            check_folder(folder)
            # The folder says which model it is; for Qwen Image that decides
            # between the 2.1 classes and the first ones, which can't load
            # each other's weights.
            found = models.folder_alias(folder)
            if found and (not options.get("mlx_model") or
                          models.qwen_version(found) != models.qwen_version(alias)):
                if options.get("mlx_model") and found != alias:
                    self.emitter.log(req_id, "warn", "the model folder holds %s, not %s; loading it as %s" % (found, alias, found))
                alias = found
        elif "/" in alias:
            folder = alias  # a Hugging Face repo id: mflux downloads it
        config = ModelConfig.from_name(model_name=alias, base_model=base)
        cls = models.model_class(arch, config.model_name)
        quantize = int(options.get("quantize") or 0) or None
        where = folder or config.model_name
        self.emitter.emit({"id": req_id, "type": "loading", "component": "model"})
        self.emitter.log(req_id, "info", "loading %s with mflux (%s%s%s)" % (
            cls.__name__, where, ", %d-bit" % quantize if quantize else "",
            ", %d LoRA(s)" % len(loras) if loras else ""))
        t = time.monotonic()
        kwargs = {"quantize": quantize, "model_path": folder, "model_config": config}
        if loras:
            paths = [l["path"] for l in loras]
            if cls.__name__.startswith("QwenImage21"):
                paths = [lora_files.for_qwen21(path, lora_cache_dir(), lambda m: self.emitter.log(req_id, "info", m))
                         for path in paths]
            kwargs["lora_paths"] = paths
            kwargs["lora_scales"] = [float(l.get("strength", 1.0)) for l in loras]
        # Set only once built: a failed build leaves no model, and the next
        # job builds again instead of finding None.
        self.model, self.loras = None, None
        model = cls(**kwargs)
        model.callbacks.register(StepReporter(self))
        self.model, self.loras = model, loras
        self.emitter.log(req_id, "info", "loaded in %.1fs" % (time.monotonic() - t))

    def unload(self):
        self.model, self.loras = None, None
        gc.collect()
        try:
            import mlx.core as mx
            mx.clear_cache()
        except Exception:
            pass

    # --- generate ----------------------------------------------------------

    def generate(self, req_id, p, out_dir):
        if self.spec is None:
            raise RuntimeError("no model loaded")
        from mflux.utils.exceptions import StopImageGenerationException

        self.req, self.canceled = req_id, False
        start = time.monotonic()
        self.timings = {"load": 0, "text_encode": 0, "steps": [], "vae_decode": 0, "total": 0, "peak_memory": 0}
        loras = [{"path": l["path"], "strength": l.get("strength", 1.0)} for l in (p.get("loras") or [])]
        if self.model is None or loras != (self.loras or []):
            t = time.monotonic()
            self.model = None
            self.unload_cache()
            self._build(req_id, loras)
            self.timings["load"] = ns(time.monotonic() - t)
        notes = set()
        seed = int(p.get("seed") or 0)
        count = max(1, int(p.get("batch_count") or 1))
        cls_name = type(self.model).__name__
        paths = []
        for i in range(count):
            kw = models.generate_kwargs(cls_name, p, seed + i, notes)
            for n in sorted(notes):
                self.emitter.log(req_id, "warn", n)
            notes.clear()
            self.phase = "encoding the prompt"
            self.emitter.emit({"id": req_id, "type": "progress", "step": 0, "total": 0, "phase": "encode"})
            try:
                result = self.model.generate_image(**kw)
            except (StopImageGenerationException, KeyboardInterrupt):
                raise Canceled()
            if self.canceled:
                raise Canceled()
            path = os.path.join(out_dir, "%s-%d.png" % (req_id, i))
            result.image.save(path)
            paths.append(path)
        self.timings["total"] = ns(time.monotonic() - start)
        try:
            import mlx.core as mx
            self.timings["peak_memory"] = int(mx.get_peak_memory())
        except Exception:
            pass
        return paths, self.timings

    def unload_cache(self):
        gc.collect()
        try:
            import mlx.core as mx
            mx.clear_cache()
        except Exception:
            pass

    # --- cancel ------------------------------------------------------------

    def interrupt(self):
        self.canceled = True
