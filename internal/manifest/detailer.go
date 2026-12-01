package manifest

import "crucible/internal/engine"

// Detector is a YOLOv8 detection model file (Ultralytics .pt, or the
// safetensors stable-diffusion.cpp loads; a .pt is converted on first use).
type Detector struct {
	ID       string    `json:"id"`
	Path     string    `json:"path,omitempty"`
	Download *Download `json:"download,omitempty"`
	Notes    string    `json:"notes,omitempty"`
}

// Detailer is a manifest's detail pass: engine.Detailer with the detector
// named by its components.detectors id. It runs unless enabled is false.
type Detailer struct {
	Detector       string  `json:"detector"`
	Enabled        *bool   `json:"enabled,omitempty"`
	Label          string  `json:"label,omitempty"`
	Prompt         string  `json:"prompt,omitempty"`
	NegativePrompt string  `json:"negative_prompt,omitempty"`
	Strength       float64 `json:"strength,omitempty"`
	Steps          int     `json:"steps,omitempty"`
	CFGScale       float64 `json:"cfg_scale,omitempty"`
	SampleMethod   string  `json:"sample_method,omitempty"`
	Scheduler      string  `json:"scheduler,omitempty"`
	Confidence     float64 `json:"confidence,omitempty"`
	MaxObjects     int     `json:"max_objects,omitempty"`
	Size           int     `json:"size,omitempty"`
	Padding        int     `json:"padding,omitempty"`
	Dilate         int     `json:"dilate,omitempty"`
	Blur           float64 `json:"blur,omitempty"`
}

// Engine returns the pass with detectorPath for its detector.
func (d Detailer) Engine(detectorPath string) engine.Detailer {
	return engine.Detailer{
		Enabled: d.Enabled == nil || *d.Enabled, Detector: detectorPath,
		Prompt: d.Prompt, NegativePrompt: d.NegativePrompt, Strength: d.Strength, Steps: d.Steps,
		CFGScale: d.CFGScale, SampleMethod: d.SampleMethod, Scheduler: d.Scheduler, Confidence: d.Confidence,
		MaxObjects: d.MaxObjects, Size: d.Size, Padding: d.Padding, Dilate: d.Dilate, Blur: d.Blur,
	}
}

// DetectorByID finds a detector component.
func (c Components) DetectorByID(id string) (Detector, bool) {
	for _, d := range c.Detectors {
		if d.ID == id {
			return d, true
		}
	}
	return Detector{}, false
}
