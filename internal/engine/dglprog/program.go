// Package dglprog extends the DGL program stable-diffusion.cpp renders for
// a generation request with the passes its request options can't express:
// staged sampling with a CFG and sampler per stage, a LoRA strength of its
// own on the text encoder, and detail passes on detected objects. The
// model-specific parts (loaders, prompt encoding, predictors, latent
// conversions) are reused from the rendered program, so they stay
// stable-diffusion.cpp's.
package dglprog

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"crucible/internal/engine"
)

// Program is a rendered generation program, line by line.
type Program struct {
	lines     []string
	mainStart int // the "fn main(…) {" line
	mainEnd   int // its closing "}" line
	funcs     []string
	counter   int
}

var mainRe = regexp.MustCompile(`^fn main\((.*)\) \{$`)

// Parse reads a rendered program.
func Parse(src string) (*Program, error) {
	p := &Program{lines: strings.Split(strings.TrimRight(src, "\n"), "\n"), mainStart: -1, mainEnd: -1}
	for i, l := range p.lines {
		if p.mainStart < 0 && mainRe.MatchString(l) {
			p.mainStart = i
		} else if p.mainStart >= 0 && l == "}" {
			p.mainEnd = i
			break
		}
	}
	if p.mainStart < 0 || p.mainEnd < 0 {
		return nil, errors.New("the generated program has no main function")
	}
	return p, nil
}

// Inputs are the tensor parameters of main, which the host binds.
func (p *Program) Inputs() []string {
	m := mainRe.FindStringSubmatch(p.lines[p.mainStart])
	var out []string
	for _, a := range splitTop(m[1]) {
		if a != "" {
			out = append(out, a)
		}
	}
	return out
}

// String renders the program with the added functions.
func (p *Program) String() string {
	return strings.Join(p.lines, "\n") + "\n" + strings.Join(p.funcs, "\n")
}

// SetVar replaces a value in the var block.
func (p *Program) SetVar(name, literal string) error {
	prefix := "    " + name + " = "
	for i := 0; i < p.mainStart; i++ {
		if strings.HasPrefix(p.lines[i], prefix) {
			p.lines[i] = prefix + literal
			return nil
		}
	}
	return fmt.Errorf("the program has no variable %s", name)
}

// find returns the index of the first main-body line with the prefix, and
// the line without its indentation.
func (p *Program) find(prefix string) (int, string) {
	for i := p.mainStart + 1; i < p.mainEnd; i++ {
		if t := strings.TrimSpace(p.lines[i]); strings.HasPrefix(t, prefix) {
			return i, t
		}
	}
	return -1, ""
}

// insert adds body lines before index i.
func (p *Program) insert(i int, lines ...string) {
	ins := make([]string, len(lines))
	for k, l := range lines {
		ins[k] = "    " + l
	}
	p.lines = append(p.lines[:i], append(ins, p.lines[i:]...)...)
	p.mainEnd += len(lines)
}

func (p *Program) name(prefix string) string {
	p.counter++
	return fmt.Sprintf("crucible_%s_%d", prefix, p.counter)
}

var textLoRARe = regexp.MustCompile(`^(\s*text_(\d+) = apply_lora\(\w+, lora_\d+, weight = )([^,]+)(, .*)$`)

// ApplyClipStrengths sets each LoRA's weight on the text encoder. sd.cpp
// numbers the LoRAs in request order (text_0 is the first LoRA's).
func (p *Program) ApplyClipStrengths(loras []engine.LoRA) {
	for i := p.mainStart + 1; i < p.mainEnd; i++ {
		m := textLoRARe.FindStringSubmatch(p.lines[i])
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		if n < len(loras) && loras[n].ClipStrength != nil {
			p.lines[i] = m[1] + num(*loras[n].ClipStrength) + m[4]
		}
	}
}

func num(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s
}

// guidance is the program's "guided = fn(pos, neg, scale = cfg_scale, …)".
type guidance struct {
	fn         string
	posArg     string
	negArg     string
	extra      string // literal options after scale
	allExtra   []string
	hasCFG     bool
	sourceLine int
}

func (p *Program) guidance() (guidance, error) {
	i, line := p.find("guided = ")
	if i < 0 {
		return guidance{}, errors.New("this model's program has no guidance step to change")
	}
	fn, args, ok := call(strings.TrimPrefix(line, "guided = "))
	if !ok || len(args) < 2 {
		return guidance{hasCFG: false, sourceLine: i}, nil
	}
	g := guidance{fn: fn, posArg: args[0], negArg: args[1], sourceLine: i}
	for _, a := range args[2:] {
		if k, v, ok := named(a); ok && k == "scale" && v == "cfg_scale" {
			g.hasCFG = true
			continue
		}
		g.allExtra = append(g.allExtra, a)
	}
	g.extra = literalOptions(g.allExtra)
	return g, nil
}

// guidedWith renders the guidance with another CFG scale, keeping every
// other argument of the program's own.
func (g guidance) guidedWith(scale float64) string {
	args := []string{g.posArg, g.negArg, "scale = " + num(scale)}
	args = append(args, g.allExtra...)
	return g.fn + "(" + strings.Join(args, ", ") + ")"
}

// ApplyStages splits the main sampling call into consecutive parts of the
// same schedule. Each stage continues from the previous one's noisy
// latent, as ComfyUI's KSamplerAdvanced pairs do.
func (p *Program) ApplyStages(stages []engine.Stage) error {
	if len(stages) == 0 {
		return nil
	}
	i, line := p.find("latent = sample(start, sigmas, predict = guided, ")
	if i < 0 {
		return errors.New("stages aren't supported for this model: its program doesn't sample in one call")
	}
	fn, args, ok := call(strings.TrimPrefix(line, "latent = "))
	if !ok || fn != "sample" {
		return errors.New("stages: unexpected sampling call")
	}
	var rest []string // everything but start, sigmas, predict and method
	for _, a := range args[3:] {
		if k, _, ok := named(a); ok && k == "method" {
			continue
		}
		rest = append(rest, a)
	}
	g, err := p.guidance()
	if err != nil {
		return err
	}
	total := p.name("steps")
	out := []string{total + " = tensor::numel(sigmas) - 1"}
	prevLatent, from := "start", "0"
	for k, st := range stages {
		predict := "guided"
		if st.CFGScale > 0 {
			if !g.hasCFG {
				return errors.New("stages: this model has no CFG scale to change per stage")
			}
			predict = p.name("guided")
			out = append(out, predict+" = "+g.guidedWith(st.CFGScale))
		}
		method := "method"
		if st.SampleMethod != "" {
			method = quote(st.SampleMethod)
		}
		to := total
		if st.UntilStep > 0 && k < len(stages)-1 {
			to = fmt.Sprintf("math::min(%d, %s)", st.UntilStep, total)
		}
		slice := fmt.Sprintf("sigmas[%s:%s + 1]", from, to)
		name := p.name("latent")
		out = append(out, fmt.Sprintf("%s = sample(%s, %s, predict = %s, method = %s, %s)",
			name, prevLatent, slice, predict, method, strings.Join(rest, ", ")))
		prevLatent, from = name, to
	}
	out = append(out, "latent = "+prevLatent)
	p.lines = append(p.lines[:i], p.lines[i+1:]...)
	p.mainEnd--
	p.insert(i, out...)
	return nil
}

// Var is a value from the var block as written, or "".
func (p *Program) Var(name string) string {
	prefix := "    " + name + " = "
	for i := 0; i < p.mainStart; i++ {
		if v, ok := strings.CutPrefix(p.lines[i], prefix); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
