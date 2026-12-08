package ghpages

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/infinity6-ai/execllel/must"
)

// PrepareChannel updates release/<channel>/ with artifacts, version.txt, and index.html.
func PrepareChannel(workDir, distDir, channel, ver string) {
	channelDir := filepath.Join(workDir, "release", channel)
	must.Must(os.MkdirAll(channelDir, 0o755))

	// Clean out existing files in channel
	entries := must.Must1(os.ReadDir(channelDir))
	for _, e := range entries {
		must.Must(os.RemoveAll(filepath.Join(channelDir, e.Name())))
	}

	// Copy all dist artifacts into channel directory
	distEntries := must.Must1(os.ReadDir(distDir))
	var files []FileItem
	for _, de := range distEntries {
		if de.IsDir() {
			continue
		}
		src := filepath.Join(distDir, de.Name())
		dst := filepath.Join(channelDir, de.Name())
		copyFile(src, dst)

		fi := must.Must1(de.Info())
		files = append(files, FileItem{
			Name: de.Name(),
			Size: FormatFileSize(fi.Size()),
		})
	}

	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })

	// Write version.txt
	must.Must(os.WriteFile(filepath.Join(channelDir, "version.txt"), []byte(ver+"\n"), 0o644))

	// Write channel index.html
	indexHTML := GenerateChannelIndex(channel, time.Now().UTC().Format(time.RFC3339), files)
	must.Must(os.WriteFile(filepath.Join(channelDir, "index.html"), []byte(indexHTML), 0o644))
}

func copyFile(src, dst string) {
	in := must.Must1(os.Open(src))
	defer func() { _ = in.Close() }()
	out := must.Must1(os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644))
	defer func() { _ = out.Close() }()
	must.Must1(io.Copy(out, in))
}
