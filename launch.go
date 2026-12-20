package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// agyPath finds the native agy on PATH without touching the environment.
func agyPath() (string, error) {
	bin, err := exec.LookPath("agy")
	if err != nil {
		return "", err
	}
	bin, err = filepath.Abs(bin)
	if err != nil {
		return "", err
	}
	if st, e := os.Stat(bin); e == nil {
		if self, e := os.Executable(); e == nil {
			if me, e := os.Stat(self); e == nil && os.SameFile(st, me) {
				return "", fmt.Errorf("agy resolves to agys itself")
			}
		}
	}
	return bin, nil
}

func client() (string, string, error) {
	bin, err := agyPath()
	if err != nil {
		return "", "", err
	}
	if val := os.Getenv("AGY_ADC_AUTH"); val != "" && val != "false" && val != "0" {
		return "", "", fmt.Errorf("unset AGY_ADC_AUTH to use OAuth profiles")
	}
	for _, key := range []string{"AGY_CLI_DISABLE_AUTO_UPDATE", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE"} {
		if err := os.Setenv(key, "true"); err != nil {
			return "", "", err
		}
	}
	os.Unsetenv("GEMINI_HOME")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", "", fmt.Errorf("agy --version: %w", err)
	}
	v := strings.TrimSpace(string(raw))
	return bin, v, nil
}

// --no-server was introduced in 1.6.0. Keep older clients working when
// selecting flags, without blocking newer or unrecognised versions.
func flags(version, dir string) []string {
	a := []string{"--gemini_dir=" + dir}
	var major, minor int
	n, err := fmt.Sscanf(strings.TrimPrefix(version, "v"), "%d.%d", &major, &minor)
	// An unfamiliar version string may be a newer client: prefer the embedded
	// server instead of silently attaching to a shared one.
	if err != nil || n != 2 || major > 1 || major == 1 && minor >= 6 {
		a = append(a, "--no-server")
	}
	return a
}

func launch(root, name string, args []string, create bool) error {
	return launchProfile(root, name, args, create, false)
}

func launchProfile(root, name string, args []string, create, orcaMode bool) error {
	if !validName(name) {
		return fmt.Errorf("invalid profile name: use 1–64 lowercase letters, digits, _ or -, starting with a letter or digit")
	}
	resume, args, err := parseLaunch(args)
	if err != nil {
		return err
	}
	bin, v, err := client()
	if err != nil {
		return err
	}
	base, err := privateDir(root, create)
	if err != nil {
		return err
	}
	defer base.Close()
	path := filepath.Join(root, name)
	if create {
		if err := os.Mkdir(path, 0700); err != nil {
			return err
		}
		if err := maybeAutoSyncNewProfile(root, name); err != nil {
			return err
		}
	}
	profile, err := lockProfile(path, false)
	if err != nil {
		return err
	}
	defer profile.Close()
	data, err := privateDir(filepath.Join(path, dataDir), true)
	if err != nil {
		return err
	}
	defer data.Close()
	if err := secureCredentials(data.Name()); err != nil {
		return err
	}
	// The profile and optional ID lock survive exec without a supervisor.
	if _, err := unix.FcntlInt(profile.Fd(), unix.F_SETFD, 0); err != nil {
		return err
	}
	if resume.id != "" {
		session, err := resume.prepare(base, name)
		if err != nil {
			return err
		}
		defer session.Close()
	}
	if !create {
		args, err = buildLaunchSettings(root, name, args, orcaMode)
		if err != nil {
			return err
		}
	}
	argv := append([]string{bin}, flags(v, path)...)
	return syscall.Exec(bin, append(argv, args...), os.Environ())
}

type resumeRequest struct {
	id    string
	force bool
}

// Parse only top-level options. Values can themselves look like flags or
// commands. Keep checking isolation flags even inside values and after --.
func parseLaunch(args []string) (resumeRequest, []string, error) {
	var req resumeRequest
	var value, positional, local, latest, end, unknown bool
	force := -1
	for i, arg := range args {
		key, val, inline := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		key = strings.ReplaceAll(key, "_", "-")
		option := strings.HasPrefix(arg, "-")
		if option {
			switch key {
			case "gemini-dir", "app-data-dir", "cli-dir-name", "server", "no-server", "hub", "hub-port", "remote-control", "worker", "login":
				return req, nil, fmt.Errorf("option %q conflicts with profile isolation", key)
			}
		}
		if value {
			value = false
			continue
		}
		if !option {
			if !positional {
				switch arg {
				case "server", "remote-control", "acp", "install", "update":
					return req, nil, fmt.Errorf("%q is not supported in a profile", arg)
				}
				positional = true
			}
			continue
		}
		switch key {
		case "p", "print", "prompt", "i", "prompt-interactive", "model", "agent", "project", "mode", "add-dir", "settings", "effort", "input-format", "json-schema", "output-format", "print-timeout", "log-file":
			value = !inline
		case "r", "resume", "conversation":
			value = !inline
			if local || positional || end {
				continue
			}
			if !inline && i+1 < len(args) {
				val = args[i+1]
			}
			flag, _, _ := strings.Cut(arg, "=")
			if flag != "-r" && flag != "--resume" && flag != "--conversation" {
				return req, nil, fmt.Errorf("use -r, --resume or --conversation")
			}
			if req.id != "" || !validID(val) {
				return req, nil, fmt.Errorf("specify one complete conversation UUID")
			}
			req.id = val
		case "force":
			if arg != "--force" {
				unknown = true
			}
			if arg == "--force" && !positional && !local && !end {
				if force >= 0 {
					return req, nil, fmt.Errorf("repeated --force")
				}
				force = i
			}
		case "c", "continue":
			latest = true
		case "h", "help", "version", "remote-agent":
			local = true
		case "":
			end = true
		case "dangerously-skip-permissions", "disable-slash-commands", "new-project", "sandbox":
		default:
			unknown = true
		}
	}
	if local || positional {
		return resumeRequest{}, args, nil
	}
	if req.id != "" && (value || unknown) {
		return req, nil, fmt.Errorf("unknown or incomplete option with conversation ID")
	}
	if latest && req.id != "" {
		return req, nil, fmt.Errorf("cannot combine --continue and a conversation ID")
	}
	if force >= 0 {
		if req.id == "" {
			return req, nil, fmt.Errorf("--force requires a conversation ID")
		}
		req.force = true
		args = append(args[:force:force], args[force+1:]...)
	}
	return req, args, nil
}
