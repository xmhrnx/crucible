"""One-line memory reports for the log: system RAM, the GPU allocator, and
this process."""
import os

import psutil
import torch

GB = 1024 ** 3


def snapshot():
    vm = psutil.virtual_memory()
    parts = ["RAM free %.1f of %.1f GB" % (vm.available / GB, vm.total / GB)]
    if torch.cuda.is_available():
        parts.append("CUDA allocated %.1f GB, reserved %.1f GB, peak %.1f GB" % (
            torch.cuda.memory_allocated() / GB, torch.cuda.memory_reserved() / GB, torch.cuda.max_memory_allocated() / GB))
    elif getattr(torch.backends, "mps", None) and torch.backends.mps.is_available():
        parts.append("MPS allocated %.1f GB, driver %.1f GB" % (
            torch.mps.current_allocated_memory() / GB, torch.mps.driver_allocated_memory() / GB))
    parts.append("worker %.1f GB" % (psutil.Process(os.getpid()).memory_info().rss / GB))
    return " · ".join(parts)


def largest_mps_tensors(top=5):
    """The live tensors on the Apple GPU, grouped by shape and dtype, largest
    total first, with what holds the largest group: for finding memory that
    outlives the models it belongs to."""
    import gc
    groups = {}
    for obj in gc.get_objects():
        try:
            if not issubclass(type(obj), torch.Tensor) or obj.device.type != "mps":
                continue
            key = (tuple(obj.shape), str(obj.dtype).replace("torch.", ""))
            count, size, sample = groups.get(key, (0, 0, obj))
            groups[key] = (count + 1, size + obj.numel() * obj.element_size(), sample)
        except Exception:
            continue
    ranked = sorted(groups.items(), key=lambda kv: -kv[1][1])[:top]
    parts = ["%d × %s %s = %.1f GB" % (count, list(shape), dtype, size / GB) for (shape, dtype), (count, size, _) in ranked]
    if ranked:
        holders = {type(r).__name__ for r in gc.get_referrers(ranked[0][1][2])} - {"list", "frame"}
        parts.append("largest held by " + (", ".join(sorted(holders)) or "nothing named"))
    return "; ".join(parts) or "no live tensors"
