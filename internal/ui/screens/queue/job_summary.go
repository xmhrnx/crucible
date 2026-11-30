// Package queue is the Queue screen: the running job, pending jobs you can
// reorder, pause or remove, and recently finished ones.
package queue

import (
	"fmt"
	"strings"

	"crucible/internal/jobs"
)

// summary is a one-line description of a job's parameters.
func summary(j *jobs.Job) string {
	p := j.Params
	parts := []string{fmt.Sprintf("%d×%d", p.Width, p.Height), fmt.Sprintf("%d steps", p.SampleSteps), p.SampleMethod,
		fmt.Sprintf("seed %d", p.Seed)}
	if p.BatchCount > 1 {
		parts = append(parts, fmt.Sprintf("×%d", p.BatchCount))
	}
	if len(p.LoRAs) > 0 {
		parts = append(parts, fmt.Sprintf("%d LoRA", len(p.LoRAs)))
	}
	return strings.Join(parts, " · ")
}

// prompt is the job's prompt on one line, or a placeholder.
func prompt(j *jobs.Job) string {
	s := strings.Join(strings.Fields(j.Params.Prompt), " ")
	if s == "" {
		return "(no prompt)"
	}
	return s
}
