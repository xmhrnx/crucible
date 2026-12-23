package jobs

import (
	"errors"
	"fmt"
	"maps"
	"math/rand"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"crucible/internal/engine"
	"crucible/internal/manifest"
)

// Status of a job.
type Status int

// Job statuses.
const (
	Pending Status = iota
	Running
	Done
	Failed
	Canceled
)

func (s Status) String() string {
	return [...]string{"pending", "running", "done", "failed", "canceled"}[s]
}

// Output is one image or video a job produced.
type Output struct {
	Path  string
	Seed  int64
	Index int
}

// Job is one engine run: one set of parameters, batch_count images or one video.
type Job struct {
	ID           string
	Group        string // jobs enqueued together (a batch folder) share it
	GroupIndex   int
	GroupSize    int
	ManifestPath string
	Manifest     *manifest.Manifest // snapshot taken at enqueue time
	Values       Values
	Params       engine.Params
	InputName    string
	InputImages  []string
	// Warmup marks a job that only loads the model (WarmupJob): its output
	// is discarded and it isn't listed among finished jobs.
	Warmup bool

	Status Status
	Paused bool
	// Cancelling is set from the cancel request until the job ends.
	Cancelling bool

	Phase         string
	Step, Total   int
	LoadComponent string
	LoadDone      int64
	LoadTotal     int64
	Preview       string
	Started       time.Time
	Finished      time.Time
	StepTimes     []time.Duration
	lastStep      time.Time

	Outputs []Output
	Err     string
	Timings *engine.Timings

	// Activity is the engine's latest log message for this job.
	Activity string
	// Reading is set while the engine reads a model file's weights, which
	// it does lazily, also after sampling has started.
	Reading *Reading
	// Segments > 1 means the engine streams the model through the GPU in
	// that many pieces because it doesn't fit the memory budget.
	Segments int
	// Phases are the finished phases with how long each took.
	Phases     []PhaseTime
	phaseStart time.Time

	Remote Remote `json:"-"`
	reqID  string
	settle func(*Job)
}

// Reading is a model file whose weights are being read: Tensors of the
// file's Total are needed.
type Reading struct {
	File           string
	Tensors, Total int
	Since          time.Time
}

// PhaseTime is how long one phase of a job took.
type PhaseTime struct {
	Phase string
	Took  time.Duration
}

// PhaseElapsed is how long the current phase has been running.
func (j *Job) PhaseElapsed() time.Duration {
	if j.phaseStart.IsZero() {
		return 0
	}
	return time.Since(j.phaseStart)
}

// enterPhase records the end of the current phase and starts the next.
func (j *Job) enterPhase(phase string) {
	if phase == j.Phase {
		return
	}
	now := time.Now()
	if j.Phase != "" && !j.phaseStart.IsZero() {
		j.Phases = append(j.Phases, PhaseTime{j.Phase, now.Sub(j.phaseStart)})
	}
	j.Phase, j.phaseStart = phase, now
}

// Base is the folder relative paths of the job's manifest resolve against.
func (j *Job) Base() string { return filepath.Dir(j.ManifestPath) }

// Fraction is how far the job is, from 0 to 1, counting load as 10%.
func (j *Job) Fraction() float64 {
	switch j.Status {
	case Done:
		return 1
	case Pending:
		return 0
	}
	if j.Phase == engine.PhaseLoad {
		if j.LoadTotal > 0 {
			return 0.1 * float64(j.LoadDone) / float64(j.LoadTotal)
		}
		return 0
	}
	if j.Total == 0 {
		return 0.1
	}
	batch := max(j.Params.BatchCount, 1)
	done := len(j.Outputs)*j.Total + j.Step
	return 0.1 + 0.9*float64(done)/float64(batch*j.Total)
}

// ETA estimates the time left from the mean step time so far.
func (j *Job) ETA() time.Duration {
	if len(j.StepTimes) == 0 || j.Total == 0 {
		return 0
	}
	var sum time.Duration
	for _, d := range j.StepTimes {
		sum += d
	}
	mean := sum / time.Duration(len(j.StepTimes))
	batch := max(j.Params.BatchCount, 1)
	left := batch*j.Total - len(j.StepTimes)
	return mean * time.Duration(max(left, 0))
}

var jobCounter atomic.Int64

func newID() string {
	return fmt.Sprintf("j%d-%04x", time.Now().Unix()%100000, jobCounter.Add(1))
}

// Plan turns the form into jobs: one per image in batch mode, one
// otherwise. Seeds follow each seed input's mode.
//
// When batch images have their own prompts and the form's prompt is
// empty, an image without one has nothing to run with: it is skipped and
// its path returned in skipped. With none left that's an error.
func Plan(doc *manifest.Doc, v Values) (jobs []*Job, skipped []string, err error) {
	return plan(doc, v, nil)
}

func plan(doc *manifest.Doc, v Values, provider Remote) (jobs []*Job, skipped []string, err error) {
	m := manifest.Clone(doc.Manifest)
	if provider == nil {
		m = m.ForGeneration()
	}
	groups, err := imageGroups(m, v)
	if err != nil {
		return nil, nil, err
	}
	imgID, per := perImage(m, v)
	iv, hasImage := v[imgID].(ImageValue)
	if per != nil && UsesOwnPrompts(iv) && FormPrompt(m, v) == "" {
		kept := groups[:0:0]
		for _, imgs := range groups {
			if len(imgs) == 1 && strings.TrimSpace(per[imgs[0]].Prompt) == "" {
				skipped = append(skipped, imgs[0])
				continue
			}
			kept = append(kept, imgs)
		}
		if len(kept) == 0 {
			return nil, skipped, errors.New("no image has a prompt: write one in the form or give the images their own")
		}
		groups = kept
	}
	// Keep the batch list and overrides on the form. Copying them into
	// every job and its history record would take quadratic space.
	base := make(Values, len(v))
	maps.Copy(base, v)
	// Callers using the original file (including older job files) may
	// omit the automatically supplied sampling controls.
	for _, in := range m.Inputs {
		if _, ok := base[in.ID]; ok || in.Type != manifest.TypeEnum || provider != nil {
			continue
		}
		if len(engine.SamplingChoices(m.Backend, in.Bind.First())) > 0 {
			base[in.ID] = DefaultFor(m, in)
		}
	}
	if hasImage {
		iv.PerImage = nil
		base[imgID] = iv
	}
	seed := seedOf(m, v)
	group := newID()
	jobs = make([]*Job, 0, len(groups))
	for i, imgs := range groups {
		s := seed.next(i, v.batch(m))
		if iv.Mode == engine.ModeBatch {
			base[imgID] = ImageValue{Mode: engine.ModeBatch, Paths: imgs}
		}
		jv := base.Clone()
		var prompt, negative string
		if len(imgs) == 1 && per != nil {
			if o, ok := per[imgs[0]]; ok && !o.IsZero() {
				if prompt, negative, err = applyOverride(m, jv, o); err != nil {
					return nil, nil, fmt.Errorf("%s: %w", filepath.Base(imgs[0]), err)
				}
			}
		}
		var p engine.Params
		if provider != nil {
			p = remoteParams(m, jv, imgs, s)
		} else {
			p, err = Resolve(m, doc.Dir(), jv, imgs, s)
			if err != nil {
				return nil, nil, err
			}
		}
		if prompt != "" {
			p.Prompt = prompt
		}
		if negative != "" {
			p.NegativePrompt = negative
		}
		name := "txt2img"
		if p.VideoFrames > 0 {
			name = "txt2vid"
			if len(p.RefVideos)+len(p.RefAudios) > 0 {
				name = "ref2vid"
			}
		}
		if len(imgs) > 0 {
			name = strings.TrimSuffix(filepath.Base(imgs[0]), filepath.Ext(imgs[0]))
			if len(imgs) > 1 {
				name += fmt.Sprintf("+%d", len(imgs)-1)
			}
		}
		jobs = append(jobs, &Job{
			ID: newID(), Group: group, GroupIndex: i, GroupSize: len(groups),
			ManifestPath: doc.Path, Manifest: m, Values: jv, Params: p,
			InputName: name, InputImages: imgs, Remote: provider,
		})
	}
	return jobs, skipped, nil
}

// perImage is the batch image input's id and its per-image overrides.
func perImage(m *manifest.Manifest, v Values) (string, map[string]ImageOverride) {
	for _, in := range m.Inputs {
		if in.Type != manifest.TypeImage || in.Bind.First() == "end_image" || !Visible(in, v) {
			continue
		}
		iv, _ := v[in.ID].(ImageValue)
		if iv.Mode == engine.ModeBatch {
			return in.ID, iv.PerImage
		}
		return in.ID, nil
	}
	return "", nil
}

func imageGroups(m *manifest.Manifest, v Values) ([][]string, error) {
	for i := range m.Inputs {
		in := &m.Inputs[i]
		if in.Type != manifest.TypeImage || in.Bind.First() == "end_image" || !Visible(*in, v) {
			continue
		}
		iv, _ := v[in.ID].(ImageValue)
		files, err := ExpandImages(iv)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			if in.Required {
				return nil, fmt.Errorf("add an image to %q first", in.DisplayLabel())
			}
			return [][]string{nil}, nil
		}
		switch iv.Mode {
		case engine.ModeBatch:
			out := make([][]string, len(files))
			for k, f := range files {
				out[k] = []string{f}
			}
			return out, nil
		case engine.ModeMultiRef:
			n := in.MaxRefs
			if n <= 0 {
				n = 1
			}
			return [][]string{files[:min(n, len(files))]}, nil
		default:
			return [][]string{files[:1]}, nil
		}
	}
	return [][]string{nil}, nil
}

type seedPlan struct {
	base int64
	mode string
	rng  *rand.Rand
}

func seedOf(m *manifest.Manifest, v Values) seedPlan {
	sp := seedPlan{mode: "random", rng: rand.New(rand.NewSource(time.Now().UnixNano()))}
	for _, in := range m.Inputs {
		if in.Type == manifest.TypeSeed {
			if s, ok := v[in.ID].(SeedValue); ok {
				sp.base, sp.mode = s.Seed, s.Mode
			}
		}
	}
	if sp.base < 0 {
		sp.mode = "random"
	}
	return sp
}

func (s seedPlan) next(i, batch int) int64 {
	switch s.mode {
	case "fixed":
		return s.base
	case "increment":
		return s.base + int64(i*batch)
	}
	return s.rng.Int63n(1 << 32)
}

func (v Values) batch(m *manifest.Manifest) int {
	for _, in := range m.Inputs {
		if in.Bind.First() == "batch_count" {
			if n, ok := number(v[in.ID]); ok && n >= 1 {
				return int(n)
			}
		}
	}
	return 1
}
