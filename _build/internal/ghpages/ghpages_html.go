package ghpages

import (
	"fmt"
	"strings"
)

// FileItem represents a single downloadable release artifact.
type FileItem struct {
	Name string
	Size string
}

// FormatFileSize returns a human-readable file size string (B, K, M, G).
func FormatFileSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"K", "M", "G", "T"}
	return fmt.Sprintf("%.1f %s", float64(bytes)/float64(div), units[exp])
}

// GenerateChannelIndex generates the HTML directory listing for a channel.
func GenerateChannelIndex(channel, updated string, files []FileItem) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>execllel release - %s</title>
  <style>
    body { font-family: monospace; max-width: 900px; margin: 40px auto; padding: 0 20px; line-height: 1.6; }
    h1 { border-bottom: 2px solid #333; padding-bottom: 8px; }
    ul { list-style: none; padding: 0; }
    li { margin: 10px 0; padding: 8px 12px; background: #f4f4f4; border-radius: 4px; display: flex; justify-content: space-between; }
    a { color: #0366d6; text-decoration: none; font-weight: bold; }
    a:hover { text-decoration: underline; }
    .size { color: #666; font-size: 0.9em; }
  </style>
</head>
<body>
  <h1>execllel releases: %s</h1>
  <p>Channel: <strong>%s</strong> | Updated: %s</p>
  <ul>
`, channel, channel, channel, updated))

	for _, f := range files {
		sb.WriteString(fmt.Sprintf("    <li><a href=\"%s\">%s</a><span class=\"size\">%s</span></li>\n", f.Name, f.Name, f.Size))
	}

	sb.WriteString(`  </ul>
</body>
</html>
`)
	return sb.String()
}

// GenerateRootIndex generates the root index.html landing page.
func GenerateRootIndex() string {
	return `<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>execllel releases</title>
  <style>
    body { font-family: monospace; max-width: 800px; margin: 40px auto; padding: 0 20px; line-height: 1.6; }
    h1 { border-bottom: 2px solid #333; padding-bottom: 8px; }
    pre { background: #f4f4f4; padding: 12px; border-radius: 4px; overflow-x: auto; }
    ul { list-style: none; padding: 0; }
    li { margin: 10px 0; font-size: 1.1em; }
    a { color: #0366d6; text-decoration: none; font-weight: bold; }
  </style>
</head>
<body>
  <h1>execllel releases</h1>
  <p>Install via quick curl script:</p>
  <pre><code>curl -sSL https://infinity6-ai.github.io/execllel/install.sh | bash</code></pre>
  <h3>Release Channels</h3>
  <ul>
    <li><a href="release/latest/">latest</a> (stable release)</li>
    <li><a href="release/edge/">edge</a> (bleeding-edge build)</li>
  </ul>
</body>
</html>
`
}
