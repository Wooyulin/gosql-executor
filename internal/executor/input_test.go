package executor

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

type chunkReader struct {
	chunks [][]byte
	idx    int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if c.idx >= len(c.chunks) {
		return 0, io.EOF
	}
	n := copy(p, c.chunks[c.idx])
	if n < len(c.chunks[c.idx]) {
		c.chunks[c.idx] = c.chunks[c.idx][n:]
	} else {
		c.idx++
	}
	return n, nil
}

func TestInputNormalizerCRLFAndKeys(t *testing.T) {
	input := "SELECT 1\r\n\r\nFROM dual;\r\n" +
		"\x1b[1;5D" +
		"\x1b[1;5C" +
		"\x1b\x7f" +
		"\x1b\x08" +
		"\x1b[200~中文粘贴\x1b[201~"

	norm := newInputNormalizer(strings.NewReader(input))
	gotBytes, err := io.ReadAll(norm)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}

	want := "SELECT 1\r\rFROM dual;\r" +
		"\x1b[1;3D" +
		"\x1b[1;3C" +
		"\x17" +
		"\x17" +
		"\x1b[200~中文粘贴\x1b[201~"

	if string(gotBytes) != want {
		t.Fatalf("normalized mismatch:\ngot:  %q\nwant: %q", string(gotBytes), want)
	}
}

func TestInputNormalizerSplitCRLFAcrossReads(t *testing.T) {
	cr := &chunkReader{
		chunks: [][]byte{
			[]byte("SELECT 1\r"),
			[]byte("\nFROM dual;"),
		},
	}
	now := time.Unix(1000, 0)
	norm := &inputNormalizer{
		r: cr,
		nowFunc: func() time.Time {
			return now
		},
	}

	got, err := io.ReadAll(norm)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	want := "SELECT 1\rFROM dual;"
	if string(got) != want {
		t.Fatalf("split CRLF got %q, want %q", string(got), want)
	}
}

func TestInputNormalizerChunkContainingOnlyDroppedLF(t *testing.T) {
	cr := &chunkReader{
		chunks: [][]byte{
			[]byte("abc\r"),
			[]byte("\n"),
			[]byte("def"),
		},
	}
	now := time.Unix(1000, 0)
	norm := &inputNormalizer{
		r: cr,
		nowFunc: func() time.Time {
			return now
		},
	}

	buf := make([]byte, 32)
	var out bytes.Buffer
	for {
		n, err := norm.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	if out.String() != "abc\rdef" {
		t.Fatalf("got %q, want %q", out.String(), "abc\rdef")
	}
}

func TestInputNormalizerSmallReadBufferDrainsPending(t *testing.T) {
	norm := newInputNormalizer(strings.NewReader("\x1b[1;5Dhello"))
	buf := make([]byte, 2)
	var out bytes.Buffer
	for {
		n, err := norm.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Read failed: %v", err)
		}
	}
	if out.String() != "\x1b[1;3Dhello" {
		t.Fatalf("got %q, want %q", out.String(), "\x1b[1;3Dhello")
	}
}
