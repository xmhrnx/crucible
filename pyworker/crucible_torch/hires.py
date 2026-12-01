"""The highres-fix pass: upscale the first pass's latent (in latent space,
by resampling the decoded image, or with an upscaler model), then refine it
with the same model and conditioning, as stable-diffusion.cpp's hires.*
options do."""
import torch

import comfy.model_management as mm
import comfy.model_patcher
import comfy.utils
import nodes
from spandrel import ImageModelDescriptor, ModelLoader

# stable-diffusion.cpp's latent upscalers in ComfyUI's resampling names.
LATENT = {
    "latent": "bilinear",
    "latent_nearest": "nearest-exact",
    "latent_nearest_exact": "nearest-exact",
    "latent_antialiased": "bilinear",
    "latent_bicubic": "bicubic",
    "latent_bicubic_antialiased": "bicubic",
}
IMAGE = {"lanczos": "lanczos", "nearest": "nearest-exact"}

DEFAULT_STRENGTH = 0.7  # stable-diffusion.cpp's default


def target_size(latent, scale, multiple=8):
    """The pass's pixel size: the first pass's, scaled, rounded to the
    model's granularity."""
    h, w = latent["samples"].shape[-2:]
    factor = 8
    sw = max(multiple, int(round(w * factor * scale / multiple)) * multiple)
    sh = max(multiple, int(round(h * factor * scale / multiple)) * multiple)
    return sw, sh


def upscale(latent, vae, hires, upscaler_cache):
    """Returns the upscaled latent dict to refine."""
    method = hires.get("upscaler") or "latent"
    scale = float(hires.get("scale") or 2.0)
    width, height = target_size(latent, scale)
    samples = latent["samples"]
    if method == "none":
        return {"samples": samples}
    if method in LATENT:
        out = comfy.utils.common_upscale(samples, width // 8, height // 8, LATENT[method], "disabled")
        return {"samples": out}
    image = nodes.VAEDecode().decode(vae, latent)[0]
    if image.dim() == 5:
        image = image.reshape(-1, *image.shape[-3:])
    if method == "model":
        image = _with_model(image, hires["model_path"], upscaler_cache)
        method = "lanczos"
    if method not in IMAGE:
        raise ValueError("unknown highres upscaler %r" % method)
    image = comfy.utils.common_upscale(image.movedim(-1, 1), width, height, IMAGE[method], "disabled").movedim(1, -1)
    return {"samples": nodes.VAEEncode().encode(vae, image[..., :3])[0]["samples"]}


def _with_model(image, path, cache):
    """Upscales an image batch with an ESRGAN-style model, tiled, as
    ComfyUI's ImageUpscaleWithModel does."""
    model = cache.get(path)
    if model is None:
        sd = comfy.utils.load_torch_file(path, safe_load=True)
        if "module.layers.0.residual_group.blocks.0.norm1.weight" in sd:
            sd = comfy.utils.state_dict_prefix_replace(sd, {"module.": ""})
        model = ModelLoader().load_from_state_dict(sd).eval()
        if not isinstance(model, ImageModelDescriptor):
            raise ValueError("%s isn't a single-image upscaler model" % path)
        model.patcher = comfy.model_patcher.CoreModelPatcher(
            model.model, load_device=mm.get_torch_device(), offload_device=mm.unet_offload_device())
        cache.clear()
        cache[path] = model
    mm.load_models_gpu([model.patcher], force_full_load=True)
    device = model.patcher.load_device
    x = image.movedim(-1, -3).to(device)
    tile = 512
    while True:
        try:
            out = comfy.utils.tiled_scale(x, lambda a: model(a.float()), tile_x=tile, tile_y=tile, overlap=32,
                                          upscale_amount=model.scale, output_device=mm.intermediate_device())
            break
        except Exception as e:
            mm.raise_non_oom(e)
            tile //= 2
            if tile < 128:
                raise
    return torch.clamp(out.movedim(-3, -1), 0, 1)
