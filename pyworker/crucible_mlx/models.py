"""Which mflux class runs which Crucible architecture, and how a job's
parameters become that class's generate_image arguments."""
import importlib

# The mflux model alias each architecture uses when the manifest names none.
DEFAULT_ALIAS = {
    "flux-dev": "dev",
    "flux-kontext": "dev-kontext",
    "qwen-image": "qwen-image",
    "qwen-image-edit": "qwen-image-edit",
}

ARCHITECTURES = sorted(DEFAULT_ALIAS)

# Pipelines a Hugging Face model folder names in model_index.json.
PIPELINES = {
    "FluxPipeline": "dev",
    "FluxKontextPipeline": "dev-kontext",
    "QwenImagePipeline": "qwen-image",
    "QwenImageEditPipeline": "qwen-image-edit",
    "QwenImageEditPlusPipeline": "qwen-image-edit",
    "QwenImage21Pipeline": "qwen-image-2.1",
}


def folder_alias(folder):
    """The mflux model a folder holds, from what it records about itself:
    mflux_model.json (written by mflux-save) or model_index.json (Hugging
    Face). None when it doesn't say."""
    import json
    import os

    def read(name):
        try:
            with open(os.path.join(folder, name), encoding="utf-8") as f:
                return json.load(f)
        except (OSError, ValueError):
            return None

    saved = read("mflux_model.json") or {}
    for key in ("base_model", "model_name"):
        if "/" not in str(saved.get(key) or "/"):
            return saved[key]
    index = read("model_index.json") or {}
    return PIPELINES.get(index.get("_class_name"))


def qwen_version(name):
    """"2.1" or "1" for a Qwen Image model name or repo, None otherwise."""
    name = (name or "").lower()
    if "qwen" not in name:
        return None
    return "2.1" if "2.1" in name or "-21" in name else "1"


def model_class(arch, model_name):
    """The mflux class for an architecture; model_name (the resolved
    config's Hugging Face repo) tells Qwen Image 2.1 from the first one."""
    qwen21 = "2.1" in (model_name or "")
    path, name = {
        "flux-dev": ("mflux.models.flux.variants.txt2img.flux", "Flux1"),
        "flux-kontext": ("mflux.models.flux.variants.kontext.flux_kontext", "Flux1Kontext"),
        "qwen-image": ("mflux.models.qwen21.variants.txt2img.qwen_image_21", "QwenImage21") if qwen21
        else ("mflux.models.qwen.variants.txt2img.qwen_image", "QwenImage"),
        "qwen-image-edit": ("mflux.models.qwen21.variants.edit.qwen_image_21_edit", "QwenImage21Edit") if qwen21
        else ("mflux.models.qwen.variants.edit.qwen_image_edit", "QwenImageEdit"),
    }[arch]
    return getattr(importlib.import_module(path), name)


def generate_kwargs(cls_name, p, seed, notes):
    """generate_image arguments for one image of a job. notes collects
    settings the model doesn't take, to log once."""
    kw = {"seed": seed, "prompt": p.get("prompt") or ""}
    steps = int(p.get("sample_steps") or 0)
    if steps > 0:
        kw["num_inference_steps"] = steps
    width, height = int(p.get("width") or 0), int(p.get("height") or 0)
    if width > 0 and height > 0:
        # Qwen Image 2.1 takes sizes in multiples of 32, the others of 16.
        step = 32 if cls_name.startswith("QwenImage21") else 16
        w, h = (max(step, round(v / step) * step) for v in (width, height))
        if (w, h) != (width, height):
            notes.add("%dx%d isn't a multiple of %d for this model; generating %dx%d" % (width, height, step, w, h))
        kw["width"], kw["height"] = w, h
    refs = p.get("ref_images") or []
    init = p.get("init_image") or ""
    negative = p.get("negative_prompt") or ""

    if cls_name.startswith("Flux1"):
        # FLUX.1 is guidance-distilled: its guidance is the distilled one,
        # and it has no negative prompt.
        kw["guidance"] = float(p.get("guidance") or 3.5)
        if negative:
            notes.add("FLUX.1 has no negative prompt; it is ignored")
    else:
        kw["guidance"] = float(p.get("cfg_scale") or 4.0)
        if negative:
            kw["negative_prompt"] = negative

    if cls_name in ("Flux1", "QwenImage", "QwenImage21") and init:
        kw["image_path"] = init
        # Crucible's strength is how much is repainted; mflux's is how
        # much of the image is kept.
        kw["image_strength"] = max(0.0, min(1.0, 1.0 - float(p.get("strength") or 0.75)))
    if cls_name == "Flux1Kontext":
        image = refs[0] if refs else init
        if not image:
            raise ValueError("FLUX.1 Kontext needs a reference image")
        kw["image_path"] = image
        if len(refs) > 1:
            notes.add("FLUX.1 Kontext takes one reference image; the others are ignored")
    if cls_name in ("QwenImageEdit", "QwenImage21Edit"):
        images = refs or ([init] if init else [])
        if cls_name == "QwenImage21Edit" and init and refs:
            images = [init] + refs  # the init image is the edit source
        if not images:
            raise ValueError("the edit model needs a reference image")
        kw["image_paths"] = images
        if cls_name == "QwenImage21Edit":
            # The first image is the edit source; strength (with an init
            # image) and the mask apply to it.
            if init and p.get("strength"):
                kw["strength"] = max(0.01, min(1.0, float(p.get("strength"))))
            if p.get("mask"):
                kw["mask_image"] = p["mask"]

    if p.get("sample_method") not in (None, "", "euler"):
        notes.add("mflux samples with its own Euler flow sampler; the sampler setting is ignored")
    if p.get("scheduler") not in (None, "", "default", "simple", "discrete"):
        notes.add("mflux uses the model's own schedule; the scheduler setting is ignored")
    unsupported = [k for k in ("sigmas", "hires", "stages", "flow_shift") if p.get(k)]
    if p.get("mask") and cls_name != "QwenImage21Edit":
        unsupported.append("mask")
    if any(d.get("enabled") for d in p.get("detailers") or []):
        unsupported.append("detailers")
    for key in unsupported:
        notes.add("the MLX backend doesn't support %s; it is ignored" % key)
    return kw
