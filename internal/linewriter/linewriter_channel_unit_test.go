package linewriter_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/infinity6-ai/execllel/internal/linewriter"
	"github.com/stretchr/testify/require"
)

func TestUnitLineWriterChannel(t *testing.T) {
	type testScenario struct {
		name string
		fn   func(t *testing.T)
	}

	scenarios := []testScenario{
		{
			name: "Single writer lifecycle emits Open, Line, and Close",
			fn: func(t *testing.T) {
				hub := linewriter.New[string](10)
				defer func() {
					require.NoError(t, hub.Close())
				}()

				w, err := hub.NewWriter("writer-1")
				require.NoError(t, err)
				require.NotNil(t, w)

				n, err := w.Write([]byte("line one\n"))
				require.NoError(t, err)
				require.Equal(t, 9, n)

				require.NoError(t, w.Close())

				// Drain events from channel
				events := hub.Channel()

				e1 := <-events
				require.Equal(t, linewriter.EventWriterOpen, e1.Type)
				require.Equal(t, "writer-1", e1.State)
				require.Equal(t, w, e1.Writer)

				e2 := <-events
				require.Equal(t, linewriter.EventLine, e2.Type)
				require.Equal(t, "writer-1", e2.State)
				require.Equal(t, &linewriter.Line{Line: "line one", Incomplete: false}, e2.Line)

				e3 := <-events
				require.Equal(t, linewriter.EventWriterClose, e3.Type)
				require.Equal(t, "writer-1", e3.State)
			},
		},
		{
			name: "Multiple writers multiplex into same channel",
			fn: func(t *testing.T) {
				hub := linewriter.New[string](20)

				wStdout, err := hub.NewWriter("stdout")
				require.NoError(t, err)

				wStderr, err := hub.NewWriter("stderr")
				require.NoError(t, err)

				_, err = wStdout.Write([]byte("hello stdout\n"))
				require.NoError(t, err)

				_, err = wStderr.Write([]byte("hello stderr\n"))
				require.NoError(t, err)

				require.NoError(t, wStdout.Close())
				require.NoError(t, wStderr.Close())
				require.NoError(t, hub.Close())

				var collected []linewriter.Event[string]
				for event := range hub.Channel() {
					collected = append(collected, event)
				}

				require.Len(t, collected, 6)
				require.Equal(t, linewriter.EventWriterOpen, collected[0].Type)
				require.Equal(t, "stdout", collected[0].State)

				require.Equal(t, linewriter.EventWriterOpen, collected[1].Type)
				require.Equal(t, "stderr", collected[1].State)

				require.Equal(t, linewriter.EventLine, collected[2].Type)
				require.Equal(t, "stdout", collected[2].State)
				require.Equal(t, "hello stdout", collected[2].Line.Line)

				require.Equal(t, linewriter.EventLine, collected[3].Type)
				require.Equal(t, "stderr", collected[3].State)
				require.Equal(t, "hello stderr", collected[3].Line.Line)

				require.Equal(t, linewriter.EventWriterClose, collected[4].Type)
				require.Equal(t, "stdout", collected[4].State)

				require.Equal(t, linewriter.EventWriterClose, collected[5].Type)
				require.Equal(t, "stderr", collected[5].State)
			},
		},
		{
			name: "Writer with custom max length produces chunked lines",
			fn: func(t *testing.T) {
				hub := linewriter.New[int](10)

				w, err := hub.NewWriter(42, 5)
				require.NoError(t, err)

				_, err = w.Write([]byte("1234567890\n"))
				require.NoError(t, err)
				require.NoError(t, w.Close())
				require.NoError(t, hub.Close())

				var lines []linewriter.Line
				for ev := range hub.Channel() {
					if ev.Type == linewriter.EventLine {
						lines = append(lines, *ev.Line)
					}
				}

				require.Len(t, lines, 2)
				require.Equal(t, linewriter.Line{Line: "12345", Incomplete: true}, lines[0])
				require.Equal(t, linewriter.Line{Line: "67890", Incomplete: false}, lines[1])
			},
		},
		{
			name: "NewWriter on closed channel returns error",
			fn: func(t *testing.T) {
				hub := linewriter.New[string](5)
				require.False(t, hub.IsClosed())
				require.NoError(t, hub.Close())
				require.True(t, hub.IsClosed())

				_, err := hub.NewWriter("blocked")
				require.Error(t, err)
				require.Contains(t, err.Error(), "closed")
			},
		},
		{
			name: "Write on writer after channel close returns error",
			fn: func(t *testing.T) {
				hub := linewriter.New[string](5)
				w, err := hub.NewWriter("writer")
				require.NoError(t, err)

				require.NoError(t, hub.Close())

				_, err = w.Write([]byte("message\n"))
				require.Error(t, err)
				require.Contains(t, err.Error(), "closed")
			},
		},
		{
			name: "Close on writer after channel close returns error",
			fn: func(t *testing.T) {
				hub := linewriter.New[string](5)
				w, err := hub.NewWriter("writer")
				require.NoError(t, err)

				require.NoError(t, hub.Close())

				err = w.Close()
				require.Error(t, err)
				require.Contains(t, err.Error(), "closed")
			},
		},
		{
			name: "Double close on channel is safe",
			fn: func(t *testing.T) {
				hub := linewriter.New[string](5)
				require.NoError(t, hub.Close())
				require.NoError(t, hub.Close())
			},
		},
		{
			name: "Negative capacity produces unbuffered channel",
			fn: func(t *testing.T) {
				hub := linewriter.New[string](-1)
				require.NotNil(t, hub)
				require.NoError(t, hub.Close())
			},
		},
		{
			name: "Concurrent writers do not deadlock or drop messages",
			fn: func(t *testing.T) {
				const numWriters = 10
				const linesPerWriter = 20

				hub := linewriter.New[string](numWriters * linesPerWriter * 3)

				var writeWg sync.WaitGroup
				writeWg.Add(numWriters)

				for i := 0; i < numWriters; i++ {
					go func(id int) {
						defer writeWg.Done()
						state := fmt.Sprintf("worker-%d", id)
						w, err := hub.NewWriter(state)
						require.NoError(t, err)

						for j := 0; j < linesPerWriter; j++ {
							_, err := w.Write([]byte(fmt.Sprintf("msg-%d\n", j)))
							require.NoError(t, err)
						}
						require.NoError(t, w.Close())
					}(i)
				}

				writeWg.Wait()
				require.NoError(t, hub.Close())

				lineCount := 0
				openCount := 0
				closeCount := 0
				for ev := range hub.Channel() {
					switch ev.Type {
					case linewriter.EventWriterOpen:
						openCount++
					case linewriter.EventLine:
						lineCount++
					case linewriter.EventWriterClose:
						closeCount++
					}
				}

				require.Equal(t, numWriters, openCount)
				require.Equal(t, numWriters*linesPerWriter, lineCount)
				require.Equal(t, numWriters, closeCount)
			},
		},
		{
			name: "EventType String representation",
			fn: func(t *testing.T) {
				require.Equal(t, "WriterOpen", linewriter.EventWriterOpen.String())
				require.Equal(t, "Line", linewriter.EventLine.String())
				require.Equal(t, "WriterClose", linewriter.EventWriterClose.String())
				require.Equal(t, "EventType(99)", linewriter.EventType(99).String())
			},
		},
	}

	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			s.fn(t)
		})
	}
}
