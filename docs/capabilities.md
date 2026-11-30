# Architecture capabilities

> **Provisional.** stable-diffusion.cpp isn't vendored in this repository yet (milestone 1), so
> this table hasn't been checked against a pinned `stable-diffusion.h`. It is what the validator
> and the manifest wizard use today (`internal/engine/capabilities.go`). When the submodule is
> pinned, verify every row against the header and the sd.cpp docs, fix the code and this page
> together, and remove this note.

Bind targets map to `engine.Params` fields; the sd.cpp field names are listed so the
`internal/engine/sdcpp` adapter has one place to look.

| Bind target | `engine.Params` | sd.cpp (expected) |
| --- | --- | --- |
| `prompt` / `negative_prompt` | `Prompt` / `NegativePrompt` | `sd_img_gen_params_t.prompt` / `.negative_prompt` |
| `sample_steps` | `SampleSteps` | `.sample_params.sample_steps` |
| `cfg_scale` / `img_cfg_scale` / `guidance` | `CFGScale` / `ImgCFGScale` / `Guidance` | `.sample_params.guidance.txt_cfg` / `.img_cfg` / `.distilled_guidance` |
| `sample_method` / `scheduler` | `SampleMethod` / `Scheduler` | `.sample_params.sample_method` / `.scheduler` |
| `width`, `height` | `Width`, `Height` | `.width`, `.height` |
| `seed`, `batch_count` | `Seed`, `BatchCount` | `.seed`, `.batch_count` |
| `strength` | `Strength` | `.strength` |
| `clip_skip`, `eta`, `flow_shift` | `ClipSkip`, `Eta`, `FlowShift` | `.clip_skip`, `.sample_params.eta`, `.sample_params.shift` |
| `init_image`, `ref_images`, `mask` | `InitImage`, `RefImages`, `Mask` | `.init_image`, `.ref_images`/`.ref_images_count`, `.mask_image` |
| `loras` | `LoRAs` | prompt-embedded `<lora:…>` or the LoRA API of the pinned version |

## Per architecture

| Architecture | Components | Text encoder roles | Modes | Max refs | Extra binds |
| --- | --- | --- | --- | --- | --- |
| `sd1` | `model` or `diffusion_model` + `vae` | `clip_l` | single, batch | — | `clip_skip` |
| `sdxl` | `model` or `diffusion_model` + `vae` | `clip_l`, `clip_g` | single, batch | — | `clip_skip` |
| `sd3` | `diffusion_model`, `vae` | `clip_l`, `clip_g`, `t5xxl` | single, batch | — | `flow_shift` |
| `flux-dev` | `diffusion_model`, `vae` | `clip_l`, `t5xxl` | single, batch | — | `guidance`, `flow_shift` |
| `flux-kontext` | `diffusion_model`, `vae` | `clip_l`, `t5xxl` | single, batch, multi_ref | 4 | `guidance`, `flow_shift`, `ref_images` |
| `qwen-image` | `diffusion_model`, `vae` | `llm` | single, batch | — | `flow_shift` |
| `qwen-image-edit` | `diffusion_model`, `vae` | `llm`, `llm_vision` | single, batch, multi_ref | 3 | `flow_shift`, `ref_images` |
| `minimax-h3-image` | `diffusion_model`, `vae` | `llm` | single, batch, multi_ref | 16 | see below |

Every architecture except `minimax-h3-image` also takes: `prompt`, `negative_prompt`, `sample_steps`, `cfg_scale`,
`sample_method`, `scheduler`, `width`, `height`, `seed`, `batch_count`, `strength`, `eta`,
`init_image`, `mask`, `loras`.

## Known limits (to measure with the pinned version)

| Question | Assumed now | Effect in the app |
| --- | --- | --- |
| Sharded weights | not supported for any component | validation offers "Convert to single GGUF" |
| Clean mid-run cancel | no | Cancel kills and restarts the worker; the UI says the model will unload |
| Swap LoRAs without reloading | no | LoRAs are per job; measure the reload cost and show it |
| Memory reporting | backend-specific | the status bar shows "memory n/a" when unknown |

## MiniMax H3 Image

Supported by upstream stable-diffusion.cpp since its 2026/11/11 "Day-0" release
([docs/models/minimax_h3_image.md](https://github.com/leejet/stable-diffusion.cpp/blob/master/docs/models/minimax_h3_image.md)).
Its documented command:

```
sd-cli --diffusion-model minimax_h3_image_pruned_bf16.safetensors \
  --vae minimax_h3_image_vae_fp16.safetensors \
  --llm qwen3vl_32b_minimax_h3-Q4_K_M.gguf \
  -p "…" --cfg-scale 1.0 --steps 6 --sampling-method euler --sigmas minimax-h3-image \
  -W 1024 -H 1024 --rng cpu --offload-to-cpu --diffusion-fa --vae-tiling [-r ref.png …]
```

- The manifest fixes `sample_steps` 6, `cfg_scale` 1, `sample_method` euler and `scheduler`
  `minimax-h3-image` (the adapter passes it as the sigma schedule).
- Text encoder: MiniMax-H3's Qwen3-VL-32B, as `--llm`. No prompt expansion in sd.cpp.
- Up to 16 reference images (`-r`, repeatable), numbered `<Picture 1>`… in argument order; no
  editing prefix is added. Reference images work best with a short edge of 1024–2048 px.
- Width and height are aligned up to a multiple of 32. Start at 1024–2048; the model is native at
  about 16 MP, and larger canvases and more references use more memory.
- No mask input is documented, so there is no `mask` bind.
- Third-party GGUF builds of the diffusion model exist (Q8_0, Q5_K_M, Q4_K_M, Q3_K_M), said to load
  from build master-1088 on; not verified here.
- Backends (Metal, CUDA, Vulkan) aren't stated per model; measure with `app bench`.
