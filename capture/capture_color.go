package capture

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

// Palette contains distinct, high-contrast ANSI foreground colors for command IDs.
var Palette = []string{
	"\033[36m", // Cyan
	"\033[33m", // Yellow
	"\033[32m", // Green
	"\033[35m", // Magenta
	"\033[34m", // Blue
	"\033[96m", // Bright Cyan
	"\033[93m", // Bright Yellow
	"\033[92m", // Bright Green
	"\033[95m", // Bright Magenta
	"\033[94m", // Bright Blue
}

const (
	// ColorReset resets ANSI styling.
	ColorReset = "\033[0m"

	// TimestampFormat is the standard ISO 8601 UTC date-time format with millisecond precision.
	TimestampFormat = "2006-01-02T15:04:05.000Z"

	// ColorTimestamp is the ANSI color code for the timestamp (Dim Gray / Bright Black).
	ColorTimestamp = "\033[90m" // Dim Gray / Bright Black

	// ColorStar is the ANSI color code for the lifecycle marker "*".
	ColorStar = "\033[33m" // Yellow

	// ColorStdout is the ANSI color code for the stdout stream descriptor "1".
	ColorStdout = "\033[94m" // Bright Blue

	// ColorStderr is the ANSI color code for the stderr stream descriptor "2".
	ColorStderr = "\033[31m" // Red

	// ColorSepDash is the ANSI color code for the complete line separator "-".
	ColorSepDash = "\033[90m" // Gray / Bright Black

	// ColorSepPlus is the ANSI color code for the chunked/incomplete line separator "+".
	ColorSepPlus = "\033[33m" // Yellow
)

type unwrapper interface {
	Unwrap() io.Writer
}

func unwrapWriter(w io.Writer) io.Writer {
	for {
		if u, ok := w.(unwrapper); ok {
			w = u.Unwrap()
		} else {
			break
		}
	}
	return w
}

// DetectColor returns true if color output is supported and not disabled by environment variables.
//
// Precedence:
// 1. EXECLLEL_COLOR == "1" -> true (explicit force override)
// 2. EXECLLEL_COLOR == "0" -> false
// 3. EXECLLEL_NO_COLOR != "" -> false
// 4. NO_COLOR != "" -> false (https://no-color.org)
// 5. TERM == "dumb" -> false
// 6. w is a character device (terminal) -> true
func DetectColor(w io.Writer) bool {
	if os.Getenv("EXECLLEL_COLOR") == "1" {
		return true
	}
	if os.Getenv("EXECLLEL_COLOR") == "0" {
		return false
	}
	if os.Getenv("EXECLLEL_NO_COLOR") != "" {
		return false
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}

	w = unwrapWriter(w)
	if f, ok := w.(*os.File); ok {
		if fi, err := f.Stat(); err == nil && (fi.Mode()&os.ModeCharDevice) != 0 {
			return true
		}
	}
	return false
}

// ColorForID deterministically selects a color from Palette based on the ID's FNV-1a hash.
func ColorForID(id string) string {
	if len(Palette) == 0 {
		return ""
	}
	var h uint32 = 2166136261
	for i := 0; i < len(id); i++ {
		h ^= uint32(id[i])
		h *= 16777619
	}
	return Palette[h%uint32(len(Palette))]
}

// FormatID pads id to width and optionally wraps the padded result in ANSI color.
func FormatID(id string, width int, colorize bool) string {
	padded := fmt.Sprintf("%-*s", width, id)
	if !colorize {
		return padded
	}
	color := ColorForID(id)
	return fmt.Sprintf("%s%s%s", color, padded, ColorReset)
}

// FormatTimestamp returns t formatted in UTC with TimestampFormat, optionally wrapped in ColorTimestamp.
func FormatTimestamp(t time.Time, colorize bool) string {
	ts := t.UTC().Format(TimestampFormat)
	if !colorize {
		return ts
	}
	return fmt.Sprintf("%s%s%s", ColorTimestamp, ts, ColorReset)
}

// FormatStar returns "*" formatted with color if colorize is true.
func FormatStar(colorize bool) string {
	if !colorize {
		return "*"
	}
	return ColorStar + "*" + ColorReset
}

// FormatStars returns "* *" formatted with color if colorize is true.
func FormatStars(colorize bool) string {
	if !colorize {
		return "* *"
	}
	return ColorStar + "* *" + ColorReset
}

// FormatStreamTag returns "1" or "2" formatted with stream color if colorize is true.
func FormatStreamTag(stream int, colorize bool) string {
	if !colorize {
		return strconv.Itoa(stream)
	}
	if stream == 2 {
		return ColorStderr + "2" + ColorReset
	}
	return ColorStdout + "1" + ColorReset
}

// FormatSep returns "-" or "+" formatted with color if colorize is true.
func FormatSep(incomplete bool, colorize bool) string {
	if incomplete {
		if !colorize {
			return "+"
		}
		return ColorSepPlus + "+" + ColorReset
	}
	if !colorize {
		return "-"
	}
	return ColorSepDash + "-" + ColorReset
}
