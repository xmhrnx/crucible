package engine

// Stage is one part of a staged sampling run. It samples from the end of
// the previous stage to UntilStep (0: to the end); zero values keep the
// job's own setting.
type Stage struct {
	UntilStep    int     `json:"until_step,omitempty"`
	CFGScale     float64 `json:"cfg_scale,omitempty"`
	SampleMethod string  `json:"sample_method,omitempty"`
}

// Detailer finds objects with a YOLOv8 detector and repaints each one in a
// crop at Size, as ADetailer and Impact Pack's FaceDetailer do. Zero
// values take the defaults below or the job's own setting.
type Detailer struct {
	Enabled  bool   `json:"enabled"`
	Detector string `json:"detector"` // YOLOv8 detection model (.pt or converted .safetensors)
	// Prompt and NegativePrompt replace the job's prompts for the crops;
	// empty uses the job's.
	Prompt         string  `json:"prompt,omitempty"`
	NegativePrompt string  `json:"negative_prompt,omitempty"`
	Strength       float64 `json:"strength,omitempty"` // denoise, default 0.4
	Steps          int     `json:"steps,omitempty"`
	CFGScale       float64 `json:"cfg_scale,omitempty"`
	SampleMethod   string  `json:"sample_method,omitempty"`
	Scheduler      string  `json:"scheduler,omitempty"`
	Confidence     float64 `json:"confidence,omitempty"`  // default 0.3
	MaxObjects     int     `json:"max_objects,omitempty"` // default 4
	Size           int     `json:"size,omitempty"`        // crop resolution, default 512
	Padding        int     `json:"padding,omitempty"`     // pixels around each box, default 32
	Dilate         int     `json:"dilate,omitempty"`      // mask growth in pixels, default 4
	Blur           float64 `json:"blur,omitempty"`        // mask feathering, default 4
}

// Detailer defaults.
const (
	DetailStrength   = 0.4
	DetailConfidence = 0.3
	DetailMaxObjects = 4
	DetailSize       = 512
	DetailPadding    = 32
	DetailDilate     = 4
	DetailBlur       = 4.0
)

// NeedsProgram reports passes the plain generation call can't express.
func (p Params) NeedsProgram() bool {
	if len(p.Stages) > 1 {
		return true
	}
	for _, d := range p.Detailers {
		if d.Enabled {
			return true
		}
	}
	for _, l := range p.LoRAs {
		if l.ClipStrength != nil && *l.ClipStrength != l.Strength {
			return true
		}
	}
	return false
}
