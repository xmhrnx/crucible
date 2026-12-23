package pngmeta

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	out, err := Insert(buf.Bytes(), `{"seed":42}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Fatalf("decode after insert: %v", err)
	}
	got, err := Read(out)
	if err != nil || got != `{"seed":42}` {
		t.Fatalf("got %q, %v", got, err)
	}
	out2, _ := Insert(out, `{"seed":7}`)
	if got, _ := Read(out2); got != `{"seed":7}` {
		t.Fatalf("replace: got %q", got)
	}
}

func TestStreamPreservesOtherChunks(t *testing.T) {
	// Include a non-job tEXt chunk, payloads bigger than the stream
	// buffer, and multiple copies of the old job.
	var src, want bytes.Buffer
	chunk := func(w *bytes.Buffer, typ, data string) {
		binary.Write(w, binary.BigEndian, uint32(len(data)))
		w.WriteString(typ)
		w.WriteString(data)
		binary.Write(w, binary.BigEndian, crc32.ChecksumIEEE([]byte(typ+data)))
	}
	for _, w := range []*bytes.Buffer{&src, &want} {
		w.Write(signature)
		chunk(w, "tEXt", "comment\x00keep me")
		for range 2 {
			if w == &src {
				chunk(w, "tEXt", prefix+"old")
			}
			chunk(w, "IDAT", strings.Repeat("pixel", 100000))
		}
		if w == &want {
			chunk(w, "tEXt", prefix+"new")
		}
		chunk(w, "IEND", "")
	}
	var out bytes.Buffer
	if err := InsertTo(&out, bytes.NewReader(src.Bytes()), "new"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), want.Bytes()) {
		t.Fatal("unrelated PNG chunks changed or duplicate job persisted")
	}
	for _, cut := range []int{0, 7, 12, 400000, src.Len() - 12, src.Len() - 1} {
		if err := InsertTo(io.Discard, bytes.NewReader(src.Bytes()[:cut]), "new"); err == nil {
			t.Errorf("accepted PNG truncated at byte %d", cut)
		}
	}
}
