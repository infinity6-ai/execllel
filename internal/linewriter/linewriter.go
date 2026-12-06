package linewriter

import (
	"bytes"
	"fmt"
	"math"
	"strings"
)

// DefaultMax is the default maximum byte size of a line fragment (64 KB).
const DefaultMax = 64 * 1024

// Line represents a captured output line or incomplete chunk.
type Line struct {
	Line       string
	Incomplete bool
}

// LineWriter buffers written data and emits lines or chunks to the OnLine callback.
// Note: LineWriter is not safe for concurrent use by multiple goroutines.
type LineWriter struct {
	// Max is the maximum number of bytes allowed in a single line or line chunk.
	// If 0, DefaultMax (64 KB) is used.
	// If negative, no maximum length limit is enforced.
	Max int
	// OnLine is invoked whenever a full line or a line chunk is emitted.
	OnLine func(line *Line) error
	// OnClose is optionally invoked when Close() is called, after flushing all remaining data.
	OnClose func() error
	buf     bytes.Buffer
	closed  bool
}

func (l *LineWriter) max() int {
	if l.Max == 0 {
		return DefaultMax
	}
	if l.Max < 0 {
		return math.MaxInt
	}
	return l.Max
}

func (l *LineWriter) Write(data []byte) (int, error) {
	if l.closed {
		return 0, fmt.Errorf("write on closed LineWriter")
	}
	if len(data) == 0 {
		return 0, nil
	}
	_, err := l.buf.Write(data)
	if err != nil {
		return 0, fmt.Errorf("failed to write to line buffer: %w", err)
	}

	err = l.drain(false)
	if err != nil {
		return len(data), fmt.Errorf("failed to drain line buffer: %w", err)
	}
	return len(data), nil
}

func (l *LineWriter) drain(flush bool) error {
	max := l.max()
	for l.buf.Len() > 0 {
		bufBytes := l.buf.Bytes()
		idx := bytes.IndexByte(bufBytes, '\n')

		if idx >= 0 {
			contentLen := idx
			if contentLen > 0 && bufBytes[contentLen-1] == '\r' {
				contentLen--
			}
			if contentLen <= max {
				lineBytes := l.buf.Next(idx + 1)
				err := l.send(string(lineBytes[:contentLen]), false)
				if err != nil {
					return fmt.Errorf("failed to send complete line: %w", err)
				}
				continue
			}
		}

		if l.buf.Len() >= max {
			chunk := l.buf.Next(max)
			err := l.send(string(chunk), true)
			if err != nil {
				return fmt.Errorf("failed to send chunk line: %w", err)
			}
			continue
		}

		if flush {
			lineBytes := l.buf.Next(l.buf.Len())
			content := strings.TrimSuffix(string(lineBytes), "\r")
			err := l.send(content, true)
			if err != nil {
				return fmt.Errorf("failed to send flushed line: %w", err)
			}
			continue
		}

		break
	}
	return nil
}

func (l *LineWriter) send(content string, incomplete bool) error {
	if l.OnLine == nil {
		return fmt.Errorf("onLine callback is nil")
	}
	err := l.OnLine(&Line{Line: content, Incomplete: incomplete})
	if err != nil {
		return fmt.Errorf("onLine callback failed: %w", err)
	}
	return nil
}

// Flush emits any remaining buffered bytes as an incomplete line.
func (l *LineWriter) Flush() error {
	if l.closed {
		return fmt.Errorf("flush on closed LineWriter")
	}
	err := l.drain(true)
	if err != nil {
		return fmt.Errorf("failed to flush line buffer: %w", err)
	}
	return nil
}

// Close flushes any remaining buffered bytes, invokes OnClose if defined, and marks the writer as closed.
// Subsequent calls to Close are no-ops and return nil.
func (l *LineWriter) Close() error {
	if l.closed {
		return nil
	}
	l.closed = true

	err := l.drain(true)
	if err != nil {
		return fmt.Errorf("failed to flush line buffer during close: %w", err)
	}
	if l.OnClose != nil {
		err = l.OnClose()
		if err != nil {
			return fmt.Errorf("onClose callback failed: %w", err)
		}
	}
	return nil
}
