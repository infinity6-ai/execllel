package capture

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/internal/linewriter"
	"github.com/infinity6-ai/execllel/must"
)

// EnvShowCommands is the environment variable used by execllel to enable printing full command lines.
const EnvShowCommands = "EXECLLEL_SHOW_COMMANDS"

// Options configures line capturing and prefixed streaming.
type Options struct {
	// Out is the destination writer for prefixed lines (defaults to os.Stderr).
	Out io.Writer

	// MaxLineLen specifies the maximum byte size of a line before chunking (0 = default 64KB).
	MaxLineLen int

	// ChannelSize configures the buffer size of the underlying line channel (0 = default 1024).
	ChannelSize int

	// IDWidth specifies the column width for padding IDs to align columns.
	IDWidth int

	// Color explicitly enables or disables ANSI coloring for IDs (nil = auto-detect via TTY and NO_COLOR).
	Color *bool

	// ShowCommands prints the command line when tasks start (defaults to os.Getenv(EnvShowCommands)).
	ShowCommands bool
}

type safeWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *safeWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func (s *safeWriter) Unwrap() io.Writer {
	return s.w
}

// Capture manages concurrent line prefixing for multiple command streams.
type Capture struct {
	opts         Options
	safeOut      io.Writer
	channel      *linewriter.LineWriterChannel[string]
	drainWg      sync.WaitGroup
	idWidth      int
	maxLineLen   int
	color        bool
	showCommands bool

	mu      sync.Mutex
	writers map[string][]*linewriter.LineWriter
	closed  bool
}

// New creates a new running Capture instance with the provided options.
func New(opts Options) *Capture {
	out := opts.Out
	if out == nil {
		out = os.Stderr
	}

	chanSize := opts.ChannelSize
	if chanSize <= 0 {
		chanSize = 1024
	}

	colorEnabled := false
	if opts.Color != nil {
		colorEnabled = *opts.Color
	} else {
		colorEnabled = DetectColor(out)
	}

	showCmds := opts.ShowCommands
	if !showCmds {
		switch strings.ToLower(os.Getenv(EnvShowCommands)) {
		case "1", "true", "yes", "always":
			showCmds = true
		}
	}

	c := &Capture{
		opts:         opts,
		safeOut:      &safeWriter{w: out},
		channel:      linewriter.New[string](chanSize),
		idWidth:      opts.IDWidth,
		maxLineLen:   opts.MaxLineLen,
		color:        colorEnabled,
		showCommands: showCmds,
		writers:      make(map[string][]*linewriter.LineWriter),
	}

	c.drainWg.Add(1)
	go c.drainLoop()

	return c
}

func (c *Capture) formatTimestamp(t time.Time) string {
	return FormatTimestamp(t, c.color)
}

func (c *Capture) drainLoop() {
	defer c.drainWg.Done()
	for ev := range c.channel.Channel() {
		if ev.Type == linewriter.EventLine && ev.Line != nil {
			sep := FormatSep(ev.Line.Incomplete, c.color)
			ts := c.formatTimestamp(time.Now())
			msg := fmt.Sprintf("%s %s %s %s\n", ts, ev.State, sep, ev.Line.Line)
			_, err := c.safeOut.Write([]byte(msg))
			must.Must(err)
		}
	}
}

// SetIDWidth updates the column width for aligning IDs.
func (c *Capture) SetIDWidth(width int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if width > c.idWidth {
		c.idWidth = width
	}
}

// FormatID formats and pads an ID according to the configured column width and color settings.
func (c *Capture) FormatID(id string) string {
	c.mu.Lock()
	width := c.idWidth
	if len(id) > width {
		width = len(id)
	}
	color := c.color
	c.mu.Unlock()
	return FormatID(id, width, color)
}

// StartedCommand writes a standardized lifecycle start line to the output stream,
// optionally appending the full command line if ShowCommands is enabled.
func (c *Capture) StartedCommand(cmd *execpool.Command) {
	if cmd == nil {
		return
	}
	c.SetIDWidth(len(cmd.ID))
	tag := c.FormatID(cmd.ID)
	ts := c.formatTimestamp(time.Now())
	suffix := ""
	if c.showCommands && len(cmd.Cmd) > 0 {
		suffix = fmt.Sprintf(": %s", strings.Join(cmd.Cmd, " "))
	}
	msg := fmt.Sprintf("%s %s %s started%s\n", ts, tag, FormatStars(c.color), suffix)
	_, err := c.safeOut.Write([]byte(msg))
	must.Must(err)
}

// Started writes a standardized lifecycle start line to the output stream.
func (c *Capture) Started(id string) {
	c.SetIDWidth(len(id))
	tag := c.FormatID(id)
	ts := c.formatTimestamp(time.Now())
	msg := fmt.Sprintf("%s %s %s started\n", ts, tag, FormatStars(c.color))
	_, err := c.safeOut.Write([]byte(msg))
	must.Must(err)
}

// Skipped writes a standardized lifecycle skipped line to the output stream.
func (c *Capture) Skipped(id string) {
	c.SetIDWidth(len(id))
	tag := c.FormatID(id)
	ts := c.formatTimestamp(time.Now())
	msg := fmt.Sprintf("%s %s %s skipped\n", ts, tag, FormatStars(c.color))
	_, err := c.safeOut.Write([]byte(msg))
	must.Must(err)
}

// Completed writes a standardized lifecycle completion line to the output stream.
// It automatically closes the command's stream writers before printing.
func (c *Capture) Completed(res *execpool.CommandResult) {
	if res == nil || res.Command == nil {
		return
	}
	id := res.Command.ID
	c.Done(id)
	c.SetIDWidth(len(id))
	tag := c.FormatID(id)
	stars := FormatStars(c.color)
	ts := c.formatTimestamp(time.Now())

	statusStr := "unknown"
	exitStr := "none"
	durStr := "unknown"

	if res.Status != "" {
		statusStr = string(res.Status)
	}
	if res.StartTime != nil && res.EndTime != nil {
		durStr = res.EndTime.Sub(*res.StartTime).String()
	}

	var msg string
	if res.Signal != "" {
		msg = fmt.Sprintf("%s %s %s %s (signal: %s, duration: %s)\n", ts, tag, stars, statusStr, res.Signal, durStr)
	} else {
		if res.ExitCode != nil {
			exitStr = fmt.Sprintf("%d", *res.ExitCode)
		}
		msg = fmt.Sprintf("%s %s %s %s (exit: %s, duration: %s)\n", ts, tag, stars, statusStr, exitStr, durStr)
	}
	_, err := c.safeOut.Write([]byte(msg))
	must.Must(err)
}

// Attach creates and returns prefixed stdout and stderr line writers for the given command ID.
func (c *Capture) Attach(id string) (stdout io.Writer, stderr io.Writer, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil, nil, fmt.Errorf("capture is closed: cannot attach id %s", id)
	}

	var maxArgs []int
	if c.maxLineLen > 0 {
		maxArgs = []int{c.maxLineLen}
	}

	if len(id) > c.idWidth {
		c.idWidth = len(id)
	}
	width := c.idWidth

	formattedID := FormatID(id, width, c.color)
	outTag := fmt.Sprintf("%s %s", formattedID, FormatStreamTag(1, c.color))
	errTag := fmt.Sprintf("%s %s", formattedID, FormatStreamTag(2, c.color))

	outWriter, err := c.channel.NewWriter(outTag, maxArgs...)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create stdout line writer for %s: %w", id, err)
	}

	errWriter, err := c.channel.NewWriter(errTag, maxArgs...)
	if err != nil {
		_ = outWriter.Close()
		return nil, nil, fmt.Errorf("failed to create stderr line writer for %s: %w", id, err)
	}

	c.writers[id] = []*linewriter.LineWriter{outWriter, errWriter}
	return outWriter, errWriter, nil
}

// AttachCommand configures the given execpool.Command to stream prefixed lines through Capture.
func (c *Capture) AttachCommand(cmd *execpool.Command) error {
	stdout, stderr, err := c.Attach(cmd.ID)
	if err != nil {
		return fmt.Errorf("failed to attach command %s to capture: %w", cmd.ID, err)
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return nil
}

// Done closes the line writers for the given command ID, ensuring all buffered output is flushed.
func (c *Capture) Done(id string) {
	c.mu.Lock()
	writers := c.writers[id]
	delete(c.writers, id)
	c.mu.Unlock()

	for _, w := range writers {
		must.Must(w.Close())
	}
}

// DoneCommand flushes and closes streams for the completed command result.
// Suitable for direct use as an AfterProcess hook.
func (c *Capture) DoneCommand(res *execpool.CommandResult) (bool, error) {
	if res != nil && res.Command != nil {
		c.Done(res.Command.ID)
	}
	return false, nil
}

// Close flushes all active writers, closes the underlying channel, and waits for all output to be written.
func (c *Capture) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true

	// Flush and close all active writers
	for id, writers := range c.writers {
		delete(c.writers, id)
		for _, w := range writers {
			must.Must(w.Close())
		}
	}
	c.mu.Unlock()

	if err := c.channel.Close(); err != nil {
		return fmt.Errorf("failed to close capture channel: %w", err)
	}
	c.drainWg.Wait()
	return nil
}
