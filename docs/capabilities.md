# Architecture capabilities

> The bind table below is checked against the pinned `stable-diffusion.h` (option keys, see
> `third_party/stable-diffusion.cpp/docs/guides/c_api.md`). The per-architecture rows describe what
> the validator and wizard allow (`internal/engine/capabilities.go`); rows other than MiniMax H3
> Image haven't been run against real weights yet.

Bind targets map to `engine.Params` fields; the sd.cpp field names are listed so the
`internal/engine/sdcpp` adapter has one place to look.

| Bind target | `engine.Params` | sd.cpp generation option key |
| --- | --- | --- |
| `prompt` / `negative_prompt` | `Prompt` / `NegativePrompt` | `prompt` / `negative_prompt` |
| `sample_steps` | `SampleSteps` | `sample.steps` |
| `cfg_scale` / `img_cfg_scale` / `guidance` | `CFGScale` / `ImgCFGScale` / `Guidance` | `sample.guidance.txt_cfg` / `.img_cfg` / `.distilled_guidance` |
| `sample_method` | `SampleMethod` | `sample.method` |
| `scheduler` | `Scheduler` | `sample.scheduler`, or `sample.sigmas` for a sigma preset (`minimax-h3-image`, `p-h3-image`, `qwen-image-2.1-turbo`, `hyperflow-h3-flash-4/6/8`) |
| `width`, `height` | `Width`, `Height` | `width`, `height` |
| `video_frames`, `fps` | `VideoFrames`, `FPS` | `video_frames`, `fps` |
| `seed`, `batch_count` | `Seed`, `BatchCount` | `seed`, `batch_count` |
| `strength` | `Strength` | `strength` |
| `clip_skip`, `eta`, `flow_shift` | `ClipSkip`, `Eta`, `FlowShift` | `clip_skip`, `sample.eta`, `sample.flow_shift` |
| `init_image`, `ref_images`, `mask` | `InitImage`, `RefImages`, `Mask` | `init_image`, `ref_images`, `mask_image` (U8 tensors) |
| `loras` | `LoRAs` | `loras` (`sd_lora_t` path + multiplier) |

Load-time options map to context keys: components to `model_path`, `diffusion_model_path`,
`vae_path`, `clip_l_path`, `clip_g_path`, `t5xxl_path`, `llm_path`, `llm_vision_path`,
`clip_vision_path`, `taesd_path`; `flash_attention` to `flash_attn_mode=on`;
`offload_params_to_cpu` to `params_backend=*=cpu`; `keep_text_encoder_on_cpu` /
`keep_vae_on_cpu` to `backend=te=cpu,vae=cpu`; `weight_type` to `wtype`; `threads` to `n_threads`;
`rng` to `rng_type`; `vae_tiling` to the per-job `vae_tiling.enabled`.

## Per architecture

| Architecture | Components | Text encoder roles | Modes | Max refs | Extra binds |
| --- | --- | --- | --- | --- | --- |
| `z-image`, `z-image-turbo` | `diffusion_model`, `vae` | `llm` | — | — | `flow_shift` |
| `chroma` | `diffusion_model`, `vae` | `t5xxl` | — | — | `flow_shift` |
| `minimax-h3` | `diffusion_model`, `vae`, `audio_vae` | `llm` | single, batch | — | Wan video controls plus `end_image`, fixed 24 fps, stereo sound |
| `minimax-h3-ref2va` | `diffusion_model`, `vae`, `audio_vae` | `llm` | multi_ref | 16 per field | H3 with `ref_images`, `ref_videos`, `ref_video_audio`, `ref_audios`. No keyframes. |
| `hunyuan-video-1.5` | `diffusion_model`, `vae` | `llm`, `t5xxl` | single, batch | — | Same binds as `wan` |
| `wan` | `diffusion_model`, `vae` | `t5xxl`, `clip_vision` for 2.1 I2V | single, batch | — | `prompt`, `negative_prompt`, `sample_steps`, `cfg_scale`, `sample_method`, `scheduler`, `width`, `height`, `seed`, `init_image`, `flow_shift`, `video_frames`, `fps`, `loras` |
| `sd1` | `model` or `diffusion_model` + `vae` | `clip_l` | single, batch | — | `clip_skip` |
| `sdxl` | `model` or `diffusion_model` + `vae` | `clip_l`, `clip_g` | single, batch | — | `clip_skip` |
| `sd3` | `diffusion_model`, `vae` | `clip_l`, `clip_g`, `t5xxl` | single, batch | — | `flow_shift` |
| `flux-dev` | `diffusion_model`, `vae` | `clip_l`, `t5xxl` | single, batch | — | `guidance`, `flow_shift` |
| `flux-kontext` | `diffusion_model`, `vae` | `clip_l`, `t5xxl` | single, batch, multi_ref | 4 | `guidance`, `flow_shift`, `ref_images` |
| `qwen-image` | `diffusion_model`, `vae` | `llm` | single, batch | — | `flow_shift` |
| `qwen-image-edit` | `diffusion_model`, `vae` | `llm`, `llm_vision` | single, batch, multi_ref | 3 | `flow_shift`, `ref_images` |
| `minimax-h3-image` | `diffusion_model`, `vae` | `llm`, `llm_vision` (optional) | single, batch, multi_ref | 16 | see below |

Image architectures other than `minimax-h3-image` accept `prompt`, `negative_prompt`, `sample_steps`, `cfg_scale`,
`sample_method`, `scheduler`, `width`, `height`, `seed`, `batch_count` and `loras`.
Those with image inputs also accept `strength`, `eta`, `init_image` and `mask`.
Z-Image, Z-Image Turbo, Chroma and both video families require stable-diffusion.cpp.

## Known limits (to measure with the pinned version)

| Question | Assumed now | Effect in the app |
| --- | --- | --- |
| Sharded weights | not supported for any component | validation offers "Convert to single GGUF" |
| Clean mid-run cancel | yes: `sd_cancel_generation` | Cancel keeps the model loaded |
| Swap LoRAs without reloading | yes: LoRAs are a per-generation option | no reload when LoRAs change |
| Memory reporting | not in the C API | the status bar shows "memory n/a" |
| Weight loading | lazy: on the first generation | the first job's "Loading model" phase includes the weight load |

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

- The manifest fixes `sample_steps` at 6 and `cfg_scale` at 1. Create defaults to
  `euler` and the `minimax-h3-image` schedule. This distilled model works best
  with these defaults.
- Text encoder: MiniMax-H3's Qwen3-VL-32B, as `--llm`, including its vision tower and DeepStack
  mergers; when the vision tower is a separate file (an `mmproj` GGUF), pass it as `llm_vision`.
  No prompt expansion in sd.cpp.
- Up to 16 reference images (`-r`, repeatable), numbered `<Picture 1>`… in argument order; no
  editing prefix is added. Reference images work best with a short edge of 1024–2048 px.
  Crucible scales references down to a 1024 px short edge by default (`engine_options.reference_size`
  changes it): sd.cpp feeds each one to the Qwen3-VL vision tower at up to ~12.8 MP and keeps its
  latent at up to a 2048 px short edge, so a full-size photo costs thousands of tokens in the 32B
  encoder and in every diffusion step.
- On Apple GPUs the VAE runs on the CPU whatever `keep_vae_on_cpu` says. It is built from 3-D
  convolutions, and ggml's Metal backend has no `im2col_3d`, so on the GPU each one falls back to a
  scalar kernel (`kernel_conv_3d`) and VAE-encoding one reference took over five minutes.
- Width and height are aligned up to a multiple of 32. Start at 1024–2048; the model is native at
  about 16 MP, and larger canvases and more references use more memory.
- No mask input is documented, so there is no `mask` bind.
- Third-party GGUF builds of the diffusion model exist (Q8_0, Q5_K_M, Q4_K_M, Q3_K_M), said to load
  from build master-1088 on; not verified here.
- Backends (Metal, CUDA, Vulkan) aren't stated per model; measure with `app bench`.
