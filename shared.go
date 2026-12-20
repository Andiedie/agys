package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	sharedDirName      = "_shared"
	sharedSettingsName = "settings.json"
	maxSettingsFile    = 1 << 20
)

// Shared settings are deliberately limited to non-secret preferences. Hooks
// and commands belong to the explicit Orca integration path, not this file.
var sharedSettingKeys = map[string]bool{
	"model":              true,
	"showFeedbackSurvey": true,
	"toolPermission":     true,
	"trustedWorkspaces":  true,
}

func parseJSONObject(raw []byte, what string) (map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, fmt.Errorf("%s must be a JSON object", what)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	if m == nil {
		return nil, fmt.Errorf("%s must be a JSON object", what)
	}
	return m, nil
}

func parseTrustedWorkspaceList(raw []byte) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, errors.New("trustedWorkspaces must be an array of absolute directory strings")
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return nil, fmt.Errorf("trustedWorkspaces: %w", err)
	}
	for _, p := range list {
		if p == "" || !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
			return nil, errors.New("trustedWorkspaces must contain non-empty absolute paths")
		}
	}
	return list, nil
}

func openPrivateRegular(path string, requireMode os.FileMode) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !regularPrivateFile(st) || requireMode != 0 && st.Mode().Perm() != requireMode {
		return nil, fmt.Errorf("unsafe file %s", path)
	}
	if st.Size() > maxSettingsFile {
		return nil, fmt.Errorf("settings file is too large: %s", path)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(st, info) || !regularPrivateFile(info) || requireMode != 0 && info.Mode().Perm() != requireMode {
		return nil, fmt.Errorf("unsafe or changed file %s", path)
	}
	return io.ReadAll(io.LimitReader(f, maxSettingsFile+1))
}

func validateSharedSettings(m map[string]json.RawMessage) error {
	for key, raw := range m {
		if !sharedSettingKeys[key] {
			return fmt.Errorf("shared settings key %q is not supported", key)
		}
		switch key {
		case "model", "toolPermission":
			trimmed := bytes.TrimSpace(raw)
			var value string
			if len(trimmed) == 0 || trimmed[0] != '"' || json.Unmarshal(trimmed, &value) != nil || value == "" {
				return fmt.Errorf("shared settings key %q must be a non-empty string", key)
			}
		case "showFeedbackSurvey":
			var value bool
			trimmed := bytes.TrimSpace(raw)
			if json.Unmarshal(trimmed, &value) != nil || string(trimmed) != "true" && string(trimmed) != "false" {
				return errors.New("showFeedbackSurvey must be true or false")
			}
		case "trustedWorkspaces":
			if _, err := parseTrustedWorkspaceList(raw); err != nil {
				return err
			}
		}
	}
	return nil
}

// A missing _shared directory/file means no shared layer. Existing paths are
// checked without following links or relaxing their permissions.
func loadSharedSettings(root string) (map[string]json.RawMessage, error) {
	dir := filepath.Join(root, sharedDirName)
	st, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.IsDir() || !owned(st) || st.Mode().Perm() != 0700 {
		return nil, fmt.Errorf("unsafe shared settings directory %s", dir)
	}
	raw, err := openPrivateRegular(filepath.Join(dir, sharedSettingsName), 0600)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m, err := parseJSONObject(raw, "shared settings")
	if err != nil {
		return nil, err
	}
	if err := validateSharedSettings(m); err != nil {
		return nil, err
	}
	return m, nil
}

func readProfileTrusted(root, name string) ([]string, error) {
	dir := filepath.Join(root, name, dataDir)
	st, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.IsDir() || !owned(st) {
		return nil, fmt.Errorf("unsafe profile data directory %s", dir)
	}
	path := filepath.Join(dir, "settings.json")
	raw, err := openPrivateRegular(path, 0)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m, err := parseJSONObject(raw, "profile settings")
	if err != nil {
		// A profile may contain a native/sample non-object settings file. It
		// has no trustedWorkspaces to merge; the native client stays the judge.
		return nil, nil
	}
	value, ok := m["trustedWorkspaces"]
	if !ok {
		return nil, nil
	}
	list, err := parseTrustedWorkspaceList(value)
	if err != nil {
		return nil, nil
	}
	return list, nil
}

func readDefaultAGYTrusted(root string) ([]string, error) {
	path := filepath.Join(filepath.Dir(root), ".gemini", "antigravity-cli", "settings.json")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m, err := parseJSONObject(raw, "default agy settings")
	if err != nil {
		return nil, err
	}
	value, ok := m["trustedWorkspaces"]
	if !ok {
		return nil, nil
	}
	return parseTrustedWorkspaceList(value)
}

func valueFlags() map[string]bool {
	return map[string]bool{
		"p": true, "print": true, "prompt": true, "i": true, "prompt-interactive": true,
		"model": true, "agent": true, "project": true, "mode": true, "add-dir": true,
		"settings": true, "effort": true, "input-format": true, "json-schema": true,
		"output-format": true, "print-timeout": true, "log-file": true,
		"r": true, "resume": true, "conversation": true,
	}
}

func parseSettingsFlag(value string) (map[string]json.RawMessage, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, errors.New("--settings needs a JSON object or file path")
	}
	raw := []byte(trimmed)
	if trimmed[0] != '{' {
		info, err := os.Stat(value)
		if err != nil {
			return nil, fmt.Errorf("--settings file: %w", err)
		}
		if !info.Mode().IsRegular() || info.Size() > maxSettingsFile {
			return nil, errors.New("--settings must name a regular file")
		}
		raw, err = os.ReadFile(value)
		if err != nil {
			return nil, fmt.Errorf("--settings file: %w", err)
		}
	}
	return parseJSONObject(raw, "--settings")
}

// stripSettingsArgs removes session-only --settings values from the native
// argument list. They are recombined into one overlay before exec.
func stripSettingsArgs(args []string) ([]string, []map[string]json.RawMessage, error) {
	out := make([]string, 0, len(args))
	var explicit []map[string]json.RawMessage
	pendingValue := ""
	end := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if pendingValue != "" {
			out = append(out, arg)
			pendingValue = ""
			continue
		}
		if end {
			out = append(out, arg)
			continue
		}
		if arg == "--" {
			out = append(out, arg)
			end = true
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			out = append(out, arg)
			continue
		}
		trimmed := strings.TrimLeft(arg, "-")
		key, value, inline := strings.Cut(trimmed, "=")
		key = strings.ReplaceAll(key, "_", "-")
		if key == "settings" {
			if !inline {
				if i+1 >= len(args) {
					return nil, nil, errors.New("--settings needs a JSON object or file path")
				}
				// If the following token is another flag, leave the pair for
				// the native client and the existing argument parser. This
				// preserves established passthrough behavior for odd values.
				if strings.HasPrefix(args[i+1], "-") {
					out = append(out, arg)
					continue
				}
				i++
				value = args[i]
			} else if strings.HasPrefix(value, "-") {
				out = append(out, arg)
				continue
			}
			m, err := parseSettingsFlag(value)
			if err != nil {
				return nil, nil, err
			}
			explicit = append(explicit, m)
			continue
		}
		out = append(out, arg)
		if valueFlags()[key] && !inline {
			pendingValue = key
		}
	}
	return out, explicit, nil
}

func appendTrustedUnique(dst []string, seen map[string]bool, list []string) []string {
	for _, p := range list {
		if !seen[p] {
			seen[p] = true
			dst = append(dst, p)
		}
	}
	return dst
}

func buildLaunchSettings(root, name string, args []string, orcaMode bool) ([]string, error) {
	args, explicit, err := stripSettingsArgs(args)
	if err != nil {
		return nil, err
	}
	shared, err := loadSharedSettings(root)
	if err != nil {
		return nil, err
	}
	profileTrust, err := readProfileTrusted(root, name)
	if err != nil {
		return nil, err
	}
	var orcaTrust []string
	if orcaMode {
		orcaTrust, err = readDefaultAGYTrusted(root)
		if err != nil {
			return nil, err
		}
	}
	overlay := make(map[string]json.RawMessage)
	for key, value := range shared {
		if key != "trustedWorkspaces" {
			overlay[key] = value
		}
	}
	for _, m := range explicit {
		for key, value := range m {
			if key != "trustedWorkspaces" {
				overlay[key] = value
			}
		}
	}
	// trustedWorkspaces is merged rather than replaced so a profile's own
	// approvals and Orca's pre-trust entries survive a shared overlay.
	seen := map[string]bool{}
	var trusted []string
	add := func(list []string) {
		trusted = appendTrustedUnique(trusted, seen, list)
	}
	if shared != nil {
		if raw, ok := shared["trustedWorkspaces"]; ok {
			list, _ := parseTrustedWorkspaceList(raw)
			add(list)
		}
	}
	add(orcaTrust)
	add(profileTrust)
	for _, m := range explicit {
		if raw, ok := m["trustedWorkspaces"]; ok {
			list, err := parseTrustedWorkspaceList(raw)
			if err != nil {
				return nil, err
			}
			add(list)
		}
	}
	if len(trusted) > 0 {
		raw, err := json.Marshal(trusted)
		if err != nil {
			return nil, err
		}
		overlay["trustedWorkspaces"] = raw
	}
	if len(overlay) == 0 {
		return args, nil
	}
	raw, err := json.Marshal(overlay)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(args)+2)
	out = append(out, "--settings", string(raw))
	out = append(out, args...)
	return out, nil
}
