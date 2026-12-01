"""Runs jobs with ComfyUI's engine: load components, encode, sample with
ComfyUI's samplers, decode. Mirrors nodes.common_ksampler, with progress,
previews and timings reported to the app."""
import gc
import os
import time

import torch

import comfy.model_management as mm
import comfy.sample
import comfy.samplers
import comfy.utils
import latent_preview
import nodes
from comfy.cli_args import LatentPreviewMethod, args

from . import conditioning, hires, images, loading, memory, names
from .protocol import ns

args.preview_method = LatentPreviewMethod.Latent2RGB


class Canceled(Exception):
    pass


class Engine:
    def __init__(self, emitter):
        self.emitter = emitter
        self.loaded = None
        self.spec = None
        self.phase = ""
        self.device = mm.get_torch_device()
        self.upscalers = {}

    # --- info --------------------------------------------------------------

    def device_name(self):
        return mm.get_torch_device_name(self.device)

    def memory(self):
        total = mm.get_total_memory(self.device)
        free = mm.get_free_memory(self.device)
        return {"mem_used": int(total - free), "mem_total": int(total), "mem_known": True}

    # --- load --------------------------------------------------------------

    def load(self, req_id, spec):
        self.unload()
        self.emitter.log(req_id, "info", "loading %s with ComfyUI's engine" % spec.get("architecture"))

        def on_component(name):
            self.emitter.emit({"id": req_id, "type": "loading", "component": name})
            self.emitter.log(req_id, "info", "loading " + name)

        self.loaded = loading.load(spec, on_component)
        self.spec = spec
        self.emitter.log(req_id, "info", "loaded · " + memory.snapshot())

    def unload(self):
        self.loaded, self.spec = None, None
        mm.unload_all_models()
        gc.collect()
        mm.soft_empty_cache()

    # --- generate ----------------------------------------------------------

    def generate(self, req_id, p, out_dir):
        if self.loaded is None:
            raise RuntimeError("no model loaded")
        emit = self.emitter.emit
        start = time.monotonic()
        timings = {"load": 0, "text_encode": 0, "steps": [], "vae_decode": 0, "total": 0, "peak_memory": 0}
        if torch.cuda.is_available():
            torch.cuda.reset_peak_memory_stats()
        arch = self.spec.get("architecture", "")
        options = self.spec.get("options") or {}

        model, clip = loading.apply_loras(self.loaded.model, self.loaded.clip, p.get("loras"))

        self.phase = "encoding the prompt and images"
        emit({"id": req_id, "type": "progress", "step": 0, "total": 0, "phase": "encode"})
        t = time.monotonic()
        plan = conditioning.build(arch, model, clip, self.loaded.vae, p, options.get("model_args", ""))
        timings["text_encode"] = ns(time.monotonic() - t)
        # On unified memory (Apple GPUs) ComfyUI keeps the text encoder
        # resident while sampling and both models while decoding; with
        # MiniMax's 32B encoder that runs out of memory. Release each model
        # after its phase, as stable-diffusion.cpp does.
        self._release_on_mps(req_id, "encoding")
        refs = p.get("ref_images") or []
        self.emitter.log(req_id, "info", "encoded in %.1fs · latent %s · %d reference image(s) · %s" % (
            time.monotonic() - t, tuple(plan.latent["samples"].shape), len(refs), memory.snapshot()))
        self._check_interrupt()

        steps = int(p.get("sample_steps") or 20)
        sampler, note = names.sampler(p.get("sample_method"), comfy.samplers.KSampler.SAMPLERS)
        if note:
            self.emitter.log(req_id, "warn", note)
        scheduler, note = names.scheduler(p.get("scheduler"), comfy.samplers.KSampler.SCHEDULERS)
        if note:
            self.emitter.log(req_id, "warn", note)
        seed = int(p.get("seed") or 0) & 0xFFFFFFFFFFFFFFFF
        count = max(1, int(p.get("batch_count") or 1))
        previewer = latent_preview.get_previewer(plan.model.load_device, plan.model.model.latent_format)
        paths = []
        sigmas = p.get("sigmas") or None
        hr = p.get("hires") or {}
        for i in range(count):
            samples = self._sample(req_id, plan, plan.latent, steps, sampler, scheduler, seed + i, plan.denoise, sigmas,
                                   previewer, out_dir, timings, stages=self._stages(req_id, p, sampler, plan.cfg))
            if hr.get("enabled"):
                samples = self._hires(req_id, plan, samples, hr, steps, sampler, scheduler, seed + i, previewer, out_dir, timings)
            self._release_on_mps(req_id, "sampling")
            self.phase = "decoding"
            emit({"id": req_id, "type": "progress", "step": 0, "total": 0, "phase": "decode"})
            t = time.monotonic()
            decoded = nodes.VAEDecode().decode(self.loaded.vae, samples)[0]
            if decoded.dim() == 5:
                decoded = decoded.reshape(-1, *decoded.shape[-3:])
            timings["vae_decode"] += ns(time.monotonic() - t)
            self.emitter.log(req_id, "info", "decoded in %.1fs · %s" % (time.monotonic() - t, memory.snapshot()))
            for j in range(decoded.shape[0]):
                path = os.path.join(out_dir, "%s-%d.png" % (req_id, len(paths)))
                images.save(decoded[j], path)
                paths.append(path)
        timings["total"] = ns(time.monotonic() - start)
        if torch.cuda.is_available():
            timings["peak_memory"] = int(torch.cuda.max_memory_allocated())
        return paths, timings

    def _hires(self, req_id, plan, samples, hr, steps, sampler, scheduler, seed, previewer, out_dir, timings):
        """The highres-fix pass on one image's latent."""
        self.phase = "upscaling"
        emit = self.emitter.emit
        emit({"id": req_id, "type": "progress", "step": 0, "total": 0, "phase": "decode"})
        t = time.monotonic()
        latent = hires.upscale(samples, self.loaded.vae, hr, self.upscalers)
        h, w = latent["samples"].shape[-2:]
        self.emitter.log(req_id, "info", "highres pass: %s upscale to %dx%d in %.1fs" % (
            hr.get("upscaler") or "latent", w * 8, h * 8, time.monotonic() - t))
        strength = float(hr.get("strength") or hires.DEFAULT_STRENGTH)
        return self._sample(req_id, plan, latent, int(hr.get("steps") or steps), sampler, scheduler, seed, strength,
                            hr.get("sigmas") or None, previewer, out_dir, timings)

    def _stages(self, req_id, p, sampler, cfg):
        """The job's sampling stages as (start, last, cfg, sampler) parts of
        one schedule, as ComfyUI's KSamplerAdvanced pairs split it."""
        stages = p.get("stages") or []
        parts, start = [], 0
        for k, st in enumerate(stages):
            name = sampler
            if st.get("sample_method"):
                name, note = names.sampler(st["sample_method"], comfy.samplers.KSampler.SAMPLERS)
                if note:
                    self.emitter.log(req_id, "warn", note)
            last = st.get("until_step") if k < len(stages) - 1 else None
            parts.append((start, last, float(st.get("cfg_scale") or cfg), name))
            start = last
        return parts or [(None, None, cfg, sampler)]

    def _sample(self, req_id, plan, latent, steps, sampler, scheduler, seed, denoise, sigmas, previewer, out_dir, timings,
                stages=None):
        """Samples one latent with the scheduler's schedule at denoise, or
        with explicit sigmas, in stages when the job has them: later stages
        continue from the previous one's noisy latent without new noise."""
        emit = self.emitter.emit
        latent_image = comfy.sample.fix_empty_latent_channels(
            plan.model, latent["samples"], latent.get("downscale_ratio_spacial"), latent.get("downscale_ratio_temporal"))
        noise = comfy.sample.prepare_noise(latent_image, seed, latent.get("batch_index"))
        self.phase = "sampling"
        state = {"last": time.monotonic(), "preview": 0}
        emit({"id": req_id, "type": "progress", "step": 0, "total": steps, "phase": "sample"})

        def callback(step, x0, x, total_steps):
            now = time.monotonic()
            timings["steps"].append(ns(now - state["last"]))
            state["last"] = now
            emit({"id": req_id, "type": "progress", "step": step + 1, "total": total_steps, "phase": "sample"})
            if step == 0:
                self.emitter.log(req_id, "info", "first step %.1fs · %s" % (timings["steps"][-1] / 1e9, memory.snapshot()))
            if previewer is not None and x0 is not None:
                try:
                    if getattr(x0, "is_nested", False):
                        x0 = x0.tensors[0]
                    img = previewer.decode_latent_to_preview(x0)
                    state["preview"] += 1
                    path = os.path.join(out_dir, "%s-preview-%d.png" % (req_id, state["preview"] % 2))
                    img.save(path, compress_level=1)
                    emit({"id": req_id, "type": "preview", "path": path})
                except Exception:
                    pass

        custom = torch.FloatTensor(sigmas) if sigmas else None
        if custom is not None:
            steps = len(sigmas) - 1
        parts = stages or [(None, None, plan.cfg, sampler)]
        samples = latent_image
        for k, (first_step, last_step, cfg, name) in enumerate(parts):
            samples = comfy.sample.sample(
                plan.model, noise if k == 0 else torch.zeros_like(noise), steps, cfg, name, scheduler,
                plan.positive, plan.negative, samples, denoise=denoise, start_step=first_step, last_step=last_step,
                force_full_denoise=len(parts) > 1 and k == len(parts) - 1, noise_mask=latent.get("noise_mask"),
                sigmas=None if custom is None else custom.clone(), callback=callback, disable_pbar=True, seed=seed)
        out = {k: v for k, v in latent.items() if k not in ("downscale_ratio_spacial", "downscale_ratio_temporal")}
        out["samples"] = samples
        return out

    def _release_on_mps(self, req_id, after):
        """Frees the Apple GPU between phases. Tensors in reference cycles
        (ComfyUI's patchers and closures make them) aren't freed until the
        garbage collector runs, so it runs before the cache is emptied, as
        ComfyUI's server does after each prompt. Memory still held after
        that is reported with what holds it."""
        if self.device.type != "mps":
            return
        mm.unload_all_models()
        gc.collect()
        mm.soft_empty_cache()
        held = torch.mps.current_allocated_memory()
        if held > 4 * memory.GB:
            self.emitter.log(req_id, "warn", "%.1f GB still on the GPU after %s: %s" % (
                held / memory.GB, after, memory.largest_mps_tensors()))

    # --- cancel ------------------------------------------------------------

    @staticmethod
    def interrupt():
        mm.interrupt_current_processing(True)

    @staticmethod
    def _check_interrupt():
        mm.throw_exception_if_processing_interrupted()
