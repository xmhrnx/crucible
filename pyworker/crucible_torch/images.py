"""Images between files and ComfyUI's tensors ([B, H, W, C] floats in 0..1)."""
import numpy as np
import torch
from PIL import Image, ImageOps


def load(path, width=0, height=0):
    img = ImageOps.exif_transpose(Image.open(path)).convert("RGB")
    if width and height and img.size != (width, height):
        # Cover the output size: crop the middle to its aspect, then scale,
        # so a source of another shape isn't stretched.
        img = ImageOps.fit(img, (width, height), Image.LANCZOS)
    return torch.from_numpy(np.asarray(img, dtype=np.float32) / 255.0)[None]


def load_mask(path, width, height):
    img = Image.open(path).convert("L")
    if img.size != (width, height):
        img = ImageOps.fit(img, (width, height), Image.LANCZOS)  # the same crop as the image
    return torch.from_numpy(np.asarray(img, dtype=np.float32) / 255.0)[None]


def save(tensor, path):
    """Saves one [H, W, C] image tensor as PNG."""
    arr = (tensor.detach().float().cpu().clamp(0, 1).numpy() * 255.0 + 0.5).astype(np.uint8)
    Image.fromarray(arr).save(path, compress_level=1)
