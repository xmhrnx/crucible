package comfy

// widgetNames are the widget values of nodes, in the order the editor
// saves them (widgets_values). A seed widget is followed by the editor's
// "control after generate" value, which setWidgets skips.
var widgetNames = map[string][]string{
	"KSampler":         {"seed", "steps", "cfg", "sampler_name", "scheduler", "denoise"},
	"KSamplerAdvanced": {"add_noise", "noise_seed", "steps", "cfg", "sampler_name", "scheduler", "start_at_step", "end_at_step", "return_with_leftover_noise"},

	"CheckpointLoaderSimple":      {"ckpt_name"},
	"CheckpointLoader":            {"config_name", "ckpt_name"},
	"UNETLoader":                  {"unet_name", "weight_dtype"},
	"UnetLoaderGGUF":              {"unet_name"},
	"UnetLoaderGGUFAdvanced":      {"unet_name", "dequant_dtype", "patch_dtype", "patch_on_device"},
	"CLIPLoader":                  {"clip_name", "type", "device"},
	"CLIPLoaderGGUF":              {"clip_name", "type"},
	"DualCLIPLoader":              {"clip_name1", "clip_name2", "type", "device"},
	"DualCLIPLoaderGGUF":          {"clip_name1", "clip_name2", "type"},
	"TripleCLIPLoader":            {"clip_name1", "clip_name2", "clip_name3"},
	"TripleCLIPLoaderGGUF":        {"clip_name1", "clip_name2", "clip_name3"},
	"QuadrupleCLIPLoader":         {"clip_name1", "clip_name2", "clip_name3", "clip_name4"},
	"VAELoader":                   {"vae_name"},
	"LoraLoader":                  {"lora_name", "strength_model", "strength_clip"},
	"LoraLoader|pysssss":          {"lora_name", "strength_model", "strength_clip"},
	"LoraLoaderModelOnly":         {"lora_name", "strength_model"},
	"UpscaleModelLoader":          {"model_name"},
	"UltralyticsDetectorProvider": {"model_name"},
	"SAMLoader":                   {"model_name", "device_mode"},

	"CLIPTextEncode":              {"text"},
	"CLIPSetLastLayer":            {"stop_at_clip_layer"},
	"TextEncodeQwenImageEdit":     {"prompt"},
	"TextEncodeQwenImageEditPlus": {"prompt"},
	"FluxGuidance":                {"guidance"},
	"ModelSamplingAuraFlow":       {"shift"},
	"ModelSamplingSD3":            {"shift"},
	"ModelSamplingFlux":           {"max_shift", "base_shift", "width", "height"},
	"ModelSamplingDiscrete":       {"sampling", "zsnr"},
	"CFGNorm":                     {"strength"},

	"EmptyLatentImage":      {"width", "height", "batch_size"},
	"EmptySD3LatentImage":   {"width", "height", "batch_size"},
	"EmptyFlux2LatentImage": {"width", "height", "batch_size"},
	"LatentUpscale":         {"upscale_method", "width", "height", "crop"},
	"LatentUpscaleBy":       {"upscale_method", "scale_by"},
	"ImageScale":            {"upscale_method", "width", "height", "crop"},
	"ImageScaleBy":          {"upscale_method", "scale_by"},
	"VAEEncodeForInpaint":   {"grow_mask_by"},
	"LoadImage":             {"image"},
	"LoadImageMask":         {"image", "channel"},
	"SaveImage":             {"filename_prefix"},

	"KSamplerSelect": {"sampler_name"},
	"BasicScheduler": {"scheduler", "steps", "denoise"},
	"RandomNoise":    {"noise_seed"},
	"CFGGuider":      {"cfg"},

	"FaceDetailer": {"guide_size", "guide_size_for", "max_size", "seed", "steps", "cfg", "sampler_name", "scheduler",
		"denoise", "feather", "noise_mask", "force_inpaint", "bbox_threshold", "bbox_dilation", "bbox_crop_factor",
		"sam_detection_hint", "sam_dilation", "sam_threshold", "sam_bbox_expansion", "sam_mask_hint_threshold",
		"sam_mask_hint_use_negative", "drop_size", "wildcard", "cycle", "inpaint_model", "noise_mask_feather",
		"tiled_encode", "tiled_decode"},
}
