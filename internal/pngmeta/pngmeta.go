// Package pngmeta stores the job that made an image inside the PNG, in a
// tEXt chunk, so dropping the image on the app restores its parameters.
package pngmeta

import (
	"bytes"
	"crucible/internal/appinfo"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
)

// Keyword is the tEXt keyword the job JSON is stored under.
const Keyword = appinfo.ID + "-job"

var signature = []byte("\x89PNG\r\n\x1a\n")

// ErrNoMetadata means the PNG has no job chunk.
var ErrNoMetadata = errors.New("no job metadata in this PNG")

// Insert returns png with a tEXt chunk holding text added before IEND,
// replacing an existing chunk with the same keyword.
func Insert(png []byte, text string) ([]byte, error) {
	chunks, err := split(png)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.Write(signature)
	for _, c := range chunks {
		if c.typ == "tEXt" && bytes.HasPrefix(c.data, []byte(Keyword+"\x00")) {
			continue
		}
		if c.typ == "IEND" {
			writeChunk(&out, "tEXt", append([]byte(Keyword+"\x00"), text...))
		}
		writeChunk(&out, c.typ, c.data)
	}
	return out.Bytes(), nil
}

// Read returns the job text stored in png.
func Read(png []byte) (string, error) {
	chunks, err := split(png)
	if err != nil {
		return "", err
	}
	for _, c := range chunks {
		if c.typ == "tEXt" && bytes.HasPrefix(c.data, []byte(Keyword+"\x00")) {
			return string(c.data[len(Keyword)+1:]), nil
		}
	}
	return "", ErrNoMetadata
}

// ReadFile reads the job text from a PNG file.
func ReadFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return Read(data)
}

type chunk struct {
	typ  string
	data []byte
}

func split(png []byte) ([]chunk, error) {
	if !bytes.HasPrefix(png, signature) {
		return nil, errors.New("not a PNG file")
	}
	r := bytes.NewReader(png[len(signature):])
	var out []chunk
	for {
		var n uint32
		if err := binary.Read(r, binary.BigEndian, &n); err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return nil, err
		}
		hdr := make([]byte, 4)
		if _, err := io.ReadFull(r, hdr); err != nil {
			return nil, err
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, err
		}
		if _, err := r.Seek(4, io.SeekCurrent); err != nil { // CRC
			return nil, err
		}
		out = append(out, chunk{string(hdr), data})
		if string(hdr) == "IEND" {
			return out, nil
		}
	}
}

func writeChunk(w *bytes.Buffer, typ string, data []byte) {
	_ = binary.Write(w, binary.BigEndian, uint32(len(data)))
	w.WriteString(typ)
	w.Write(data)
	crc := crc32.NewIEEE()
	crc.Write([]byte(typ))
	crc.Write(data)
	_ = binary.Write(w, binary.BigEndian, crc.Sum32())
}
