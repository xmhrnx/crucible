"""LoRA files in the names mflux's Qwen Image 2.1 loader reads.

That loader only matches PEFT names (transformer.<module>.lora_A/lora_B).
LoRAs trained with kohya-style tools or saved by ComfyUI name the same
matrices lora_down/lora_up, sometimes with underscores for dots
(lora_unet_transformer_blocks_0_attn_to_q) and an alpha per module. This
rewrites such a file once into a cache folder: same matrices, PEFT names,
alpha folded into the up matrix (mflux applies no alpha for these
models)."""
import hashlib
import json
import os
import re
import struct

import numpy as np

# Modules of a Qwen Image 2.1 block, and outside the blocks, that mflux
# applies LoRAs to.
BLOCK_MODULES = ("attn.to_q", "attn.to_k", "attn.to_v", "attn.to_out.0",
                 "img_mlp.proj", "img_mlp.gate_layer", "img_mlp.out", "img_mlp.gate_up")
OTHER_MODULES = ("modulation.1", "time_text_embed.timestep_embedder.linear_1",
                 "time_text_embed.timestep_embedder.linear_2")

ENDINGS = (
    (".lora_down.weight", "A"), (".lora_up.weight", "B"),
    (".lora.down.weight", "A"), (".lora.up.weight", "B"),
    (".lora_A.default.weight", "A"), (".lora_B.default.weight", "B"),
    (".lora_A.weight", "A"), (".lora_B.weight", "B"),
    (".alpha", "alpha"),
)
PREFIXES = ("base_model.model.", "model.diffusion_model.", "diffusion_model.", "transformer.",
            "lora_unet_", "lora_transformer_")

_UNDERSCORED = {m.replace(".", "_"): m for m in BLOCK_MODULES}
_UNDERSCORED_OTHER = {m.replace(".", "_"): m for m in OTHER_MODULES}
_BLOCK = re.compile(r"^transformer_blocks[._](\d+)[._](.+)$")

DTYPES = {"F32": np.float32, "F16": np.float16}


def module_of(key):
    """(module path, "A" | "B" | "alpha") for a LoRA key, or None."""
    for ending, kind in ENDINGS:
        if key.endswith(ending):
            name = key[: -len(ending)]
            break
    else:
        return None
    for p in PREFIXES:
        if name.startswith(p):
            name = name[len(p):]
            break
    m = _BLOCK.match(name)
    if m:
        rest = m.group(2)
        module = rest if rest in BLOCK_MODULES else _UNDERSCORED.get(rest)
        return ("transformer_blocks.%s.%s" % (m.group(1), module), kind) if module else None
    module = name if name in OTHER_MODULES else _UNDERSCORED_OTHER.get(name)
    return (module, kind) if module else None


def read(path):
    with open(path, "rb") as f:
        n = struct.unpack("<Q", f.read(8))[0]
        header = json.loads(f.read(n))
        base = 8 + n
        header.pop("__metadata__", None)
        out = {}
        for k, v in header.items():
            s, e = v["data_offsets"]
            f.seek(base + s)
            out[k] = (v["dtype"], v["shape"], f.read(e - s))
    return out


def to_f32(dtype, shape, raw):
    if dtype == "BF16":
        return (np.frombuffer(raw, np.uint16).astype(np.uint32) << 16).view(np.float32).reshape(shape)
    if dtype in DTYPES:
        return np.frombuffer(raw, DTYPES[dtype]).astype(np.float32).reshape(shape)
    raise ValueError("LoRA tensor stored as %s" % dtype)


def write(path, tensors):
    header, pos, blobs = {"__metadata__": {"format": "pt"}}, 0, []
    for k in sorted(tensors):
        dtype, shape, raw = tensors[k]
        header[k] = {"dtype": dtype, "shape": list(shape), "data_offsets": [pos, pos + len(raw)]}
        pos += len(raw)
        blobs.append(raw)
    head = json.dumps(header, separators=(",", ":")).encode()
    head += b" " * (-len(head) % 8)
    tmp = path + ".tmp"
    with open(tmp, "wb") as f:
        f.write(struct.pack("<Q", len(head)) + head)
        for b in blobs:
            f.write(b)
    os.replace(tmp, path)


def needs_rewrite(keys):
    return any(not (k.startswith(("transformer.", "diffusion_model.")) and k.endswith((".lora_A.weight", ".lora_B.weight")))
               and not k.endswith((".lora_A.default.weight", ".lora_B.default.weight"))
               for k in keys)


def for_qwen21(path, cache_dir, log):
    """A path mflux's Qwen Image 2.1 loader can read: path itself when it
    already uses PEFT names, else a rewritten copy in cache_dir."""
    tensors = read(path)
    if not needs_rewrite(tensors):
        return path
    st = os.stat(path)
    tag = hashlib.sha256(("%s|%d|%d" % (os.path.abspath(path), st.st_size, int(st.st_mtime))).encode()).hexdigest()[:16]
    out = os.path.join(cache_dir, "%s-%s.safetensors" % (os.path.splitext(os.path.basename(path))[0], tag))
    if os.path.exists(out):
        return out

    parts, skipped = {}, 0
    for key, value in tensors.items():
        found = module_of(key)
        if found is None:
            skipped += 1
            continue
        module, kind = found
        parts.setdefault(module, {})[kind] = value
    out_tensors = {}
    for module, p in parts.items():
        if "A" not in p or "B" not in p:
            skipped += len(p)
            continue
        down, up = p["A"], p["B"]
        if "alpha" in p:
            alpha = float(to_f32(*p["alpha"]).reshape(-1)[0])
            rank = down[1][0]
            if rank and alpha != rank:
                scaled = to_f32(*up) * (alpha / rank)
                up = ("F32", up[1], scaled.astype(np.float32).tobytes())
        out_tensors["transformer.%s.lora_A.weight" % module] = down
        out_tensors["transformer.%s.lora_B.weight" % module] = up
    if not out_tensors:
        return path  # nothing recognised: let mflux report what it saw
    os.makedirs(cache_dir, exist_ok=True)
    write(out, out_tensors)
    log("%s: rewrote %d LoRA layers into the names mflux reads%s" % (
        os.path.basename(path), len(out_tensors) // 2, ", %d keys not for this model skipped" % skipped if skipped else ""))
    return out
