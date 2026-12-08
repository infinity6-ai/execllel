package shgit

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/procs"
)

// Proc represents a standard Git virtual program in shgit.
type Proc struct {
	*procs.Proc
	Name string
}

// Cmd submits this virtual program to the runner and returns the Job handle.
// If any argument starts with "id:", it is recognized as the command ID.
func (p Proc) Cmd(r *execllel.Runner, args ...string) *execpool.Job {
	var id string
	var cleanArgs []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "id:") {
			id = arg
		} else {
			cleanArgs = append(cleanArgs, arg)
		}
	}
	if id != "" {
		return r.Cmd(id, append([]string{p.Name}, cleanArgs...)...)
	}
	return r.Cmd(p.Name, args...)
}

// Command returns an unsubmitted execpool.Command configured for this virtual program.
// If any argument starts with "id:", it is recognized as the command ID.
func (p Proc) Command(args ...string) execpool.Command {
	var id string
	var cleanArgs []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "id:") {
			id = arg
		} else {
			cleanArgs = append(cleanArgs, arg)
		}
	}
	if id != "" {
		return execpool.Cmd(id, append([]string{p.Name}, cleanArgs...)...)
	}
	return execpool.Cmd(p.Name, args...)
}

var (
	// TagExists checks whether a Git release tag exists locally or on remote origin.
	// Supports --not to invert the check (succeeds if tag does NOT exist).
	TagExists Proc
)

func register(name string, main procs.MainFunc) Proc {
	p := procs.New(name, main)
	return Proc{
		Proc: p,
		Name: name,
	}
}

func init() {
	TagExists = register("shs/shgit/tag-exists.llel", runTagExists)
	procs.New("shgit/tag-exists.llel", runTagExists)
}

func runTagExists() error {
	args := os.Args[1:]
	notExists := false
	localOnly := false
	remoteOnly := false
	remote := "origin"
	var tag string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--not" || arg == "-n":
			notExists = true
		case arg == "--local-only":
			localOnly = true
		case arg == "--remote-only":
			remoteOnly = true
		case strings.HasPrefix(arg, "--remote="):
			remote = strings.TrimPrefix(arg, "--remote=")
		case arg == "-r" || arg == "--remote":
			if i+1 < len(args) {
				remote = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "-"):
			// ignore unknown flags
		default:
			if tag == "" {
				tag = arg
			}
		}
	}

	if tag == "" {
		return fmt.Errorf("shgit/tag-exists: tag argument is required")
	}

	found := false
	var locations []string

	// 1. Check local tag (instant: 1ms)
	if !remoteOnly {
		cmd := exec.Command("git", "rev-parse", "-q", "--verify", "refs/tags/"+tag)
		if err := cmd.Run(); err == nil {
			found = true
			locations = append(locations, "locally")
		}
	}

	// 2. Query remote origin live without downloading objects (~50ms)
	if !found && !localOnly {
		cmd := exec.Command("git", "ls-remote", "--tags", remote, "refs/tags/"+tag)
		if os.Getenv("GIT_SSH_COMMAND") == "" {
			cmd.Env = append(os.Environ(), "GIT_SSH_COMMAND=ssh")
		}
		out, err := cmd.Output()
		if err == nil && len(strings.TrimSpace(string(out))) > 0 {
			found = true
			locations = append(locations, "on "+remote)
		}
	}

	if notExists {
		if found {
			locStr := strings.Join(locations, ", ")
			fmt.Fprintf(os.Stderr, "error: tag %q already exists (%s)\n", tag, locStr)
			return fmt.Errorf("tag %q already exists (%s)", tag, locStr)
		}
		fmt.Printf("tag %q does not exist\n", tag)
		return nil
	}

	if !found {
		fmt.Fprintf(os.Stderr, "error: tag %q does not exist\n", tag)
		return fmt.Errorf("tag %q does not exist", tag)
	}

	locStr := strings.Join(locations, ", ")
	fmt.Printf("tag %q exists (%s)\n", tag, locStr)
	return nil
}
