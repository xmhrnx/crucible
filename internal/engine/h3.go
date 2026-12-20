package engine

const (
	H3Frames = 56
	H3FPS    = 24
)

func h3Capability(ref bool) Capability {
	c := Capability{
		Key: "minimax-h3", Label: "MiniMax H3 · First and last frames", SDCpp: true, NativeOnly: true, Video: true, Audio: true, VAE3D: true, VAECount: 1,
		Tasks: []string{"txt2vid", "img2vid"}, TextEncoders: []string{"llm", "llm_vision", "embeddings_connectors"}, RequiredRoles: []string{"llm"},
		Binds: with(videoBinds, "end_image"), Modes: []Mode{ModeSingle, ModeBatch},
		MultipleOf: 32, DefaultSize: "864x480", SizeOptions: []string{"864x480", "480x864", "512x512", "1280x704", "704x1280"},
		DefaultSteps: 20, DefaultCFG: 1, DefaultSampler: "euler", RecommendedRNG: "cpu",
		Fixed:      map[string]any{"fps": H3FPS},
		PromptHelp: "Describe the motion, voices, sound effects and music. Leave both frames empty for text to video.",
	}
	if ref {
		c.Key = "minimax-h3-ref2va"
		c.Label = "MiniMax H3 · Media references"
		c.Tasks = []string{"txt2vid", "ref2vid"}
		c.Binds = with(clipBinds, "ref_images", "ref_videos", "ref_video_audio", "ref_audios")
		c.Modes = []Mode{ModeMultiRef}
		c.MaxRefs = 16
		c.PromptHelp = "Describe the scene and sound. Refer to uploads in order, for example <Picture 1>, <Video 1> and <Audio 1>."
	}
	return c
}
