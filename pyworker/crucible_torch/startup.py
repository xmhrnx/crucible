"""The process setup ComfyUI's main.py does before it loads models, minus
the server: CUDA's async allocator, DynamicVRAM (comfy-aimdo), and the
single-GPU default on Windows. Must run before torch is imported.
"""
import logging
import os


def prepare():
    os.environ.setdefault("HF_HUB_DISABLE_TELEMETRY", "1")
    os.environ.setdefault("DO_NOT_TRACK", "1")
    from comfy.cli_args import args, enables_dynamic_vram
    # The app starts GGUF models without DynamicVRAM: ComfyUI-GGUF's model
    # patcher predates it and crashes with it on.
    if os.environ.get("CRUCIBLE_DISABLE_DYNAMIC_VRAM") == "1":
        args.disable_dynamic_vram = True

    if os.name == "nt" and os.environ.get("CUDA_VISIBLE_DEVICES") is None:
        os.environ["CUDA_VISIBLE_DEVICES"] = "0"
    import cuda_malloc  # noqa: F401  sets PYTORCH_CUDA_ALLOC_CONF before torch loads

    import comfy_aimdo.control
    if enables_dynamic_vram():
        headroom = None if args.reserve_vram is None else int(args.reserve_vram * 1024 ** 3)
        try:
            comfy_aimdo.control.init(simple_vram_headroom=headroom, nvml_pressure=not args.disable_nvml_pressure)
        except Exception as e:
            logging.warning("DynamicVRAM unavailable: %s", e)
    if os.name == "nt":
        os.environ["MIMALLOC_PURGE_DELAY"] = "0"

    import torch
    gpu = torch.cuda.is_available() or (getattr(torch.backends, "mps", None) and torch.backends.mps.is_available()) \
        or (hasattr(torch, "xpu") and torch.xpu.is_available())
    if not gpu:
        args.cpu = True

    import comfy.memory_management
    import comfy.model_management as mm
    import comfy.model_patcher

    supported = mm.is_nvidia() or (mm.is_amd() and getattr(mm, "rocm_version", (0, 0)) >= (7, 14))
    if args.enable_dynamic_vram or (enables_dynamic_vram() and supported):
        if mm.torch_version_numeric < (2, 8):
            return
        try:
            ok = comfy_aimdo.control.init_devices(
                (d.index, int(args.vram_headroom * 1024 ** 3)) for d in mm.get_all_torch_devices())
        except TypeError:
            ok = comfy_aimdo.control.init_devices(d.index for d in mm.get_all_torch_devices())
        except Exception as e:
            logging.warning("DynamicVRAM unavailable: %s", e)
            ok = False
        if ok:
            comfy_aimdo.control.set_log_info()
            comfy.model_patcher.CoreModelPatcher = comfy.model_patcher.ModelPatcherDynamic
            comfy.memory_management.aimdo_enabled = True
            logging.info("DynamicVRAM enabled")
