package worker

import "regexp"

// causeRe matches the lines that say why a worker died: ggml and sd.cpp
// asserts and errors, C++ exceptions, and Go's own fatal messages. After a
// crash Go dumps every goroutine, which pushes them out of the log ring.
var causeRe = regexp.MustCompile(`GGML_ASSERT|GGML_ABORT|ggml_abort|\[ERROR\]|error:|terminating|libc\+\+abi|std::bad_alloc|out of memory|fatal error:|^panic:|^SIG[A-Z]+: |failed to allocate|Insufficient Memory|kIOGPUCommandBufferCallbackError`)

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

// Causes are the first lines of the run that looked like the reason it
// failed, oldest first.
func (c *Client) Causes() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.causes...)
}
