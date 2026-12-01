"""Loads a manifest's components the way ComfyUI's loader nodes do, from
file paths instead of folder names. GGUF files go through ComfyUI-GGUF.
"""
import os

import comfy.sd
import comfy.utils
import comfy.model_management

TEXT_ENCODER_ROLES = ["clip_l", "clip_g", "t5xxl", "llm"]

CLIP_TYPES = {
    "sd1": "STABLE_DIFFUSION",
    "sdxl": "STABLE_DIFFUSION",
    "sd3": "SD3",
    "flux-dev": "FLUX",
    "flux-kontext": "FLUX",
    "qwen-image": "QWEN_IMAGE",
    "qwen-image-edit": "QWEN_IMAGE",
    "minimax-h3-image": "MINIMAX",
}


def is_gguf(path):
    return path.lower().endswith(".gguf")


class Loaded:
    def __init__(self):
        self.model = None
        self.clip = None
        self.vae = None


def _gguf():
    import comfyui_gguf.nodes as gguf_nodes
    return gguf_nodes


def load_unet(path):
    if not is_gguf(path):
        return comfy.sd.load_diffusion_model(path)
    gguf_nodes = _gguf()
    ops = gguf_nodes.GGMLOps()
    ops.Linear.dequant_dtype = None
    ops.Linear.patch_dtype = None
    sd, extra = gguf_nodes.gguf_sd_loader(path)
    model = comfy.sd.load_diffusion_model_state_dict(
        sd, model_options={"custom_operations": ops}, metadata=extra.get("metadata", {}))
    if model is None:
        raise RuntimeError("ComfyUI can't tell what model %s is" % os.path.basename(path))
    model = gguf_nodes.GGUFModelPatcher.clone(model)
    model.patch_on_device = False
    return model


def load_text_encoders(paths, architecture):
    clip_type = getattr(comfy.sd.CLIPType, CLIP_TYPES.get(architecture, "STABLE_DIFFUSION"))
    if any(is_gguf(p) for p in paths):
        loader = _gguf().CLIPLoaderGGUF()
        return loader.load_patcher(paths, clip_type, loader.load_data(paths))
    return comfy.sd.load_clip(ckpt_paths=paths, clip_type=clip_type)


def load_vae(path):
    sd, metadata = comfy.utils.load_torch_file(path, return_metadata=True)
    vae = comfy.sd.VAE(sd=sd, metadata=metadata)
    vae.throw_exception_if_invalid()
    return vae


def load(spec, on_component):
    """Loads every component of a load spec. on_component(name) is called
    before each one."""
    files = spec.get("files") or {}
    arch = spec.get("architecture", "")
    out = Loaded()
    if files.get("model"):
        on_component("checkpoint")
        out.model, out.clip, out.vae, _ = comfy.sd.load_checkpoint_guess_config(
            files["model"][0], output_vae=True, output_clip=True)[:4]
    if files.get("diffusion_model"):
        on_component("diffusion model")
        out.model = load_unet(files["diffusion_model"][0])
    encoders = [p for role in TEXT_ENCODER_ROLES for p in files.get(role, [])]
    if encoders:
        on_component("text encoder")
        out.clip = load_text_encoders(encoders, arch)
    if files.get("vae"):
        on_component("VAE")
        out.vae = load_vae(files["vae"][0])
    missing = [n for n, v in (("diffusion model", out.model), ("text encoder", out.clip), ("VAE", out.vae)) if v is None]
    if missing:
        raise RuntimeError("the manifest has no " + ", ".join(missing))
    return out


def apply_loras(model, clip, loras):
    """Returns clones of model and clip with the job's LoRAs applied."""
    for lora in loras or []:
        sd = comfy.utils.load_torch_file(lora["path"], safe_load=True)
        strength = float(lora.get("strength", 1.0))
        clip_strength = lora.get("clip_strength")
        clip_strength = strength if clip_strength is None else float(clip_strength)
        model, clip = comfy.sd.load_lora_for_models(model, clip, sd, strength, clip_strength)
    return model, clip
