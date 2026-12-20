package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func doctor(root string) error {
	bin, v, err := client()
	if err != nil {
		return err
	}
	fmt.Printf("agy %s (%s)\n", v, bin)
	if err := probe(bin, v); err != nil {
		return err
	}
	fmt.Println("Credential read path: OK (temporary file; no OAuth login or refresh tested)")
	rows, err := profiles(root)
	if err != nil {
		return err
	}
	bad := false
	for _, row := range rows {
		if row.state == "unsafe" || row.state == "empty" {
			fmt.Printf("%s: %s\n", row.name, row.state)
			bad = true
		}
	}
	if bad {
		return errors.New("check profile permissions, links and credential files")
	}
	fmt.Printf("Storage: %s (%d profiles)\n", root, len(rows))
	shared, err := loadSharedSettings(root)
	if err != nil {
		return fmt.Errorf("shared settings: %w", err)
	}
	if shared != nil {
		fmt.Println("Shared settings: valid")
	}
	state, err := loadOrcaState(root)
	if err != nil {
		return err
	}
	if state.Enabled {
		src, err := loadOrcaHooks(root)
		if err != nil {
			return fmt.Errorf("Orca integration is enabled but hooks are unavailable: %w", err)
		}
		badOrca := false
		for _, row := range rows {
			settings, hooks, _, _, err := profileHookMaps(root, row.name)
			if err != nil {
				return err
			}
			status := profileHooksStatus(settings, hooks, src, nil)
			fmt.Printf("Orca hooks %s: %s\n", row.name, status)
			if status != "current" {
				badOrca = true
			}
		}
		if badOrca {
			return errors.New("run agys orca sync to refresh Orca hooks")
		}
	} else {
		fmt.Println("Orca integration: disabled")
	}
	return nil
}

// A malformed marker is deliberately not a session. The selected path must
// yield a parse error, not a generic "signed out" or a successful login.
func probe(bin, v string) error {
	base, err := filepath.Abs(os.TempDir())
	if err != nil {
		return err
	}
	home, err := os.MkdirTemp(base, "agys-doctor-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	dir := filepath.Join(home, "profile")
	data := filepath.Join(dir, dataDir)
	if err = os.MkdirAll(data, 0700); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(data, tokenName), []byte("{"), 0600); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, append(flags(v, dir), "login", "--status")...)
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "TMPDIR=" + home, "PATH=" + os.Getenv("PATH"), "AGY_CLI_DISABLE_AUTO_UPDATE=true", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true"}
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("failed to unmarshal token: unexpected end of JSON input")) {
		return errors.New("credential read path not verified; do not sign in")
	}
	return nil
}
