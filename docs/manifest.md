# Model manifest reference

A **model manifest** is a JSON file that tells the app where a model's files are and which
controls the run form shows. The app validates every manifest against
[`schema/manifest.schema.json`](../schema/manifest.schema.json) when loading, editing and before every run.
The editor saves automatically after a short pause. If the JSON is incomplete, the last
readable version stays on disk. Use **Revert** to discard pending changes.

**Create** always shows **Sampler** and **Scheduler** for stable-diffusion.cpp and
PyTorch. Both menus include the full list for the selected backend. You can change
the defaults in the editor. Older manifests work without edits, including ones
that omit either field, put it under Advanced or list only a few choices.
Workflows and the web form use the same menus. MLX uses its own sampling loop,
and remote services supply their own controls.

This page lists every field the schema accepts and what it does.

- [Top level](#top-level)
- [`components`](#components): weights, VAE, text encoders, preview decoder, LoRAs
- [Paths](#paths)
- [`engine_options`](#engine_options): load-time options
- [`fixed`](#fixed): per-job values and sampling defaults
- [`inputs`](#inputs): the run form, field by field
- [`bind` targets](#bind-targets)
- [`presets`](#presets)
- [`output`](#output)
- [Architectures](#architectures)

Conventions: *required* fields must be present; everything else is optional and the
default is given. Unknown fields are a validation error, so typos don't go unnoticed.

---

## Top level

```jsonc
{
  "schema_version": 1,
  "id": "qwen-image-edit-q4",
  "name": "Qwen Image Edit · Q4_K_M",
  "description": "Instruction-based edits",
  "architecture": "qwen-image-edit",
  "backend": "sdcpp",
  "tasks": ["edit"],
  "components": { … },
  "engine_options": { … },
  "fixed": { … },
  "stages": [ … ],
  "detailers": [ … ],
  "inputs": [ … ],
  "presets": [ … ],
  "output": { … }
}
```

| Field | Type | Required | Default | What it does |
| --- | --- | --- | --- | --- |
| `schema_version` | integer | yes | | Version of this format. Must be `1`. A newer version is refused with a message instead of being half-read. |
| `id` | string | yes | | Stable identifier: lowercase letters, digits, `.`, `_`, `-` (`^[a-z0-9][a-z0-9._-]*$`). Written into every output PNG, used to group history and to decide whether a queued job can reuse the loaded model. Don't change it once you have outputs you want to re-run. |
| `name` | string | yes | | Display name in the sidebar, the run view header and the status bar. |
| `description` | string | no | `""` | One line under the name in the library. |
| `architecture` | string | yes | | Which model family this is; one of the keys in [Architectures](#architectures). It decides which component roles exist, which `bind` targets are valid, which image modes are offered, and which header checks run on the files. |
| `backend` | string | no | `"sdcpp"` | Inference backend. `sdcpp` runs the model with stable-diffusion.cpp. `torch` runs it with ComfyUI's engine through PyTorch (CUDA on NVIDIA, MPS on Apple Silicon), headless, with the same files ComfyUI loads, GGUF included (set it up with `scripts/get-torch.sh` or `scripts\get-torch.ps1`). With `torch`, `engine_options` other than `model_args` don't apply: ComfyUI manages memory, attention and offloading itself. `mlx` runs it with [mflux](https://github.com/filipstrand/mflux) on Apple Silicon: see [The MLX backend](#the-mlx-backend). |
| `tasks` | array of string | yes | | What the model is for: any of `generate` (text to image), `edit` (instruction or reference-image editing), `inpaint` (masked regeneration), `txt2vid` (text to video), `img2vid` (image to video), `ref2vid` (media references to video). At least one. The library shows them as tags; the run view uses them to pick its layout (an `edit` manifest shows the before/after compare). |
| `components` | object | yes | | The model files. See [components](#components). |
| `engine_options` | object | no | all defaults | Options applied when the model is loaded. See [engine_options](#engine_options). |
| `fixed` | object | no | `{}` | Per-job parameters and sampling defaults. See [fixed](#fixed). |
| `stages` | array | no | `[]` | Splits sampling into parts with their own CFG and sampler. See [stages](#stages). |
| `detailers` | array | no | `[]` | Repaints detected faces, hands, … after generation. See [detailers](#detailers). |
| `inputs` | array | yes | | The run form, in display order. See [inputs](#inputs). |
| `presets` | array | no | `[]` | Named sets of input values shown as buttons above the form. See [presets](#presets). |
| `output` | object | no | app settings | Where results go and how they're named. See [output](#output). |

---

## components

```jsonc
"components": {
  "diffusion_model": { "path": "D:/models/qwen-edit/qwen-image-edit-Q4_K_M.gguf" },
  "vae":             { "path": "./vae/qwen_image_vae.safetensors" },
  "text_encoders": [
    { "role": "llm",        "path": "./te/Qwen2.5-VL-7B-Instruct-Q8_0.gguf" },
    { "role": "llm_vision", "path": "./te/mmproj-F16.gguf" }
  ],
  "preview_decoder": { "path": "./vae/tae_qwen.safetensors", "optional": true },
  "loras": [ … ]
}
```

| Field | Type | What it does |
| --- | --- | --- |
| `model` | [component](#component-object) | A single all-in-one checkpoint (UNet + VAE + text encoders in one file), as SD 1.x and SDXL checkpoints usually are. Use either `model` or `diffusion_model`, as the architecture requires. |
| `diffusion_model` | [component](#component-object) | The diffusion network alone (UNet or DiT), when the other parts are separate files. Flux and Qwen-Image are distributed this way. |
| `audio_vae` | component | MiniMax H3 Video requires this separate stereo audio encoder and decoder. |
| `vae` | component, or array of components | The VAE that turns latents into pixels and back. An array is allowed only for architectures that need more than one. When omitted, the VAE inside `model` is used, if the architecture has one. |
| `text_encoders` | array of [text encoder](#text-encoder-object) | The text (and vision-language) encoders. Each has a `role`; the roles each architecture needs are in [Architectures](#architectures). |
| `preview_decoder` | [component](#component-object) | A tiny decoder (TAESD-style) used only for the live preview while sampling. Without it there's no live preview; the final image is unaffected. |
| `upscaler` | [component](#component-object) | An image upscaler model for the highres pass (`hires_upscaler` `model`); downloads go to `upscale_models`. stable-diffusion.cpp loads 4× ESRGAN (RRDBNet, e.g. 4x-UltraSharp, RealESRGAN_x4plus) and MoSR files; the PyTorch backend loads anything ComfyUI's Load Upscale Model does. |
| `detectors` | array of [detector](#detailers) | YOLOv8 detection models the [detailers](#detailers) use: `{ "id": "face", "path": "…/face_yolov8n.pt" }` or with a `download`. Downloads go to `ultralytics/bbox`, ComfyUI Impact Pack's folder. |
| `loras` | array of [LoRA](#lora-object) | LoRAs that ship with this manifest. They appear in the run form's LoRA stack when a `lora_stack` input allows manifest LoRAs. |

### Component object

| Field | Type | Required | Default | What it does |
| --- | --- | --- | --- | --- |
| `path` | [path](#paths) | one of `path`, `download`, `variants` | | The file, the shards, or a folder + glob. |
| `download` | [download](#downloads) | | | Where the file can be downloaded from. Without a `path`, it's saved to the models folder. |
| `variants` | [variants](#variants) | | | A different file per accelerator (Metal, CUDA, Vulkan…). |
| `optional` | boolean | no | `false` | When `true`, a missing file is a warning instead of an error, and the model loads without it. |
| `weight_type` | string | no | the engine option | Overrides `engine_options.weight_type` for this component only (for example keep the VAE at `f16` while the diffusion model is `q4_K`). Same values as `weight_type`. |
| `notes` | string | no | `""` | Free text shown under the slot in the editor. |

### Text encoder object

Everything in [Component object](#component-object), plus:

| Field | Type | Required | What it does |
| --- | --- | --- | --- |
| `role` | string | yes | Which encoder this is. Not free text: one of `clip_l`, `clip_g`, `t5xxl`, `llm`, `llm_vision`, `embeddings_connectors`, `clip_vision`, and only the roles the architecture lists. A duplicate role is an error. |

### LoRA object

```jsonc
{ "id": "lightning4", "name": "Lightning 4-step",
  "path": "./loras/qwen-edit-lightning-4step.safetensors",
  "default_strength": 1.0, "enabled_by_default": false,
  "trigger_words": [], "notes": "Use steps=4, cfg=1" }
```

| Field | Type | Required | Default | What it does |
| --- | --- | --- | --- | --- |
| `id` | string | yes | | Identifier, unique within the manifest. Presets and saved jobs refer to the LoRA by it. Same pattern as the manifest `id`. |
| `name` | string | no | the file name | Label in the LoRA stack. |
| `path` | [path](#paths) | `path` or `download` | | The LoRA file (a single file; shards aren't accepted for LoRAs). |
| `download` | [download](#downloads) | | | Where to download it; without a `path` it goes to the models folder's `loras`. |
| `default_strength` | number | no | `1.0` | Strength when the LoRA is added to the stack. |
| `clip_strength` | number | no | the strength | Strength on the text encoder, when it should differ from the model strength (ComfyUI's `strength_clip`). On stable-diffusion.cpp it makes the job run as a [DGL program](#how-passes-run). |
| `enabled_by_default` | boolean | no | `false` | When `true`, the LoRA is in the stack, switched on, when the form opens or is reset. |
| `trigger_words` | array of string | no | `[]` | Words the LoRA was trained on. The stack shows them as chips; clicking one inserts it into the prompt. |
| `notes` | string | no | `""` | Hint shown next to the LoRA (recommended steps, CFG, …). |

---

## Paths

Every `path` accepts three shapes:

```jsonc
"path": "./unet/model.gguf"                                    // one file
"path": ["./unet/part-00001.safetensors", "./unet/part-00002.safetensors"]   // shards, in order
"path": { "dir": "./unet", "glob": "*.safetensors", "recursive": false }      // a folder
```

| Shape | What it means |
| --- | --- |
| string | One file. |
| array of string | Shards of one component, in load order. At least one entry. |
| object | All files in `dir` matching `glob` (default `"*"`), sorted by name. `recursive` (default `false`) also searches subfolders. |

Rules for every path string:

- Absolute (`/Volumes/models/x.gguf`, `D:/models/x.gguf`, `D:\models\x.gguf`) or relative to the
  **folder the manifest file is in** (`./vae/x.safetensors`, `vae/x.safetensors`, `../shared/x.gguf`).
- Both `/` and `\` are accepted on every platform; a leading `~/` is the home folder.
- If a component resolves to several files but the architecture can't load shards for that
  component, validation says so and offers **Convert to single GGUF**.

### Downloads

A component (or LoRA) can say where its file comes from. The Create screen then offers
**Download** for missing files, and the Downloads screen shows their progress.

```jsonc
"diffusion_model": {
  "download": {
    "url": "https://huggingface.co/Hearthscale/MiniMax-H3-Image-GGUF/resolve/main/minimax_h3_image_pruned-Q4_K_M.gguf",
    "sha256": "a1b2…",          // 64 hex digits; checked after the download
    "size": 11430000000,        // bytes, for progress, disk space and fit warnings
    "file": "renamed.gguf"      // optional: save under another name
  }
}
"vae": { "download": "https://huggingface.co/…/vae.safetensors" }   // a bare URL works too
```

| Field | Type | Required | What it does |
| --- | --- | --- | --- |
| `url` | string | yes | An `http(s)` URL. For Hugging Face, use the `/resolve/main/…` link. |
| `sha256` | string | no | The file's SHA-256. Hugging Face files are checked against the checksum the server sends even without it. |
| `size` | integer | no | Size in bytes. Lets the app check free disk space and estimate memory before the file is here. |
| `file` | string | no | The file name to save as; default the URL's last part. |

Without a `path`, the file goes to the **models folder** (Settings → Downloads, default
`~/Crucible/models`), in ComfyUI's layout: `diffusion_models`, `checkpoints`, `text_encoders`,
`vae`, `loras`, `vae_approx`. So one folder can serve several manifests, and ComfyUI too. With a
`path`, the file is saved there.

Downloads use several connections per file, continue where they stopped (also after a
restart), retry with backoff, check the free space first and verify the checksum. Gated or
private Hugging Face models need a token (Settings → Downloads), which is sent to
`huggingface.co` only.

### Variants

`variants` replaces a component's file on one accelerator, so one manifest can pick, say, an
INT8 file for NVIDIA and a GGUF for Apple GPUs. Keys: `cuda`, `rocm`, `vulkan`, `metal`, `cpu`.
Each variant has a `path`, a `download` or both, and replaces both of the component's.

```jsonc
"text_encoders": [{
  "role": "llm",
  "download": "https://huggingface.co/Qwen/Qwen3-VL-8B-Instruct-GGUF/resolve/main/Qwen3VL-8B-Instruct-Q8_0.gguf",
  "variants": {
    "cuda":  { "download": "https://huggingface.co/Comfy-Org/Qwen-Image-2.1/resolve/main/text_encoders/qwen3vl_8b_int8_convrot.safetensors" },
    "metal": { "path": "~/models/Qwen3VL-8B-Instruct-Q4_K_M.gguf" }
  }
}]
```

The app picks the accelerator from the hardware it finds (Apple silicon is `metal`, an NVIDIA
card `cuda`, AMD or Intel Arc `vulkan`). Without a matching variant, the component's own
`path`/`download` is used.

---

## engine_options

Applied when the model is **loaded**, not per job. Changing any of them unloads and reloads
the model, and the run view says why.

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `flash_attention` | boolean | `false` | Use flash attention in the diffusion model. Less memory, usually faster on Metal and CUDA. |
| `vae_tiling` | boolean | `false` | Decode the VAE in tiles. Much less peak memory at large sizes; can show faint seams. Ignored for `minimax-h3-image`, whose VAE always works in 256 px tiles with its own 25% overlap (the option would raise it to 50%, about twice the VAE time). |
| `offload_params_to_cpu` | boolean | `false` | Keep weights in system memory and move them to the GPU as needed. Fits bigger models into small VRAM at the cost of speed. No effect with unified memory. |
| `keep_text_encoder_on_cpu` | boolean | `false` | Run the text encoders on the CPU, saving GPU memory for the diffusion model. |
| `keep_vae_on_cpu` | boolean | `false` | Run the VAE on the CPU. On Apple GPUs, `minimax-h3-image`'s VAE always runs on the CPU: Metal has no fast path for its 3-D convolutions, and on the GPU encoding one reference image or decoding one result takes minutes. |
| `weight_type` | string | `"auto"` | Convert weights to this type on load: `auto` (keep each file's own types), `f32`, `f16`, `bf16`, `q8_0`, `q5_0`, `q5_1`, `q4_0`, `q4_1`, `q4_K`, `q5_K`, `q6_K`, `q3_K`, `q2_K`. |
| `threads` | integer or `"auto"` | `"auto"` | CPU threads for work on the CPU. `"auto"` uses the physical core count (or the app's thread setting). |
| `model_args` | string | `""` | Passed to stable-diffusion.cpp as its `--model-args`, for model variants that need a switch: Qwen Image Edit 2511 needs `qwen_image_zero_cond_t=true`. |
| `max_vram` | string | unset | GPU memory budget in GiB for stable-diffusion.cpp (`--max-vram`): `"24"`, `"0"` (the device's free memory), or `"-2"` (free memory minus 2 GiB). Unset uses the device's own budget; on Apple GPUs that's Metal's recommended working set, often well below your RAM. |
| `disable_segmented_compute` | boolean | `false` | When a model looks too big for the budget, stable-diffusion.cpp runs it in segments and streams weights every step, which is much slower. This runs it in one piece instead; it can fail if memory really runs out. Only used on Apple GPUs and the CPU: on NVIDIA and AMD cards (CUDA, Vulkan) segments are used only for models larger than VRAM, so the option is ignored there. |
| `lora_apply_mode` | string | `"auto"` | `immediately` merges LoRAs into the weights at load (fast steps, slower load), `at_runtime` adds work every step. `auto` picks `at_runtime` for quantized weights. `immediately` doesn't work with quantized (GGUF) weights on the GPU (stable-diffusion.cpp aborts), so the app applies LoRAs at runtime for those. |
| `reference_size` | integer | model default | Reference images whose short side is longer are scaled down to it (keeping their aspect) before they reach the engine. `minimax-h3-image` defaults to 1024: its encoder runs each reference through the Qwen3-VL vision tower and 32B LLM at up to ~12.8 MP, so a full-size photo can take minutes to encode. Other architectures pass references as they are. |
| `mlx_model` | string | the architecture's | MLX backend only. The mflux model: an alias (`dev`, `schnell`, `krea-dev`, `dev-kontext`, `qwen-image`, `qwen-image-2.1`, `qwen-image-edit`, `qwen-image-edit-2.1`, …) or a Hugging Face repo id, which mflux downloads into the Hugging Face cache. With a model folder in `components.model` it names the folder's family. |
| `mlx_base_model` | string | unset | MLX backend only. The family of a third-party repo or folder mflux doesn't know by name (`dev`, `schnell`, `qwen-image`, …). |
| `quantize` | integer | `0` | MLX backend only. Quantize the weights to 3, 4, 5, 6 or 8 bits as they load; `0` keeps them as stored. 4 or 8 bits fits FLUX.1 into 16–32 GB Macs. |
| `rng` | string | `"cuda"` | Random number generator for the initial noise: `cuda` (matches other tools' seeds), `cpu`, or `std_default`. Keep it fixed to reproduce images. |

### The MLX backend

`"backend": "mlx"` runs the model with mflux on Apple's MLX: Macs with Apple Silicon only. It runs
`flux-dev` (FLUX.1 dev, schnell and Krea), `flux-kontext`, `qwen-image` (Qwen Image and 2.1) and
`qwen-image-edit` (Qwen Image Edit and 2.1). It loads models in MLX's own layout, which neither
stable-diffusion.cpp nor the PyTorch backend reads:

- `components.diffusion_model` (or `model`) is a model folder: one saved by `mflux-save` (quantized or not), or a Hugging
  Face snapshot of the model (`transformer/`, `text_encoder/`, `vae/`, …). The text encoders and VAE
  come from the folder, so `text_encoders` and `vae` are left out. A folder whose `transformer/`,
  `text_encoder/` or `vae/` holds no `.safetensors` (a single file, a partial conversion, an LLM
  converted with mlx-lm) is reported as an error, since mflux can't load it. Which model a folder holds
  comes from the folder itself (`model_index.json` from Hugging Face, `mflux_model.json` from
  mflux-save), so a Qwen Image 2.1 folder loads as 2.1 whatever `mlx_model` says; `mlx_model`
  matters for folders that record neither. To
  make a quantized folder that loads quickly, run mflux's own saver from the engine:
  `mflux-save --model qwen-image-2.1 --quantize 8 --path <folder>` (it's in the engine's
  `venv/bin`). In the editor, the Browse button next to "Model folder" picks the folder.
- With no model component, `engine_options.mlx_model` names it and mflux downloads it into the
  Hugging Face cache on the first run. FLUX.1 dev is gated: set the Hugging Face token in Settings.

LoRAs are safetensors files as for the other backends; mflux merges them when it builds the model,
so a job with a different LoRA set rebuilds it. `quantize` cuts memory use at some quality cost.
The engine (a private Python with mflux 0.24.0) is installed the first time an `mlx` manifest runs,
or from Settings → Engines.

mflux samples with its own flow-matching Euler sampler and the model's own schedule:
`sample_method`, `scheduler`, `sigmas`, `flow_shift`, `stages`, `detailers`, the highres pass and
inpainting masks don't apply (stages and detailers are errors; the rest is logged and ignored).
FLUX.1 takes `guidance` and has no negative prompt; Qwen models take `cfg_scale` and
`negative_prompt`. There's no step preview. `examples/flux-schnell-mlx.json` is FLUX.1 schnell at
4 bits.

---

## fixed

Keys are [`bind` targets](#bind-targets). Most fixed parameters stay hidden and
apply to every job. For `sample_method` and `scheduler`, a fixed value becomes
the initial selection on Create. **Reset** restores that selection. Changes
made on Create leave the original manifest intact.

```jsonc
"fixed": { "flow_shift": 3.0, "scheduler": "simple" }
```

A key that isn't a valid bind target for the architecture is an error. A bind target can't be
both `fixed` and bound by an input.

---

## inputs

The run form. It's an **array**: its order is the order of the form. Every entry has the common
fields below, plus the fields of its `type`.

### Common fields

| Field | Type | Required | Default | What it does |
| --- | --- | --- | --- | --- |
| `id` | string | yes | | Identifier, unique within `inputs`. Presets, `visible_if` and saved jobs use it. |
| `type` | string | yes | | One of `int`, `float`, `bool`, `text`, `enum`, `seed`, `size`, `image`, `mask`, `lora_stack`. |
| `bind` | string, or array of 2 strings for `size` | yes | | The engine parameter this input sets. See [bind targets](#bind-targets). The manifest picks which parameters to expose; it can't invent new ones. |
| `label` | string | no | the `id`, humanized | The field's label. |
| `help` | string | no | `""` | Help text shown in a tooltip next to the label. |
| `group` | string | no | `""` | Inputs with the same group are shown together under that heading. |
| `advanced` | boolean | no | `false` | Put the input in the collapsed **Advanced** section. |
| `visible_if` | object | no | always visible | Show the input only while other inputs have the given values: `{ "sampler": "euler" }`, or a list of accepted values `{ "sampler": ["euler", "euler_a"] }`. All keys must match. |
| `default` | depends on type | no | see each type | The value when the form opens and after **Reset**. |
| `required` | boolean | no | `false` | The run button stays disabled until the input has a value. |
| `optional` | boolean | no | `false` | Shorthand for `required: false`, kept for readability on `mask` and `image` inputs. |

### `int` and `float`

A number field with a slider when both `min` and `max` are given.

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `min` | number | none | Smallest accepted value. |
| `max` | number | none | Largest accepted value. |
| `step` | number | `1` (`int`), `0.01` (`float`) | Step of the slider and the arrow keys. |
| `default` | number | `min`, else `0` | |

### `bool`

A switch. `default` is `true` or `false` (default `false`).

### `text`

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `multiline` | boolean | `false` | A growing multi-line field instead of one line. |
| `placeholder` | string | `""` | Grey text shown while empty. |
| `default` | string | `""` | |

### `enum`

A dropdown (or segmented control when there are at most 4 short options).

| Field | Type | Required | What it does |
| --- | --- | --- | --- |
| `options` | array of string, or of `{ "value": "…", "label": "…" }` | except for sampling | For sampler and scheduler fields the backend supplies all choices. Custom labels in older manifests are preserved. |
| `default` | string | no | Initial value. If omitted, the first listed option is used when supported. |

### `seed`

A number field with a dice button and a lock.

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `default` | integer | `-1` | `-1` means random. |
| `seed_modes` | array of `random`, `fixed`, `increment` | all three | Which modes the seed control offers. `random` draws a new seed for every job; `fixed` reuses the same one; `increment` adds 1 for each batch item and each queued job. The seed actually used is always shown on the output and stored in its PNG. |

### `size`

Output width and height. `bind` is a pair: `["width", "height"]`.

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `options` | array of string | `["1024x1024"]` | Choices shown: `"WIDTHxHEIGHT"`, or `"match_input"` (use the first input image's size, rounded to `multiple_of`). The form also offers **Custom…**. |
| `default` | string | the first option | |
| `multiple_of` | integer | `8` | Width and height are rounded to a multiple of this. |
| `min` / `max` | integer | `64` / `4096` | Bounds for custom sizes, per side. |

### `image`

An image drop zone: drag and drop, paste, file picker, folder picker, or **Use last output**.

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `bind` | `init_image` or `ref_images` | | `init_image` for img2img and inpainting; `ref_images` for edit models that take reference images. |
| `modes` | array of `single`, `batch`, `multi_ref` | `["single"]` | `single`: one image, one job. `batch`: many files or a folder, one job per image, output names follow input names. `multi_ref`: up to `max_refs` images passed together to **one** job. Modes the architecture can't do are hidden. |
| `default_mode` | string | the first mode | |
| `max_refs` | integer | `1` | Most images in `multi_ref` mode. Capped by the architecture. |

### `mask`

Adds the mask painter to an image input: brush, eraser, size, feather, invert, clear, import PNG.

| Field | Type | Required | What it does |
| --- | --- | --- | --- |
| `bind` | `mask` | yes | |
| `for` | string | yes | The `id` of the `image` input the mask is painted on. |

White in the mask is regenerated; black is kept.

### `lora_stack`

A list of LoRAs with a strength slider and an on/off switch each.

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `bind` | `loras` | | |
| `allow_manifest_loras` | boolean | `true` | Offer the LoRAs from `components.loras`. |
| `allow_external` | boolean | `false` | Allow adding any LoRA file from disk. |
| `max` | integer | `8` | Most LoRAs in the stack. |
| `strength` | `{ "min", "max", "step" }` | `{ -2, 2, 0.05 }` | Range of the strength sliders. |
| `default` | array of `{ "id", "strength" }` | the manifest LoRAs with `enabled_by_default` | |

---

## bind targets

`bind` (and the keys of `fixed`) name a parameter of the engine. The set is fixed in the app;
each architecture accepts a subset (see [Architectures](#architectures)). Validation lists the
valid names when one is wrong.

| Target | Input types | Meaning |
| --- | --- | --- |
| `prompt` | `text` | The prompt or edit instruction. |
| `negative_prompt` | `text` | What to steer away from. Ignored by models without CFG. |
| `sample_steps` | `int` | Number of sampling steps. |
| `cfg_scale` | `float` | Classifier-free guidance scale. `1` disables CFG (and the negative prompt). |
| `img_cfg_scale` | `float` | Image guidance for instruction-edit models. |
| `guidance` | `float` | Distilled guidance (Flux-style models). |
| `sample_method` | `enum` | Sampler: `euler`, `euler_a`, `euler_cfg_pp`, `euler_a_cfg_pp`, `euler_ge`, `heun`, `dpm2`, `dpm++2s_a`, `dpm++2m`, `dpm++2mv2`, `dpm++2m_sde`, `dpm++2m_sde_bt`, `er_sde`, `res_multistep`, `res_2s`, `ipndm`, `ipndm_v`, `lms`, `lcm`, `ddim_trailing`, `tcd`. Additional PyTorch samplers include `heunpp2`, `exp_heun_2_x0`, `exp_heun_2_x0_sde`, `dpm_2_ancestral`, `dpm_fast`, `dpm_adaptive`, `dpmpp_2s_ancestral_cfg_pp`, `dpmpp_sde`, `dpmpp_sde_gpu`, `dpmpp_2m_cfg_pp`, `dpmpp_2m_sde_heun`, `dpmpp_2m_sde_heun_gpu`, `dpmpp_3m_sde`, `dpmpp_3m_sde_gpu`, `ddpm`, `deis`, `cfgpp_ud10_ab`, `res_multistep_cfg_pp`, `res_multistep_ancestral`, `res_multistep_ancestral_cfg_pp`, `gradient_estimation_cfg_pp`, `seeds_2`, `seeds_3`, `sa_solver`, `sa_solver_pece`, `uni_pc`, `uni_pc_bh2`. On PyTorch, `res_2s` runs as `seeds_2` and `tcd` as `lcm`. |
| `scheduler` | `enum` | Noise schedule: `default`, `discrete`, `karras`, `exponential`, `ays`, `gits`, `sgm_uniform`, `simple`, `smoothstep`, `kl_optimal`, `beta`, `lcm`, `bong_tangent`, `logit_normal`, `flux`, `flux2`, `ltx2`, `llada_image`, plus the sigma presets. PyTorch manifests may also use `ddim_uniform` and `linear_quadratic`; there `ays`, `gits`, `smoothstep`, `bong_tangent`, `ltx2`, `llada_image` and the sigma presets other than `minimax-h3-image` fall back to `simple`, with a warning in the log. |
| `width`, `height` | `size` | Output size in pixels. |
| `seed` | `seed` | Noise seed. |
| `video_frames` | `int` | Wan and HunyuanVideo use 5–161 in steps of four (default 33). H3 uses 5–158 in steps of 17 (default 56). |
| `fps` | `int` | H3 runs at 24 fps. Other video models accept 1–60 fps and default to 16. |
| `batch_count` | `int` | Images per job, each with the next seed. |
| `strength` | `float` | How much of the init image is replaced (img2img and inpainting), 0 to 1. |
| `clip_skip` | `int` | Skip the last CLIP layers (`-1` = model default). |
| `eta` | `float` | Noise added by ancestral samplers. |
| `flow_shift` | `float` | Timestep shift for flow-matching models. |
| `init_image` | `image` | The image to start from. |
| `end_image` | `image` | Last frame for MiniMax H3 FL2VA, paired with `init_image`. |
| `ref_images` | `image` | Reference images for edit models and H3 Ref2VA. |
| `ref_videos` | `video` | Ordered video references for H3 Ref2VA. |
| `ref_video_audio` | `audio` | Soundtrack replacements in video order. |
| `ref_audios` | `audio` | Standalone audio references. |
| `mask` | `mask` | Inpainting mask. |
| `loras` | `lora_stack` | LoRAs and their strengths. |
| `sigmas` | `text` | An explicit noise schedule that replaces the scheduler's: descending noise levels ending in 0, one more than the steps (`"14.61, 7.8, 3.5, 1.2, 0"`), or a preset name (`minimax-h3-image`, `qwen-image-2.1-turbo`, …). In `fixed` it may also be an array of numbers. The levels are the model's own sigmas: about 14.6 down to 0 for SD 1.x/SDXL, 1 down to 0 for flow models (Flux, Qwen, SD3). |
| `hires` | `bool` | Runs the highres-fix pass: the image is upscaled and refined at the larger size with the same model and prompt. The other `hires_*` targets apply only while it's on. |
| `hires_upscaler` | `enum` | How the pass upscales: `latent` (default), `latent_nearest`, `latent_nearest_exact`, `latent_antialiased`, `latent_bicubic`, `latent_bicubic_antialiased`, `lanczos`, `nearest`, `model` (the `upscaler` component; the default when the manifest has one) or `none`. |
| `hires_scale` | `float` | Size of the pass as a multiple of the first image (default 2). The result follows the model's size granularity, so 320 × 1.5 on SD 1.x gives 512. |
| `hires_steps` | `int` | Steps of the pass; 0 or unset uses the first pass's. |
| `hires_strength` | `float` | Denoising strength of the pass (default 0.7). |
| `hires_sigmas` | `text` | An explicit noise schedule for the pass, as `sigmas`; it replaces `hires_steps` and `hires_strength`. |
| `stages.<n>.<field>` | as the field | A [stage](#stages) setting: `until_step` (`int`), `cfg_scale` (`float`), `sample_method` (`enum`). |
| `detailers.<n>.<field>` | as the field | A [detailer](#detailers) setting, e.g. `detailers.0.enabled` (`bool`), `detailers.0.prompt` (`text`), `detailers.0.strength` (`float`). |

---

## presets

```jsonc
"presets": [
  { "name": "Fast (Lightning)", "description": "4 steps",
    "values": { "steps": 4, "cfg": 1.0, "loras": [{ "id": "lightning4", "strength": 1.0 }] } }
]
```

| Field | Type | Required | What it does |
| --- | --- | --- | --- |
| `name` | string | yes | Button label above the form. Unique within the manifest. |
| `description` | string | no | Tooltip of the button. |
| `values` | object | yes | Input `id` → value. Clicking the preset sets those inputs and leaves the others alone. Keys must be input ids (not bind targets); values must be valid for that input. |

**Save as preset** above the run form writes the form's current values into the manifest as a
preset (a name that already exists is updated). Image and mask inputs are left out, as they name one
job's files, and so is the seed unless it is fixed.

---

## stages

Splits one sampling run into consecutive parts of the same schedule. Each stage continues from the
previous one's noisy latent without new noise, so it reproduces a chain of ComfyUI KSamplerAdvanced
nodes (the first with *return with leftover noise*, the next with *add noise* off). Steps, scheduler
and sigmas stay the job's; each stage can change the CFG and the sampler.

```json
"stages": [
  { "until_step": 23, "cfg_scale": 1.0, "sample_method": "euler_a" },
  { "cfg_scale": 3.0, "sample_method": "dpm++2m" }
]
```

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `until_step` | integer | to the end | The step this stage stops at, counted in the run's schedule (for img2img, the steps actually run). Every stage but the last needs one, increasing. |
| `cfg_scale` | number | the job's | CFG of this stage. |
| `sample_method` | string | the job's | Sampler of this stage. |

Inputs and `fixed` can set them as `stages.<n>.until_step`, `stages.<n>.cfg_scale` and
`stages.<n>.sample_method` (`n` from 0).

## detailers

Detail passes run on the finished image, one after another: a YOLOv8 detector finds objects, each
box (grown by `dilate` and feathered by `blur`) is cropped with `padding` around it, repainted at
`size` × `size` with the pass's prompt and strength, and blended back. This is what ADetailer and
Impact Pack's FaceDetailer do; masks are boxes (segmentation models and SAM aren't supported).
Detailers run on stable-diffusion.cpp only.

```json
"components": { …, "detectors": [{ "id": "face", "path": "./ultralytics/bbox/face_yolov8m.pt" }] },
"detailers": [
  { "detector": "face", "prompt": "detailed face, sharp eyes", "strength": 0.4, "steps": 20 }
]
```

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `detector` | string | required | A `components.detectors` id. Ultralytics `.pt` checkpoints are converted to the safetensors file stable-diffusion.cpp loads on first use, next to the `.pt` (or in the user cache if that folder isn't writable). The conversion reads the file without running any code from it. |
| `enabled` | boolean | `true` | Whether the pass runs; bind `detailers.<n>.enabled` to a `bool` input for a switch in the form. |
| `label` | string | | Name shown for the pass. |
| `prompt`, `negative_prompt` | string | the job's | Prompts for the repainted areas. |
| `strength` | number | `0.4` | How much of each area is repainted (denoise). |
| `steps`, `cfg_scale`, `sample_method`, `scheduler` | | the job's | Sampling of each area. |
| `confidence` | number | `0.3` | Minimum detection confidence. |
| `max_objects` | integer | `4` | Most areas repainted, largest-confidence first; 0 means all. |
| `size` | integer | `512` | Resolution each area is repainted at. |
| `padding` | integer | `32` | Pixels of context around each box. |
| `dilate` | integer | `4` | Pixels the box mask grows by; −1 for none. |
| `blur` | number | `4` | Feathering of the blend. |

Every field can be bound as `detailers.<n>.<field>`.

### How passes run

stable-diffusion.cpp's generation call has no stages, detailers or separate text-encoder LoRA
strength. For a job that uses them, the app has stable-diffusion.cpp render its usual program for the
request ([DGL](https://github.com/leejet/stable-diffusion.cpp/blob/master/docs/dgl.md)), extends it with
the passes, and runs that on the same loaded models. The model-specific parts (loading, prompt
encoding, guidance, latent conversion) stay stable-diffusion.cpp's own. On the PyTorch backend,
stages and `clip_strength` run through ComfyUI's samplers and LoRA loader.

---

## output

| Field | Type | Default | What it does |
| --- | --- | --- | --- |
| `folder` | string | the app's output folder | Where outputs are written. Relative paths are relative to the app's output folder. |
| `filename_template` | string | `"{date}/{manifest}_{input_name}_{seed}_{index}.png"` | File name of each output. `/` makes subfolders. |
| `keep_alpha` | boolean | `false` | Gives each output the transparency of the init image (cropped and scaled the way the init image was), as ComfyUI's Split/Join Image with Alpha nodes do around img2img. Opaque init images are left alone. |

Template tokens: `{date}` (2026-11-30), `{time}` (142501), `{manifest}` (the manifest id),
`{input_name}` (the input image's name without extension, or `txt2img`), `{seed}`, `{index}`
(position in the batch, from 0), `{job}` (a short job id). An existing file is never
overwritten: ` (2)` is added.

---

## Architectures

Each `architecture` value defines which component slots exist and which bind targets and image
modes are valid. The authoritative table, with sd.cpp field names and known limits, is
[`docs/capabilities.md`](capabilities.md); this is the summary the validator uses.

| Architecture | Components | Text encoder roles | Image modes | Notes |
| --- | --- | --- | --- | --- |
| `z-image`, `z-image-turbo` | `diffusion_model`, FLUX `vae` | `llm` (Qwen3 4B) | — | Text to image with stable-diffusion.cpp. Turbo uses 8 steps and CFG 1. |
| `chroma` | `diffusion_model`, FLUX `vae` | `t5xxl` | — | Text to image with stable-diffusion.cpp. The template sets `engine_options.model_args` to `chroma_use_dit_mask=false` for Chroma Unlocked. |
| `minimax-h3` | `diffusion_model`, `vae`, `audio_vae` | `llm` (MiniMax Qwen3-VL) | single, batch | FL2VA with optional first and last frames. |
| `minimax-h3-ref2va` | `diffusion_model`, `vae`, `audio_vae` | `llm` (MiniMax Qwen3-VL) | multi_ref | Ordered image, video and audio references. |
| `hunyuan-video-1.5` | `diffusion_model`, `vae` | `llm` (Qwen2.5-VL 7B), `t5xxl` (ByT5 Small GlyphXL) | single, batch | [Video generation](#video-generation) with stable-diffusion.cpp. |
| `wan` | `diffusion_model`, `vae` | `t5xxl` (UMT5), `clip_vision` for Wan 2.1 I2V | single, batch | [Video generation](#video-generation) with stable-diffusion.cpp. |
| `sd1` | `model` (or `diffusion_model` + `vae` + encoders) | `clip_l` | single, batch | txt2img, img2img, inpaint. |
| `sdxl` | `model` (or `diffusion_model` + `vae` + encoders) | `clip_l`, `clip_g` | single, batch | txt2img, img2img, inpaint. |
| `sd3` | `diffusion_model`, `vae` | `clip_l`, `clip_g`, `t5xxl` | single, batch | |
| `flux-dev` | `diffusion_model`, `vae` | `clip_l`, `t5xxl` | single, batch | `guidance` instead of `cfg_scale`. |
| `flux-kontext` | `diffusion_model`, `vae` | `clip_l`, `t5xxl` | single, batch, multi_ref | Reference-image editing. |
| `qwen-image` | `diffusion_model`, `vae` | `llm` | single, batch | |
| `qwen-image-edit` | `diffusion_model`, `vae` | `llm`, `llm_vision` | single, batch, multi_ref (3) | Instruction editing. |
| `minimax-h3-image` | `diffusion_model`, `vae` | `llm` (Qwen3-VL-32B of MiniMax-H3), `llm_vision` (optional: its vision tower, the mmproj file, when it isn't inside the `llm` file; editing needs it) | single, batch, multi_ref (16) | Generation and editing. Distilled: 6 steps, CFG 1, euler with the `minimax-h3-image` sigma schedule, so these are `fixed` and there is no negative prompt, mask or strength. Sizes on multiples of 32; start at 1024–2048 (native is about 16 MP). Refer to references as `<Picture 1>`… in the prompt. |

A complete manifest for each of `sdxl`, `flux-kontext`, `qwen-image-edit`, `flux-dev` and
`minimax-h3-image` is in [`examples/`](../examples).

## Video generation

Install FFmpeg with the `libx264` encoder on the app's PATH. Start from
[Wan 2.1 text to video](../examples/wan-2.1-t2v.json) and point its three paths at
your weights. Run it like any other manifest. At 16 fps, 33 frames take just over
two seconds to play. Reduce the frame count first if memory is tight.

Use the `sdcpp` backend and a single diffusion model with its matching VAE.
Choose a checkpoint for the intended task. Wan models use UMT5-XXL as `t5xxl`.

- Wan 2.1 T2V uses `["txt2vid"]` and the Wan 2.1 VAE.
- Wan 2.1 I2V uses `["img2vid"]`, the Wan 2.1 VAE and a second encoder with role
  `clip_vision` pointing to CLIP Vision H. Add a required `image` input bound to
  `init_image` for the starting frame.
- [Wan 2.2 TI2V 5B](../examples/wan-2.2-ti2v.json) uses `["txt2vid", "img2vid"]` and the Wan 2.2 VAE.
  The Wan wizard template includes the optional starting frame. Leave it empty
  for text to video. The two-transformer A14B variants are unsupported.

- [HunyuanVideo 1.5](../examples/hunyuan-video-1.5.json) uses Qwen2.5-VL 7B as
  `llm` and ByT5 Small GlyphXL as `t5xxl`. The example uses the 720p T2V checkpoint.
  For image to video, use an I2V checkpoint, set `tasks` to `["img2vid"]` and
  add a required starting frame bound to `init_image`.

Use dimensions divisible by 32 for Wan or 16 for HunyuanVideo 1.5.
Wan and HunyuanVideo produce silent H.264 MP4s. A
batch of starting images produces one clip per image. The output follows
`filename_template` with an `.mp4` extension replacing `.png`. History stores
the job settings. Only PNGs carry an embedded job record.

### MiniMax H3 with stereo sound

Both H3 checkpoints use `sdcpp`, a video VAE, an audio VAE, and the H3
Qwen3-VL text encoder. The website presets use the 32B encoder with its
vision tower. For custom weights, use `llm_vision` for a separate vision
tower and `embeddings_connectors` for the corresponding P-H3 or ClipProj
projection with a compatible smaller language model.

- [FL2VA](../examples/minimax-h3-fl2va.json) accepts a prompt alone, a
  first frame, or both keyframes. In batch mode each starting image creates
  a clip ending at the same optional last frame.
- [Ref2VA](../examples/minimax-h3-ref2va.json) accepts a mix of reference
  images, clips and independent audio tracks. Order references by dragging
  them. The first replacement soundtrack belongs to the first video and so
  on. Videos with no replacement keep their embedded sound. To supply a
  frame sequence on desktop, choose **Frame folder**. PNG, JPEG and WebP
  frames play in filename order at 24 fps. Use at least five frames.
  The web form accepts individual files up to 64 MiB each.
- Describe the actions, dialogue, music or ambience together in the prompt.
  Use multiples of 32 for width and height. Choose 5, 22, 39, 56 or another
  supported frame count in steps of 17. The 56-frame default lasts 2.33 seconds.
  A longer reference video is sampled at 24 fps up to the requested clip length.
- Install FFmpeg with libx264 and AAC for export and FFprobe to read video
  references. Each MP4 contains H.264 video and a stereo AAC track.
  The fit estimate includes the base clip and both VAEs. More references
  increase memory use beyond this estimate.
