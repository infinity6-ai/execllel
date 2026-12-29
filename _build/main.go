package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/infinity6-ai/execllel/_build/internal/dist"
	"github.com/infinity6-ai/execllel/_build/internal/ghrelease"
	"github.com/infinity6-ai/execllel/_build/internal/versioninc"
	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execz"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/pipellel"
	"github.com/infinity6-ai/execllel/pipellel/pipellelcmd"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/infinity6-ai/execllel/shs"
	"github.com/infinity6-ai/execllel/shs/shsgit"
	"github.com/infinity6-ai/execllel/shs/shsos"
	"github.com/infinity6-ai/execllel/version"
	"github.com/spf13/pflag"
)

// Virtual procs for Go-native tasks
var (
	versionIncProc = procs.New("version-inc.llel", must.Catch(func() {
		nextVer := must.Must1(versioninc.IncrementFile("version/version.go"))
		fmt.Println(nextVer)
	}))

	distProc = procs.New("dist.llel", func() error {
		binaries, err := dist.Build("target/bin", "target/dist")
		if err != nil {
			return err
		}
		for _, b := range binaries {
			fmt.Printf("packaged %s.tar.gz (+ base64, sha256)\n", b)
		}
		return nil
	})
)

func compileLdflags(ver string) string {
	flags := "-s -w"
	if ver != "" {
		flags += fmt.Sprintf(" -X github.com/infinity6-ai/execllel/version.customVersion=%s", ver)
	}
	return "-ldflags=" + flags
}

func main() {
	if shs.Init() {
		return
	}
	defer execllel.CatchAndExit()

	hub := pipellel.NewHub()

	// 1. Clean build artifacts and temporary files
	clean := hub.PipeV("clean", func(ctx context.Context, r *execllel.Runner) {
		shsos.Rm.Cmd(r, "id:clean", "-rf", "bin", "target").MustWait()
	}).WithDesc("Remove build artifacts and temporary files")

	// 2. Format Go source files
	fmtPipe := hub.PipeV("fmt", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:fmt", "gofmt", "-s", "-w", ".").MustWait()
	}).WithDesc("Format all Go source files with gofmt -s -w .")

	// 3. Tidy dependencies (runs after clean)
	tidy := hub.PipeV("tidy", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:tidy", "go", "mod", "tidy").MustWait()
	}).DependsOn(clean).WithDesc("Run go mod tidy to clean module dependencies")

	// Update runs tidy and fmt together
	hub.Pipes("update", tidy, fmtPipe).WithDesc("Update dependencies and format source files (tidy + fmt)")

	// 4. Print project version (Go native function!)
	hub.PipeV("version", func(ctx context.Context, r *execllel.Runner) {
		fmt.Println(version.Version())
	}).WithDesc("Print current project version")

	// Increment version in version/version.go
	hub.PipeV("version-inc", func(ctx context.Context, r *execllel.Runner) {
		versionIncProc.Cmd(r, "id:version-inc").MustWait()
	}).WithDesc("Increment the patch number in version/version.go")

	// Groups for organizing CLI subcommands
	compileGroup := pipellel.NewGroup("compile", "Cross-compilation pipelines")

	// 5. Test suite (runs go vet and unit tests in parallel, runs after tidy)
	test := hub.PipeV("test", func(ctx context.Context, r *execllel.Runner) {
		vetJob := r.Cmd("id:vet", "go", "vet", "./...", "./_build", "./_build/internal/...")
		testJob := r.Cmd("id:test", "go", "test", "-timeout=30s", "-race", "-run", "^TestUnit.*$", "./...", "./_build/internal/...")
		vetJob.MustWait()
		testJob.MustWait()
	}).DependsOn(tidy).WithDesc("Run go vet and unit test suite in parallel")

	// Alias test-unit to test
	hub.Pipes("test-unit", test).WithDesc("Run unit test suite (alias for test)")

	// 6. Run linter standalone (go vet, runs after tidy)
	hub.PipeV("lint", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:lint", "go", "vet", "./...", "./_build", "./_build/internal/...").MustWait()
	}).DependsOn(tidy).WithDesc("Run go vet static analysis")

	// 7. Verify: runs test (which checks both vet and unit tests)
	verify := hub.Pipes("verify", test).WithDesc("Run verification suite (go vet and unit tests in parallel)")

	// Helper to resolve ldflags, checking EXECLLEL_BUILD_VERSION first
	getBuildLdflags := func() string {
		return compileLdflags(os.Getenv("EXECLLEL_BUILD_VERSION"))
	}

	// 7. Build local binary (depends on verify)
	build := hub.PipeV("build", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:build", "CGO_ENABLED=0", "go", "build", getBuildLdflags(), "-o", "target/bin/execllel", ".").MustWait()
	}).DependsOn(verify).WithDesc("Compile local execllel binary into target/bin/")

	// 8. Compile subgroup: cross-compilation targets
	linuxGroup := compileGroup.SubGroup("linux", "Linux cross-compilation targets")
	darwinGroup := compileGroup.SubGroup("darwin", "macOS cross-compilation targets")
	windowsGroup := compileGroup.SubGroup("windows", "Windows cross-compilation targets")

	compileLinuxAmd64 := hub.PipeV("compile-linux-amd64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-linux-amd64", "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64", "go", "build", getBuildLdflags(), "-o", "target/bin/execllel-linux-amd64", ".").MustWait()
	}).DependsOn(verify).WithGroup(linuxGroup).WithCmd("amd64").WithDesc("Compile Linux amd64 binary")

	compileLinuxArm64 := hub.PipeV("compile-linux-arm64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-linux-arm64", "CGO_ENABLED=0", "GOOS=linux", "GOARCH=arm64", "go", "build", getBuildLdflags(), "-o", "target/bin/execllel-linux-arm64", ".").MustWait()
	}).DependsOn(verify).WithGroup(linuxGroup).WithCmd("arm64").WithDesc("Compile Linux arm64 binary")

	hub.Pipes("compile-linux", compileLinuxAmd64, compileLinuxArm64).
		WithGroup(linuxGroup).WithCmd("all").WithDesc("Compile all Linux binaries in parallel")

	compileDarwinAmd64 := hub.PipeV("compile-darwin-amd64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-darwin-amd64", "CGO_ENABLED=0", "GOOS=darwin", "GOARCH=amd64", "go", "build", getBuildLdflags(), "-o", "target/bin/execllel-darwin-amd64", ".").MustWait()
	}).DependsOn(verify).WithGroup(darwinGroup).WithCmd("amd64").WithDesc("Compile macOS amd64 binary")

	compileDarwinArm64 := hub.PipeV("compile-darwin-arm64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-darwin-arm64", "CGO_ENABLED=0", "GOOS=darwin", "GOARCH=arm64", "go", "build", getBuildLdflags(), "-o", "target/bin/execllel-darwin-arm64", ".").MustWait()
	}).DependsOn(verify).WithGroup(darwinGroup).WithCmd("arm64").WithDesc("Compile macOS arm64 binary")

	hub.Pipes("compile-darwin", compileDarwinAmd64, compileDarwinArm64).
		WithGroup(darwinGroup).WithCmd("all").WithDesc("Compile all macOS binaries in parallel")

	compileWindowsAmd64 := hub.PipeV("compile-windows-amd64", func(ctx context.Context, r *execllel.Runner) {
		r.Cmd("id:compile-windows-amd64", "CGO_ENABLED=0", "GOOS=windows", "GOARCH=amd64", "go", "build", getBuildLdflags(), "-o", "target/bin/execllel-windows-amd64.exe", ".").MustWait()
	}).DependsOn(verify).WithGroup(windowsGroup).WithCmd("amd64").WithDesc("Compile Windows amd64 binary")

	hub.Pipes("compile-windows", compileWindowsAmd64).
		WithGroup(windowsGroup).WithCmd("all").WithDesc("Compile all Windows binaries")

	// Parent compile command: runs all cross-compilation targets in parallel
	compile := hub.Pipes("compile", compileLinuxAmd64, compileLinuxArm64, compileDarwinAmd64, compileDarwinArm64, compileWindowsAmd64).
		WithDesc("Cross-compile binaries for all platforms in parallel")

	// 9. Dist: package compiled binaries into target/dist/
	distPipe := hub.PipeV("dist", func(ctx context.Context, r *execllel.Runner) {
		distProc.Cmd(r, "id:dist").MustWait()
	}).DependsOn(compile).
		WithDesc("Package all cross-compiled binaries into target/dist/ (.tar.gz, .base64.txt, .sha256.txt)")

	// 10. Release operations
	releaseGroup := pipellel.NewGroup("release", "Release management operations")

	compileAndDist := func(ctx context.Context, ver string) error {
		_ = os.Setenv("EXECLLEL_BUILD_VERSION", ver)
		defer func() { _ = os.Unsetenv("EXECLLEL_BUILD_VERSION") }()

		if err := hub.Run(ctx, pipellel.Options{
			Target: "dist",
			Options: execllel.Options{
				PrefixedOutput: true,
			},
		}); err != nil {
			return err
		}

		if err := os.WriteFile("target/dist/version.txt", []byte(ver+"\n"), 0644); err != nil {
			return fmt.Errorf("failed to write target/dist/version.txt: %w", err)
		}
		return nil
	}

	var notExists bool
	var releaseExistsArgs []string

	hub.PipeV("release-exists", func(ctx context.Context, r *execllel.Runner) {
		ver := version.Version()
		if len(releaseExistsArgs) > 0 && releaseExistsArgs[0] != "" {
			ver = releaseExistsArgs[0]
		}
		args := []string{"id:release-exists"}
		if notExists {
			args = append(args, "--not")
		}
		args = append(args, ver)
		shsgit.TagExists.Cmd(r, args...).MustWait()
	}).WithArgs(&releaseExistsArgs).WithGroup(releaseGroup).WithCmd("exists").
		WithDesc("Check if Git release tag exists locally or on remote origin").
		WithFlags(func(flags *pflag.FlagSet) {
			flags.BoolVarP(&notExists, "not", "n", false, "Fail if the release tag already exists (succeed if it does not)")
		})

	var releaseNotExistsArgs []string
	hub.PipeV("release-not-exists", func(ctx context.Context, r *execllel.Runner) {
		ver := version.Version()
		if len(releaseNotExistsArgs) > 0 && releaseNotExistsArgs[0] != "" {
			ver = releaseNotExistsArgs[0]
		}
		shsgit.TagExists.Cmd(r, "id:release-not-exists", "--not", ver).MustWait()
	}).WithArgs(&releaseNotExistsArgs).WithGroup(releaseGroup).WithCmd("not-exists").
		WithDesc("Check if Git release tag does NOT exist locally or on remote origin")

	var releaseDropArgs []string
	hub.PipeV("release-drop", func(ctx context.Context, r *execllel.Runner) {
		var allTargetTags []string
		seen := make(map[string]bool)
		for _, ver := range releaseDropArgs {
			if ver == "" {
				continue
			}
			if !seen[ver] {
				seen[ver] = true
				allTargetTags = append(allTargetTags, ver)
			}
		}

		if len(allTargetTags) == 0 {
			return
		}

		// 1. Delete all matching tags locally in ONE command (ignoring errors if not found)
		localArgs := append([]string{"tag", "-d"}, allTargetTags...)
		r.Cmd("id:drop-local", append([]string{"git"}, localArgs...)...).WithIgnoreError().MustWait()

		// 2. Delete all matching tags on remote origin in ONE command (ignoring errors if not found)
		remoteArgs := append([]string{"push", "origin", "--delete"}, allTargetTags...)
		r.Cmd("id:drop-remote", append([]string{"git"}, remoteArgs...)...).WithIgnoreError().MustWait()

		// 3. Delete GitHub Releases for all matching tags
		for _, ver := range allTargetTags {
			_ = ghrelease.Drop(".", ver)
		}
	}).WithArgs(&releaseDropArgs, pipellelcmd.MinimumNArgs(1)).
		WithGroup(releaseGroup).
		WithCmd("drop").
		WithDesc("Delete release tags locally, on remote origin, and on GitHub Releases (requires <version>...)")

	// Pre-flight check: validates clean git status, upstream tracking, and tag absence (unless already pointing to current HEAD)
	releaseCheck := hub.PipeV("release-check", func(ctx context.Context, r *execllel.Runner) {
		shsgit.PorcelainCheck.Cmd(r, "id:check-clean").MustWait()
		r.Push(shsgit.UpstreamCheck.Command("id:check-upstream").WithEnv("GIT_SSH_COMMAND=ssh")).MustWait()

		ver := version.Version()
		headSHA := strings.TrimSpace(execz.Cmd("git", "rev-parse", "HEAD").CaptureStdoutOnly().Run().StdoutString())
		tagSHA := strings.TrimSpace(execz.Cmd("git", "rev-parse", "-q", "--verify", "refs/tags/"+ver+"^{commit}").CaptureStdoutOnly().Run().StdoutString())

		if tagSHA != "" {
			if headSHA != tagSHA {
				must.Must(fmt.Errorf("tag %q already exists on a different commit (%s vs HEAD %s)", ver, tagSHA, headSHA))
			}
			fmt.Printf("==> Tag %q already points to current HEAD (%s)\n", ver, headSHA)
			return
		}

		r.Push(shsgit.TagExists.Command("id:check-tag", "--not", ver).WithEnv("GIT_SSH_COMMAND=ssh")).MustWait()
	}).WithGroup(releaseGroup).WithCmd("check").WithDesc("Pre-flight check: verify clean status, synced upstream, tag does not exist on another commit")

	// Create and push Git release tag
	releaseTag := hub.PipeV("release-tag", func(ctx context.Context, r *execllel.Runner) {
		ver := version.Version()
		headSHA := strings.TrimSpace(execz.Cmd("git", "rev-parse", "HEAD").CaptureStdoutOnly().Run().StdoutString())
		tagSHA := strings.TrimSpace(execz.Cmd("git", "rev-parse", "-q", "--verify", "refs/tags/"+ver+"^{commit}").CaptureStdoutOnly().Run().StdoutString())

		if tagSHA != headSHA {
			r.Cmd("id:tag-create", "git", "tag", ver).MustWait()
		} else {
			fmt.Printf("==> Tag %s already exists on current HEAD\n", ver)
		}

		if os.Getenv("EXECLLEL_PUSH_DRY_RUN") == "1" {
			fmt.Printf("==> Dry run: skipping git push origin %s\n", ver)
			return
		}
		r.Push(r.Command("id:tag-push", "git", "push", "origin", ver).WithEnv("GIT_SSH_COMMAND=ssh")).MustWait()
	}).DependsOn(releaseCheck).WithGroup(releaseGroup).WithCmd("tag").
		WithDesc("Create and push Git release tag after pre-flight check")

	var releaseGithubArgs []string
	releaseGithub := hub.Pipe("release-github", func(ctx context.Context, r *execllel.Runner) error {
		ver := version.Version()
		if len(releaseGithubArgs) > 0 && releaseGithubArgs[0] != "" {
			ver = releaseGithubArgs[0]
		}
		if err := compileAndDist(ctx, ver); err != nil {
			return err
		}
		return ghrelease.Publish(ghrelease.Options{
			RepoDir: ".",
			DistDir: "target/dist",
			Version: ver,
			DryRun:  os.Getenv("EXECLLEL_PUSH_DRY_RUN") == "1",
		})
	}).WithArgs(&releaseGithubArgs).WithGroup(releaseGroup).WithCmd("github").
		WithDesc("Compile versioned binaries, package dist, and publish to GitHub Release for current version")

	releaseEdge := hub.Pipe("release-edge", func(ctx context.Context, r *execllel.Runner) error {
		commit := ghrelease.GetGitCommit(".")
		edgeVer := ghrelease.EdgeVersion(version.Version(), commit)

		if err := compileAndDist(ctx, edgeVer); err != nil {
			return err
		}
		return ghrelease.PublishEdge(ghrelease.Options{
			RepoDir: ".",
			DistDir: "target/dist",
			Version: edgeVer,
			DryRun:  os.Getenv("EXECLLEL_PUSH_DRY_RUN") == "1",
		})
	}).WithGroup(releaseGroup).WithCmd("edge").
		WithDesc("Compile edge binaries with git commit, package dist, and publish to GitHub Pre-release edge")

	hub.Pipes("release-github-edge", releaseEdge).
		WithGroup(releaseGroup).WithCmd("github-edge").
		WithDesc("Alias for 'release edge'")

	var pushLatest bool
	hub.Pipe("release-push", func(ctx context.Context, r *execllel.Runner) error {
		if pushLatest {
			ver := version.Version()
			if err := compileAndDist(ctx, ver); err != nil {
				return err
			}
			if err := ghrelease.Publish(ghrelease.Options{
				RepoDir: ".",
				DistDir: "target/dist",
				Version: ver,
				DryRun:  os.Getenv("EXECLLEL_PUSH_DRY_RUN") == "1",
			}); err != nil {
				return err
			}
		}
		commit := ghrelease.GetGitCommit(".")
		edgeVer := ghrelease.EdgeVersion(version.Version(), commit)
		if err := compileAndDist(ctx, edgeVer); err != nil {
			return err
		}
		return ghrelease.PublishEdge(ghrelease.Options{
			RepoDir: ".",
			DistDir: "target/dist",
			Version: edgeVer,
			DryRun:  os.Getenv("EXECLLEL_PUSH_DRY_RUN") == "1",
		})
	}).WithGroup(releaseGroup).WithCmd("push").
		WithDesc("Publish distribution artifacts to GitHub Releases (edge by default, or --push-latest)").
		WithFlags(func(flags *pflag.FlagSet) {
			flags.BoolVarP(&pushLatest, "push-latest", "l", false, "Also compile and publish artifacts to the versioned release channel")
		})

	// Full release lifecycle: check -> tag & push -> publish versioned release -> publish edge pre-release
	hub.Pipe("release-do", func(ctx context.Context, r *execllel.Runner) error {
		// 1. Versioned release
		ver := version.Version()
		if err := compileAndDist(ctx, ver); err != nil {
			return err
		}
		if err := ghrelease.Publish(ghrelease.Options{
			RepoDir: ".",
			DistDir: "target/dist",
			Version: ver,
			DryRun:  os.Getenv("EXECLLEL_PUSH_DRY_RUN") == "1",
		}); err != nil {
			return err
		}

		// 2. Edge release
		commit := ghrelease.GetGitCommit(".")
		edgeVer := ghrelease.EdgeVersion(ver, commit)
		if err := compileAndDist(ctx, edgeVer); err != nil {
			return err
		}
		return ghrelease.PublishEdge(ghrelease.Options{
			RepoDir: ".",
			DistDir: "target/dist",
			Version: edgeVer,
			DryRun:  os.Getenv("EXECLLEL_PUSH_DRY_RUN") == "1",
		})
	}).DependsOn(releaseTag).WithGroup(releaseGroup).WithCmd("do").
		WithDesc("Full release lifecycle (check -> tag & push -> publish versioned release -> publish edge pre-release)")

	// 11. All: complete build lifecycle (clean -> tidy -> verify -> build -> compile -> dist)
	hub.Pipes("all", build, distPipe, releaseGithub).WithDesc("Execute full build lifecycle (clean, tidy, verify, build, dist)")

	cmd := pipellelcmd.New(hub, pipellelcmd.Options{
		Use:   "build",
		Short: "Execllel project build tool and task runner",
	})
	must.Must(cmd.Execute())
}
