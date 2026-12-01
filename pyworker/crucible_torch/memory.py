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
