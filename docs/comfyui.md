# Importing ComfyUI workflows

Crucible can turn a ComfyUI workflow into a manifest. In the app, use **Import** in the model list or
the editor (or drop the file on the window); from a terminal:

```bash
go run ./cmd/app import-comfy workflow.json --out my-model.json
```

It reads the editor's workflow JSON (**Save** / **Export** in ComfyUI), the API JSON
(**Export (API)**), or a PNG ComfyUI saved, which carries both. Subgraphs, reroutes, primitive
nodes, switches, older group nodes, Impact Pack's basic pipes, bypassed and muted nodes are followed
the way ComfyUI runs them.

Nothing in the workflow is required. The importer starts where it can: the **Save Image** (or
Preview) node with the most work behind it, else the last **VAE Decode**, else the last sampler,
and walks back through the pipeline. A workflow without any of these (a loader-and-prompt group, a
half-built graph) still gives a manifest with its models, LoRAs and prompts, and the model's default
sampler settings. Nodes it doesn't know are stepped over; an architecture it can't tell is guessed and
flagged. Model files are looked up by their ComfyUI names in the models folder from Settings
(ComfyUI's layout: `checkpoints`, `diffusion_models`/`unet`, `text_encoders`/`clip`, `vae`, `loras`,
`upscale_models`, `ultralytics/bbox`). Pass `--models dir` to look elsewhere, for example
ComfyUI's own `models` folder. Files it can't find are listed; the manifest points where they'd be,
so the editor shows them as missing.

After an import the app lists what didn't carry over or was approximated; the CLI prints it.

## What carries over

| In the workflow | In the manifest |
| --- | --- |
| Load Checkpoint, Load Diffusion Model, Unet Loader (GGUF) | `model` / `diffusion_model` |
| Load CLIP, DualCLIPLoader, TripleCLIPLoader (and GGUF ones) | text encoders, by role (`clip_l`, `clip_g`, `t5xxl`, `llm`) |
| Load VAE | `vae` |
| Load LoRA, LoraLoaderModelOnly, rgthree Power Lora Loader | manifest LoRAs, on by default, with their strengths; a different CLIP strength becomes `clip_strength` |
| CLIP Set Last Layer | `clip_skip` |
| ModelSamplingAuraFlow / SD3 shift | `flow_shift` |
| FluxGuidance | the guidance default |
| CLIPTextEncode, TextEncodeQwenImageEdit(Plus), TextEncodeQwenImage21, MiniMax H3 Image conditioning | the prompt defaults; edit encoders make an edit manifest |
| Empty Latent Image (and SD3/Flux 2 ones) | the size and batch defaults |
| VAE Encode of a Load Image, VAE Encode for Inpaint, Set Latent Noise Mask | an image (and mask) input with the denoise as strength |
| KSampler, SamplerCustomAdvanced with KSamplerSelect + BasicScheduler | steps, CFG, sampler, scheduler defaults |
| KSamplerAdvanced pairs continuing one schedule | [`stages`](manifest.md#stages) with each one's CFG and sampler |
| A second KSampler after Upscale Latent (By), or after an upscale model on the decoded image | the [highres pass](manifest.md#bind-targets): scale, denoise, steps, upscaler (model) |
| A second KSampler at the same size | a highres pass with upscaler `none` (a refine) |
| FaceDetailer with an Ultralytics bbox detector | a [detailer](manifest.md#detailers) with its prompt (or wildcard), denoise, steps, CFG, sampler, threshold, dilation, feather, guide size and crop factor, and a switch in the form |
| Split/Join Image with Alpha around the image | `output.keep_alpha` |

Samplers and schedulers keep their ComfyUI names on the PyTorch backend (`--torch`); for
stable-diffusion.cpp they map to its names, or to the nearest one with a note (`uni_pc` → `dpm++2m`).

## What doesn't

- A refiner model in a KSamplerAdvanced chain: its stage runs with the first model.
- The highres pass's own CFG and sampler: it uses the first pass's.
- SAM refinement and segmentation detectors in FaceDetailer: the detail pass uses dilated boxes.
- MaskDetailer, DetailerForEach and other SEGS pipelines, ControlNet, IPAdapter, regional and area
  conditioning, image resizes after decoding, and custom nodes the importer doesn't know. They're
  named in the notes.
- Prompts produced by other nodes when the workflow runs (prompt enhancers, string concatenation):
  enter the prompt in the form.
- Embeddings written as `embedding:name` stay as text.
