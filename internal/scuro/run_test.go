package scuro

import (
	"io"
	"strings"
	"testing"
)

func TestOutputLimit(t *testing.T) {
	b := limitBuffer{limit: 4}
	// os/exec copies from a pipe through io.Copy.
	n, err := io.Copy(&b, io.LimitReader(strings.NewReader("123456"), 6))
	if err != nil || n != 6 || !b.overflow || b.data.String() != "1234" {
		t.Fatalf("n=%d err=%v buffer=%+v", n, err, b)
	}
}
