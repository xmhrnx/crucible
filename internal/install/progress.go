// Package install downloads and sets up the engines the app runs: the
// prebuilt stable-diffusion.cpp release and the PyTorch environment with
// ComfyUI's engine. Downloads are pinned by version and, where the
// publisher's files are fixed, by SHA-256.
package install

// Progress receives an install's progress, from the installing goroutine.
// Any func may be nil.
type Progress struct {
	Step  func(msg string)
	Bytes func(done, total int64)
	Log   func(line string)
}

func (p *Progress) step(msg string) {
	if p != nil && p.Step != nil {
		p.Step(msg)
	}
	p.log(msg)
}

func (p *Progress) bytes(done, total int64) {
	if p != nil && p.Bytes != nil {
		p.Bytes(done, total)
	}
}

func (p *Progress) log(line string) {
	if p != nil && p.Log != nil {
		p.Log(line)
	}
}
