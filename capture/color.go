package capture

import (
	"fmt"
	"io"
	"os"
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
