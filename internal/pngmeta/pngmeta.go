// Package pngmeta stores the job that made an image inside the PNG, in a
// tEXt chunk, so dropping the image on the app restores its parameters.
package pngmeta

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"strings"

	"crucible/internal/appinfo"
)

// Keyword is the tEXt keyword the job JSON is stored under.
const Keyword = appinfo.ID + "-job"
const prefix = Keyword + "\x00"

var signature = []byte("\x89PNG\r\n\x1a\n")

// ErrNoMetadata means the PNG has no job chunk.
var ErrNoMetadata = errors.New("no job metadata in this PNG")

// Insert returns png with the job metadata added or replaced.
func Insert(png []byte, text string) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(len(png) + len(text) + len(prefix) + 12)
	if err := InsertTo(&out, bytes.NewReader(png), text); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// InsertTo streams the original chunks and their CRCs unchanged, replacing
// any previous job chunks with one tEXt chunk just before IEND.
func InsertTo(dst io.Writer, src io.Reader, text string) error {
	w := bufio.NewWriterSize(dst, 64<<10)
	_, err := process(src, w, text)
	if err != nil {
		return err
	}
	return w.Flush()
}

// Read returns the job text stored in png.
func Read(png []byte) (string, error) {
	return process(bytes.NewReader(png), nil, "")
}

// ReadFile reads the job text from a PNG file.
func ReadFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return process(f, nil, "")
}

// process reads metadata when dst is nil, otherwise it rewrites the PNG.
// Keep only a fixed-size buffer and the job text, even for large IDATs.
func process(src io.Reader, dst *bufio.Writer, text string) (string, error) {
	r := bufio.NewReaderSize(src, 64<<10)
	var header [8]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || !bytes.Equal(header[:], signature) {
		return "", errors.New("not a PNG file")
	}
	if dst != nil {
		if _, err := dst.Write(signature); err != nil {
			return "", err
		}
	}
	var job strings.Builder
	found := false
	for {
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return "", err
		}
		n := int64(binary.BigEndian.Uint32(header[:4]))
		if n > 1<<31-1 {
			return "", errors.New("invalid PNG chunk length")
		}
		typ := string(header[4:])
		isJob := false
		if typ == "tEXt" && n >= int64(len(prefix)) {
			b, err := r.Peek(len(prefix))
			if err != nil {
				return "", err
			}
			isJob = string(b) == prefix
		}
		if isJob && dst == nil && !found {
			found = true
			if _, err := r.Discard(len(prefix)); err != nil {
				return "", err
			}
			if _, err := io.CopyN(&job, r, n-int64(len(prefix))); err != nil {
				return "", err
			}
			n = 0
		}
		var out io.Writer
		if dst != nil && !isJob {
			if typ == "IEND" {
				if err := writeJob(dst, text); err != nil {
					return "", err
				}
			}
			if _, err := dst.Write(header[:]); err != nil {
				return "", err
			}
			out = dst
		}
		if err := transfer(r, out, n+4); err != nil { // data and CRC
			return "", err
		}
		if typ == "IEND" {
			if dst == nil && !found {
				return "", ErrNoMetadata
			}
			return job.String(), nil
		}
	}
}

// transfer copies or skips exactly n bytes without allocating per chunk.
func transfer(r *bufio.Reader, dst io.Writer, n int64) error {
	for n > 0 {
		size := int(min(n, int64(r.Size())))
		b, err := r.Peek(size)
		if err != nil {
			return err
		}
		if dst != nil {
			if _, err := dst.Write(b); err != nil {
				return err
			}
		}
		if _, err := r.Discard(size); err != nil {
			return err
		}
		n -= int64(size)
	}
	return nil
}

// writeJob writes the tEXt chunk that holds the job.
func writeJob(w *bufio.Writer, text string) error {
	data := []byte("tEXt" + prefix + text)
	chunk := make([]byte, 0, len(data)+8)
	chunk = binary.BigEndian.AppendUint32(chunk, uint32(len(data)-4))
	chunk = append(chunk, data...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(data))
	_, err := w.Write(chunk)
	return err
}
