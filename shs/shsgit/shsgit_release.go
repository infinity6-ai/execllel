package shsgit

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/infinity6-ai/execllel/execz"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/pflag"
)

var (
	// Release creates or updates a GitHub Release for a git tag and uploads asset files using `gh`.
	Release = procs.Register(&procs.Proc{
		Name: "shs/git/release.llel",
		Run: must.Catch(func() {
			fs := pflag.NewFlagSet("release", pflag.ContinueOnError)
			dir := fs.StringP("dir", "C", "", "Path to repository directory (defaults to current directory)")
			repo := fs.StringP("repo", "R", "", "Select another repository using the [HOST/]OWNER/REPO format")
			title := fs.StringP("title", "t", "", "Release title")
			notes := fs.StringP("notes", "n", "", "Release notes")
			notesFile := fs.StringP("notes-file", "F", "", "Read release notes from file")
			generateNotes := fs.Bool("generate-notes", false, "Automatically generate title and notes for the release")
			draft := fs.BoolP("draft", "d", false, "Save the release as a draft")
			prerelease := fs.BoolP("prerelease", "p", false, "Mark the release as a prerelease")
			clobber := fs.Bool("clobber", true, "Overwrite existing assets of the same name")
			targetBranch := fs.String("target", "", "Target branch or commit SHA (used if tag does not exist)")

			must.Must(fs.Parse(os.Args[1:]))

			if fs.NArg() == 0 {
				must.Must(fmt.Errorf("shs/git/release: tag argument is required"))
			}

			tag := fs.Arg(0)
			rawFiles := fs.Args()[1:]
			targetDir := *dir

			// Expand globs or keep existing file paths
			var files []string
			for _, rf := range rawFiles {
				checkPath := rf
				if targetDir != "" && !filepath.IsAbs(rf) {
					checkPath = filepath.Join(targetDir, rf)
				}
				matches, err := filepath.Glob(checkPath)
				if err == nil && len(matches) > 0 {
					for _, m := range matches {
						if targetDir != "" && !filepath.IsAbs(rf) {
							rel, _ := filepath.Rel(targetDir, m)
							files = append(files, rel)
						} else {
							files = append(files, m)
						}
					}
				} else if _, err := os.Stat(checkPath); err == nil {
					files = append(files, rf)
				}
			}

			// 1. Check if release already exists using `gh release view <tag>`
			viewArgs := []string{"release", "view", tag}
			if *repo != "" {
				viewArgs = append(viewArgs, "-R", *repo)
			}
			viewCmd := execz.Cmd("gh", viewArgs...).Capture()
			if targetDir != "" {
				viewCmd.Dir(targetDir)
			}
			viewRes := viewCmd.Run()
			releaseExists := viewRes.IsSuccess()

			if !releaseExists {
				// 2. Create release: gh release create <tag> [files...]
				createArgs := []string{"release", "create", tag}
				if *repo != "" {
					createArgs = append(createArgs, "-R", *repo)
				}
				if *title != "" {
					createArgs = append(createArgs, "--title", *title)
				}
				if *notes != "" {
					createArgs = append(createArgs, "--notes", *notes)
				}
				if *notesFile != "" {
					createArgs = append(createArgs, "--notes-file", *notesFile)
				}
				if *generateNotes {
					createArgs = append(createArgs, "--generate-notes")
				}
				if *draft {
					createArgs = append(createArgs, "--draft")
				}
				if *prerelease {
					createArgs = append(createArgs, "--prerelease")
				}
				if *targetBranch != "" {
					createArgs = append(createArgs, "--target", *targetBranch)
				}
				createArgs = append(createArgs, files...)

				createCmd := execz.Cmd("gh", createArgs...).Capture()
				if targetDir != "" {
					createCmd.Dir(targetDir)
				}
				createRes := createCmd.Run()
				if !createRes.IsSuccess() {
					must.Must(fmt.Errorf("failed to create release %s: %s %s", tag, createRes.StdoutString(), createRes.StderrString()))
				}
				fmt.Printf("created release %s\n", tag)
				return
			}

			// 3. Release already exists: update metadata if specified
			if *title != "" || *notes != "" || *notesFile != "" {
				editArgs := []string{"release", "edit", tag}
				if *repo != "" {
					editArgs = append(editArgs, "-R", *repo)
				}
				if *title != "" {
					editArgs = append(editArgs, "--title", *title)
				}
				if *notes != "" {
					editArgs = append(editArgs, "--notes", *notes)
				}
				if *notesFile != "" {
					editArgs = append(editArgs, "--notes-file", *notesFile)
				}
				if *prerelease {
					editArgs = append(editArgs, "--prerelease")
				}
				editCmd := execz.Cmd("gh", editArgs...).Capture()
				if targetDir != "" {
					editCmd.Dir(targetDir)
				}
				_ = editCmd.Run()
			}

			// 4. Upload files if any
			if len(files) > 0 {
				uploadArgs := []string{"release", "upload", tag}
				if *repo != "" {
					uploadArgs = append(uploadArgs, "-R", *repo)
				}
				if *clobber {
					uploadArgs = append(uploadArgs, "--clobber")
				}
				uploadArgs = append(uploadArgs, files...)

				uploadCmd := execz.Cmd("gh", uploadArgs...).Capture()
				if targetDir != "" {
					uploadCmd.Dir(targetDir)
				}
				uploadRes := uploadCmd.Run()
				if !uploadRes.IsSuccess() {
					must.Must(fmt.Errorf("failed to upload release assets for %s: %s %s", tag, uploadRes.StdoutString(), uploadRes.StderrString()))
				}
				fmt.Printf("uploaded %d asset(s) to release %s\n", len(files), tag)
			} else {
				fmt.Printf("release %s already exists\n", tag)
			}
		}),
	})
)
