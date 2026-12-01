package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Airsaid/PocketWire/skill"
)

// passthrough runs a command attached to this terminal and reports its exit status.
func passthrough(cmd *exec.Cmd, a *App) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, a.stdout, a.stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitStatus(exitErr.ExitCode())
	}
	return err
}

func cmdShell(ctx context.Context, a *App, args []string) (any, error) {
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	return nil, passthrough(a.adb.Command(ctx, append([]string{"-s", t.Serial, "shell"}, args...)...), a)
}

func cmdADB(ctx context.Context, a *App, args []string) (any, error) {
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	return nil, passthrough(a.adb.Command(ctx, append([]string{"-s", t.Serial}, args...)...), a)
}

func cmdMirror(ctx context.Context, a *App, args []string) (any, error) {
	scrcpy, err := exec.LookPath("scrcpy")
	if err != nil {
		return nil, errorf(exitError, installHint(toolScrcpy), "scrcpy is not installed")
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	scArgs := []string{"-s", t.Serial}
	if t.Transport == "tcp" && len(args) == 0 {
		scArgs = append(scArgs, "--video-bit-rate=4M", "--max-size=1280")
	}
	cmd := exec.CommandContext(ctx, scrcpy, append(scArgs, args...)...)
	cmd.Env = append(os.Environ(), "ADB="+a.adb.Path)
	return nil, passthrough(cmd, a)
}

func cmdGuide(_ context.Context, a *App, args []string) (any, error) {
	if _, err := a.parse(newFlags("guide"), "pocketwire guide", args); err != nil {
		return nil, err
	}
	_, body, ok := strings.Cut(strings.TrimPrefix(skill.Markdown, "---\n"), "\n---\n")
	if !ok {
		body = skill.Markdown
	}
	fmt.Fprint(a.stdout, strings.TrimLeft(body, "\n"))
	return nil, nil
}

// skillDirs are the skill folders of the agents found in the home directory.
func skillDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var dirs []string
	for _, agent := range []string{".agents", ".codex", ".claude"} {
		if st, err := os.Stat(filepath.Join(home, agent)); err == nil && st.IsDir() {
			dirs = append(dirs, filepath.Join(home, agent, "skills"))
		}
	}
	return dirs
}

type initResult struct {
	Installed []string `json:"installed"`
}

func (r initResult) Text() string {
	return "Installed the pocketwire skill:\n  " + strings.Join(r.Installed, "\n  ") +
		"\nAgents that read these folders now know how to use pocketwire. Run `pocketwire init` again after updating pocketwire."
}

func cmdInit(_ context.Context, a *App, args []string) (any, error) {
	fs := newFlags("init")
	var dirs stringList
	fs.Var(&dirs, "dir", "skills `folder` to install into (repeatable; default: ~/.agents/skills, ~/.codex/skills, ~/.claude/skills when present)")
	if _, err := a.parse(fs, "pocketwire init [--dir <skills folder>]", args); err != nil {
		return nil, err
	}
	targets := []string(dirs)
	if len(targets) == 0 {
		targets = skillDirs()
	}
	if len(targets) == 0 {
		return nil, errorf(exitUsage, "pass --dir <your agent's skills folder>", "no agent folder (~/.agents, ~/.codex, ~/.claude) found")
	}
	res := initResult{}
	for _, dir := range targets {
		path := filepath.Join(dir, "pocketwire", "SKILL.md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(skill.Markdown), 0o644); err != nil {
			return nil, err
		}
		res.Installed = append(res.Installed, path)
	}
	return res, nil
}
