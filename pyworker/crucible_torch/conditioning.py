"""Builds conditioning and the starting latent per architecture, with the
same ComfyUI node functions its reference workflows (blueprints/) use."""
import nodes
import comfy_extras.nodes_cfg as nodes_cfg
import comfy_extras.nodes_edit_model as nodes_edit
import comfy_extras.nodes_flux as nodes_flux
import comfy_extras.nodes_minimax_h3 as nodes_minimax
import comfy_extras.nodes_model_advanced as nodes_advanced
import comfy_extras.nodes_qwen as nodes_qwen
import comfy_extras.nodes_sd3 as nodes_sd3

from . import images


def _out(result):
    """The outputs of a node function, old-style tuple or NodeOutput."""
    return result.result if hasattr(result, "result") else result


def _text(clip, text):
    return _out(nodes.CLIPTextEncode().encode(clip, text or ""))[0]


def _zero(cond):
    return _out(nodes.ConditioningZeroOut().zero_out(cond))[0]


def _empty_latent(arch, width, height):
    if arch in ("sd1", "sdxl"):
        return _out(nodes.EmptyLatentImage().generate(width, height, 1))[0]
    return _out(nodes_sd3.EmptySD3LatentImage.execute(width, height, 1))[0]


def _encode(vae, image):
    return _out(nodes.VAEEncode().encode(vae, image))[0]


def _aura_shift(model, shift):
    return _out(nodes_advanced.ModelSamplingAuraFlow().patch_aura(model, shift))[0]


class Plan:
    """What to sample: model (possibly patched), conditioning, latent, cfg,
    and denoise strength."""

    def __init__(self, model, positive, negative, latent, cfg, denoise=1.0):
        self.model, self.positive, self.negative = model, positive, negative
        self.latent, self.cfg, self.denoise = latent, cfg, denoise


def build(arch, model, clip, vae, p, model_args=""):
    width, height = int(p.get("width") or 1024), int(p.get("height") or 1024)
    prompt, negative = p.get("prompt", ""), p.get("negative_prompt", "")
    cfg = float(p.get("cfg_scale") or 1.0)
    refs = p.get("ref_images") or []
    shift = float(p.get("flow_shift") or 0)

    if arch == "minimax-h3-image":
        pics = {"image_%d" % (i + 1): images.load(path) for i, path in enumerate(refs)}
        out = _out(nodes_minimax.MiniMaxH3ImageConditioning.execute(clip, prompt, width, height, vae=vae, images=pics or None))
        positive, latent = out[0], out[1]
        return Plan(model, positive, _zero(positive), latent, cfg)

    if arch == "qwen-image-edit":
        pics = [images.load(path) for path in refs[:3]]
        args = {"image%d" % (i + 1): img for i, img in enumerate(pics)}
        positive = _out(nodes_qwen.TextEncodeQwenImageEditPlus.execute(clip, prompt, vae=vae, **args))[0]
        neg = _out(nodes_qwen.TextEncodeQwenImageEditPlus.execute(clip, negative, vae=vae, **args))[0]
        if "qwen_image_zero_cond_t=true" in (model_args or ""):
            positive = _out(nodes_flux.FluxKontextMultiReferenceLatentMethod.execute(positive, "index_timestep_zero"))[0]
            neg = _out(nodes_flux.FluxKontextMultiReferenceLatentMethod.execute(neg, "index_timestep_zero"))[0]
            model = _out(nodes_cfg.CFGNorm.execute(model, 1.0))[0]
        model = _aura_shift(model, shift or 3.1)
        return Plan(model, positive, neg, _empty_latent(arch, width, height), cfg)

    if arch == "qwen-image":
        model = _aura_shift(model, shift or 3.1)
        return Plan(model, _text(clip, prompt), _text(clip, negative), _empty_latent(arch, width, height), cfg)

    if arch in ("flux-dev", "flux-kontext"):
        positive = _text(clip, prompt)
        for path in refs:
            ref = _encode(vae, images.load(path))
            positive = _out(nodes_edit.ReferenceLatent.execute(positive, ref))[0]
        guidance = float(p.get("guidance") or (2.5 if arch == "flux-kontext" else 3.5))
        positive = _out(nodes_flux.FluxGuidance.execute(positive, guidance))[0]
        return Plan(model, positive, _zero(positive), _latent_or_init(arch, vae, p, width, height), cfg, _denoise(p))

    # sd1, sdxl, sd3 and anything else: plain text encoding.
    return Plan(model, _text(clip, prompt), _text(clip, negative), _latent_or_init(arch, vae, p, width, height), cfg, _denoise(p))


def _denoise(p):
    if p.get("init_image"):
        return float(p.get("strength") or 0.75)
    return 1.0


def _latent_or_init(arch, vae, p, width, height):
    if not p.get("init_image"):
        return _empty_latent(arch, width, height)
    latent = _encode(vae, images.load(p["init_image"], width, height))
    if p.get("mask"):
        latent = dict(latent)
        latent["noise_mask"] = images.load_mask(p["mask"], width, height)
    return latent
