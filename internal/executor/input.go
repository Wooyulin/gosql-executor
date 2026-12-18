package executor

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// inputNormalizer wraps an io.Reader to normalize terminal escape sequences and
// pasted CRLF line endings without doing extra blocking reads.
type inputNormalizer struct {
	r          io.Reader
	pending    []byte
	lastWasCR  bool
	lastCRTime time.Time
	nowFunc    func() time.Time
}

func newInputNormalizer(r io.Reader) *inputNormalizer {
	return &inputNormalizer{
		r:       r,
		nowFunc: time.Now,
	}
}

func (n *inputNormalizer) now() time.Time {
	if n.nowFunc != nil {
		return n.nowFunc()
	}
	return time.Now()
}

func (n *inputNormalizer) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	if len(n.pending) > 0 {
		copied := copy(p, n.pending)
		n.pending = n.pending[copied:]
		return copied, nil
	}

	bufSize := len(p)
	if bufSize < 256 {
		bufSize = 256
	}
	raw := make([]byte, bufSize)

	for {
		nr, err := n.r.Read(raw)
		var out []byte
		if nr > 0 {
			out = n.normalize(raw[:nr])
		}

		if len(out) == 0 {
			if err != nil {
				return 0, err
			}
			// Entire chunk was a dropped trailing '\n' from a split CRLF; read next chunk.
			continue
		}

		copied := copy(p, out)
		if copied < len(out) {
			n.pending = append(n.pending[:0], out[copied:]...)
			if err == io.EOF {
				// Drain pending bytes before surfacing io.EOF.
				return copied, nil
			}
		}
		return copied, err
	}
}

func (n *inputNormalizer) normalize(chunk []byte) []byte {
	out := make([]byte, 0, len(chunk))
	now := n.now()

	for i := 0; i < len(chunk); {
		if i == 0 && chunk[0] == '\n' && n.lastWasCR {
			n.lastWasCR = false
			if now.Sub(n.lastCRTime) < 100*time.Millisecond {
				i++
				continue
			}
		} else {
			n.lastWasCR = false
		}

		if chunk[i] == '\r' {
			if i+1 < len(chunk) && chunk[i+1] == '\n' {
				out = append(out, '\r')
				i += 2
				continue
			}
			if i == len(chunk)-1 {
				out = append(out, '\r')
				n.lastWasCR = true
				n.lastCRTime = now
				i++
				continue
			}
		}

		if bytes.HasPrefix(chunk[i:], []byte("\x1b[1;5D")) {
			out = append(out, "\x1b[1;3D"...)
			i += 6
			continue
		}
		if bytes.HasPrefix(chunk[i:], []byte("\x1b[1;5C")) {
			out = append(out, "\x1b[1;3C"...)
			i += 6
			continue
		}
		if bytes.HasPrefix(chunk[i:], []byte("\x1b\x7f")) || bytes.HasPrefix(chunk[i:], []byte("\x1b\x08")) {
			out = append(out, 0x17) // Ctrl+W (backward kill word)
			i += 2
			continue
		}

		out = append(out, chunk[i])
		i++
	}

	return out
}

func isInteractiveTerminal() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return false
	}
	inInfo, err := os.Stdin.Stat()
	if err != nil || (inInfo.Mode()&os.ModeCharDevice) == 0 {
		return false
	}
	outInfo, err := os.Stdout.Stat()
	if err != nil || (outInfo.Mode()&os.ModeCharDevice) == 0 {
		return false
	}
	return true
}

func defaultHistoryPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gosql_history")
}
