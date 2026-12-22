package ebml

import (
	"bytes"
	"testing"
)

func TestVINTSizeRoundTrip(t *testing.T) {
	raw := AppendVINTSize(nil, 255)
	r := NewReader(bytes.NewReader(raw))
	size, unknown, err := r.ReadSize()
	if err != nil || unknown || size != 255 {
		t.Fatalf("size=%d unknown=%v err=%v", size, unknown, err)
	}
}
