package linewriter

import (
	"fmt"
	"sync"
)

// EventType defines the type of event emitted by LineWriterChannel.
type EventType int

const (
	// EventWriterOpen is emitted when a new LineWriter is registered via NewWriter.
	EventWriterOpen EventType = iota
	// EventLine is emitted when a LineWriter produces a complete or chunked line.
	EventLine
	// EventWriterClose is emitted when a LineWriter is closed.
	EventWriterClose
)

func (e EventType) String() string {
	switch e {
	case EventWriterOpen:
		return "WriterOpen"
	case EventLine:
		return "Line"
	case EventWriterClose:
		return "WriterClose"
	default:
		return fmt.Sprintf("EventType(%d)", e)
	}
}

// Event represents an event emitted to the LineWriterChannel.
type Event[T any] struct {
	Type   EventType
	State  T
	Line   *Line
	Writer *LineWriter
}

// LineWriterChannel multiplexes events from multiple LineWriters into a single channel.
// It is safe for concurrent use by multiple goroutines.
type LineWriterChannel[T any] struct {
	events chan Event[T]
	done   chan struct{}
	closed bool
	mu     sync.Mutex
	wg     sync.WaitGroup
}

// LineChannel is an alias for LineWriterChannel.
type LineChannel[T any] = LineWriterChannel[T]

// NewLineWriterChannel creates a new LineWriterChannel with the specified buffer capacity.
// If capacity is negative, an unbuffered channel is created.
func NewLineWriterChannel[T any](capacity int) *LineWriterChannel[T] {
	if capacity < 0 {
		capacity = 0
	}
	return &LineWriterChannel[T]{
		events: make(chan Event[T], capacity),
		done:   make(chan struct{}),
	}
}

// New creates a new LineWriterChannel with the specified buffer capacity.
func New[T any](capacity int) *LineWriterChannel[T] {
	return NewLineWriterChannel[T](capacity)
}

// Channel returns the receive-only channel of events.
func (lc *LineWriterChannel[T]) Channel() <-chan Event[T] {
	return lc.events
}

// IsClosed returns true if the LineWriterChannel has been closed.
func (lc *LineWriterChannel[T]) IsClosed() bool {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return lc.closed
}

func (lc *LineWriterChannel[T]) send(event Event[T]) error {
	lc.mu.Lock()
	if lc.closed {
		lc.mu.Unlock()
		return fmt.Errorf("line writer channel is closed")
	}
	lc.wg.Add(1)
	lc.mu.Unlock()
	defer lc.wg.Done()

	select {
	case <-lc.done:
		return fmt.Errorf("line writer channel is closed")
	case lc.events <- event:
		return nil
	}
}

// NewWriter creates and registers a new LineWriter for the given state.
// Emits an EventWriterOpen event to the channel.
// If max is provided, the first value specifies the maximum line length for the writer.
// Returns an error if the LineWriterChannel is closed.
func (lc *LineWriterChannel[T]) NewWriter(state T, max ...int) (*LineWriter, error) {
	maxVal := 0
	if len(max) > 0 {
		maxVal = max[0]
	}

	writer := &LineWriter{
		Max: maxVal,
	}

	err := lc.send(Event[T]{
		Type:   EventWriterOpen,
		State:  state,
		Writer: writer,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to register new writer: %w", err)
	}

	writer.OnLine = func(line *Line) error {
		err := lc.send(Event[T]{
			Type:   EventLine,
			State:  state,
			Line:   line,
			Writer: writer,
		})
		if err != nil {
			return fmt.Errorf("failed to send line event: %w", err)
		}
		return nil
	}

	writer.OnClose = func() error {
		err := lc.send(Event[T]{
			Type:   EventWriterClose,
			State:  state,
			Writer: writer,
		})
		if err != nil {
			return fmt.Errorf("failed to send close event: %w", err)
		}
		return nil
	}

	return writer, nil
}

// Close closes the LineWriterChannel, unblocks any pending sends, and closes the event channel.
// Subsequent calls to Close are no-ops and return nil.
func (lc *LineWriterChannel[T]) Close() error {
	lc.mu.Lock()
	if lc.closed {
		lc.mu.Unlock()
		return nil
	}
	lc.closed = true
	close(lc.done)
	lc.mu.Unlock()

	lc.wg.Wait()
	close(lc.events)
	return nil
}
