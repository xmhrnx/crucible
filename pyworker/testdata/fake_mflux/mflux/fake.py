"""A stand-in model: records how it was built and called, runs the
callbacks like mflux's loop, and writes a tiny PNG-named file."""
import json
import os
import time

from mflux.utils.exceptions import StopImageGenerationException

LOG = os.environ.get("FAKE_MFLUX_LOG", "")


def record(entry):
    if LOG:
        with open(LOG, "a") as f:
            f.write(json.dumps(entry) + "\n")


class Registry:
    def __init__(self):
        self.items = []

    def register(self, cb):
        self.items.append(cb)


class Steps:
    def __init__(self, n):
        self.total = n


class Config:
    def __init__(self, n):
        self.num_inference_steps = n
        self.time_steps = Steps(n)


class Image:
    """A 1x1 grey PNG, written without PIL."""

    def save(self, path):
        import struct
        import zlib

        def chunk(kind, data):
            body = kind + data
            return struct.pack(">I", len(data)) + body + struct.pack(">I", zlib.crc32(body))

        png = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 2, 0, 0, 0))
               + chunk(b"IDAT", zlib.compress(b"\x00\x80\x80\x80")) + chunk(b"IEND", b""))
        with open(path, "wb") as f:
            f.write(png)


class Result:
    image = Image()


class FakeModel:
    def __init__(self, **kwargs):
        self.callbacks = Registry()
        if any("bad" in os.path.basename(p) for p in kwargs.get("lora_paths") or []):
            raise ValueError("No LoRA layers were applied from " + kwargs["lora_paths"][0])
        record({"built": type(self).__name__, "kwargs": {k: v for k, v in kwargs.items() if k != "model_config"},
                "model_name": kwargs["model_config"].model_name})

    def generate_image(self, **kw):
        record({"generate": type(self).__name__, "kwargs": kw})
        n = kw.get("num_inference_steps", 4)
        cfg = Config(n)
        for cb in self.callbacks.items:
            cb.call_before_loop(seed=kw["seed"], prompt=kw["prompt"], latents=None, config=cfg)
        try:
            for t in range(n):
                time.sleep(float(os.environ.get("FAKE_MFLUX_STEP", "0")))
                for cb in self.callbacks.items:
                    cb.call_in_loop(t=t, seed=kw["seed"], prompt=kw["prompt"], latents=None, config=cfg, time_steps=cfg.time_steps)
        except KeyboardInterrupt:
            raise StopImageGenerationException("stopped")
        for cb in self.callbacks.items:
            cb.call_after_loop(seed=kw["seed"], prompt=kw["prompt"], latents=None, config=cfg)
        return Result()
