package worker

import "regexp"

// causeRe matches the lines that say why a worker died: ggml and sd.cpp
// asserts and errors, C++ exceptions, and Go's own fatal messages. After a
// crash Go dumps every goroutine, which pushes them out of the log ring.
var causeRe = regexp.MustCompile(`GGML_ASSERT|GGML_ABORT|ggml_abort|\[ERROR\]|error:|terminating|^Exception 0x[0-9a-fA-F]+ |libc\+\+abi|std::bad_alloc|out of memory|fatal error:|^panic:|^SIG[A-Z]+: |failed to allocate|Insufficient Memory|kIOGPUCommandBufferCallbackError`)

// noteCause keeps the first few cause lines of the current run.
func (c *Client) noteCause(line string) {
	if !causeRe.MatchString(line) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.causes) < 4 {
		c.causes = append(c.causes, line)
	}
}

// noteLast keeps the engine's last three log lines, which say how far a
// run got when native code crashes without a message of its own.
func (c *Client) noteLast(line string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last = append(c.last, line)
	if len(c.last) > 3 {
		c.last = c.last[1:]
	}
}

// LastLines are the engine's last log lines before it stopped.
func (c *Client) LastLines() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.last...)
}

// Causes are the first lines of the run that looked like the reason it
// failed, oldest first.
func (c *Client) Causes() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.causes...)
}

// causeHints explain crash lines that say little on their own.
var causeHints = []struct {
	re   *regexp.Regexp
	hint string
}{
	{regexp.MustCompile(`ggml_block\.hpp.*in_features`),
		"A model file's layer shapes don't match what this model builds: usually a file meant for a different model, such as a prompt-rewriting language model in the text encoder slot"},
	{regexp.MustCompile(`^Exception 0xc0000005 `),
		"stable-diffusion.cpp read memory it doesn't own (an access violation); the engine's last lines below show which step it was on"},
}

// Hint explains the causes in plain words, or returns "".
func Hint(causes []string) string {
	for _, c := range causes {
		for _, h := range causeHints {
			if h.re.MatchString(c) {
				return h.hint
			}
		}
	}
	return ""
}
