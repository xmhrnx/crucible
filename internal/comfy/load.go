package comfy

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Load reads a workflow file: workflow JSON in either format, or a PNG
// ComfyUI saved (its "prompt" and "workflow" text chunks). The API prompt
// is preferred in a PNG: its values are already named and resolved.
func Load(path string) (*Graph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(data, pngMagic) {
		return Parse(data)
	}
	chunks, err := pngText(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	for _, key := range []string{"prompt", "workflow"} {
		if text, ok := chunks[key]; ok {
			if g, err := Parse([]byte(text)); err == nil {
				return g, nil
			}
		}
	}
	return nil, fmt.Errorf("%s has no ComfyUI workflow in it", filepath.Base(path))
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// pngText returns a PNG's tEXt, zTXt and iTXt chunks by keyword.
func pngText(data []byte) (map[string]string, error) {
	out := map[string]string{}
	r := bytes.NewReader(data[len(pngMagic):])
	for {
		var head struct {
			Len  uint32
			Type [4]byte
		}
		if err := binary.Read(r, binary.BigEndian, &head); err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return out, err
		}
		if int64(head.Len) > int64(r.Len()) {
			return out, errors.New("truncated PNG")
		}
		body := make([]byte, head.Len)
		if _, err := io.ReadFull(r, body); err != nil {
			return out, err
		}
		if _, err := r.Seek(4, io.SeekCurrent); err != nil { // CRC
			return out, err
		}
		switch string(head.Type[:]) {
		case "tEXt":
			if k, v, ok := bytes.Cut(body, []byte{0}); ok {
				out[string(k)] = latin1(v)
			}
		case "zTXt":
			if k, v, ok := bytes.Cut(body, []byte{0}); ok && len(v) > 1 {
				if text, err := inflate(v[1:]); err == nil {
					out[string(k)] = latin1(text)
				}
			}
		case "iTXt":
			if t, ok := itxt(body); ok {
				k, _, _ := bytes.Cut(body, []byte{0})
				out[string(k)] = t
			}
		case "IEND":
			return out, nil
		}
	}
}

// itxt reads an iTXt chunk's UTF-8 text.
func itxt(body []byte) (string, bool) {
	_, rest, ok := bytes.Cut(body, []byte{0})
	if !ok || len(rest) < 2 {
		return "", false
	}
	compressed := rest[0] == 1
	rest = rest[2:]
	for i := 0; i < 2; i++ { // language tag, translated keyword
		if _, rest, ok = bytes.Cut(rest, []byte{0}); !ok {
			return "", false
		}
	}
	if compressed {
		text, err := inflate(rest)
		return string(text), err == nil
	}
	return string(rest), true
}

func inflate(b []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(io.LimitReader(zr, 64<<20))
}

// latin1 decodes tEXt's ISO-8859-1. ComfyUI writes UTF-8 there anyway,
// so text that is valid UTF-8 is kept as it is.
func latin1(b []byte) string {
	s := string(b)
	if strings.ToValidUTF8(s, "�") == s {
		return s
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// IsWorkflow reports whether a file holds a ComfyUI workflow (and not,
// say, a Crucible manifest or a plain image).
func IsWorkflow(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	if bytes.HasPrefix(data, pngMagic) {
		chunks, _ := pngText(data)
		_, p := chunks["prompt"]
		_, w := chunks["workflow"]
		return p || w
	}
	_, err = Parse(data)
	return err == nil
}
