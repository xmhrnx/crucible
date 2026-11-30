package pngmeta

import (
	"bytes"
	"image"
	"image/png"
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
