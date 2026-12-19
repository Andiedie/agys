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

func client() (string, string, error) {
	bin, err := exec.LookPath("agy")
	if err != nil {
		return "", "", err
	}
	bin, err = filepath.Abs(bin)
	if err != nil {
		return "", "", err
	}
	if val := os.Getenv("AGY_ADC_AUTH"); val != "" && val != "false" && val != "0" {
		return "", "", fmt.Errorf("unset AGY_ADC_AUTH to use OAuth profiles")
	}
	if st, e := os.Stat(bin); e == nil {
		if self, e := os.Executable(); e == nil {
			if me, e := os.Stat(self); e == nil && os.SameFile(st, me) {
				return "", "", fmt.Errorf("agy resolves to agys itself")
			}
		}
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
	// These internal switches are not a public API. Never try an unknown build
	// against real profile data simply because it accepts the same flags.
	if v != "1.5.32" && v != "1.6.0" {
		return "", "", fmt.Errorf("unsupported agy version %q; check agys compatibility before signing in", v)
	}
	return bin, v, nil
}

func flags(version, dir string) []string {
	a := []string{"--gemini_dir=" + dir}
	if version == "1.6.0" {
		a = append(a, "--no-server")
	}
	return a
}

func launch(root, name string, args []string, create bool) error {
	if !validName(name) {
		return fmt.Errorf("invalid profile name: use 1–64 lowercase letters, digits, _ or -, starting with a letter or digit")
	}
	if err := guard(args); err != nil {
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
	// Inherit just the shared lock across exec, without a supervisor process.
	if _, err := unix.FcntlInt(profile.Fd(), unix.F_SETFD, 0); err != nil {
		return err
	}
	argv := append([]string{bin}, flags(v, path)...)
	return syscall.Exec(bin, append(argv, args...), os.Environ())
}

// Reject alternative data roots and modes whose lifecycle is not tied to
// this process. A prompt or model name can itself be a command like "update".
func guard(args []string) error {
	value, subcommand := false, false
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			flag, _, inline := strings.Cut(strings.TrimLeft(arg, "-"), "=")
			flag = strings.ReplaceAll(flag, "_", "-")
			switch flag {
			case "gemini-dir", "app-data-dir", "cli-dir-name", "server", "no-server", "hub", "hub-port", "remote-control", "worker", "login":
				return fmt.Errorf("option %q conflicts with profile isolation", flag)
			}
			if value {
				value = false
				continue
			}
			switch flag {
			case "p", "print", "prompt", "i", "prompt-interactive", "model", "agent", "project", "mode", "add-dir", "settings", "effort", "input-format", "json-schema", "output-format", "print-timeout", "log-file", "r", "resume", "conversation":
				value = !inline
			}
			continue
		}
		if value {
			value = false
			continue
		}
		if !subcommand {
			switch arg {
			case "server", "remote-control", "acp", "install", "update":
				return fmt.Errorf("%q is not supported in a profile", arg)
			}
			subcommand = true
		}
	}
	return nil
}
