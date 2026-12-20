package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	orcaStateDirName  = "_orca"
	orcaStateFileName = "state.json"
)

var (
	errNoOrcaHooks  = errors.New("Orca Antigravity hooks are not installed; open Orca and enable Antigravity CLI first")
	tuiHookNames    = []string{"antigravity-tui-state.sh", "antigravity-tui-state.cmd"}
	statusHookNames = []string{"antigravity-hook.sh", "antigravity-hook.cmd"}
)

type orcaState struct {
	Enabled     bool   `json:"enabled"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

type orcaStatusResult struct {
	SchemaVersion   int                 `json:"schemaVersion"`
	Enabled         bool                `json:"enabled"`
	HooksSource     string              `json:"hooksSource"`
	HookFingerprint string              `json:"hookFingerprint"`
	Profiles        []orcaProfileStatus `json:"profiles"`
}

type orcaProfileStatus struct {
	Name  string `json:"name"`
	Hooks string `json:"hooks"`
}

type orcaHookSource struct {
	settings    map[string]json.RawMessage
	hookGroups  map[string]json.RawMessage
	fingerprint string
}

func rawHasCommand(raw json.RawMessage, needles []string) bool {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return false
	}
	var walk func(any) bool
	walk = func(v any) bool {
		switch x := v.(type) {
		case map[string]any:
			for key, child := range x {
				if key == "command" {
					if s, ok := child.(string); ok {
						for _, needle := range needles {
							if strings.Contains(s, needle) {
								return true
							}
						}
					}
				}
				if walk(child) {
					return true
				}
			}
		case []any:
			for _, child := range x {
				if walk(child) {
					return true
				}
			}
		}
		return false
	}
	return walk(value)
}

func canonicalJSON(raw []byte) ([]byte, error) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func rawMapCanonical(m map[string]json.RawMessage) ([]byte, error) {
	out := make(map[string]any, len(m))
	for key, raw := range m {
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		out[key] = value
	}
	return json.Marshal(out)
}

func sameRawMap(a, b map[string]json.RawMessage) bool {
	aa, err := rawMapCanonical(a)
	if err != nil {
		return false
	}
	bb, err := rawMapCanonical(b)
	if err != nil {
		return false
	}
	return bytes.Equal(aa, bb)
}

func hooksFingerprint(settings, groups map[string]json.RawMessage) (string, error) {
	canonical := func(m map[string]json.RawMessage) (map[string]any, error) {
		out := make(map[string]any, len(m))
		for key, raw := range m {
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				return nil, err
			}
			out[key] = value
		}
		return out, nil
	}
	s, err := canonical(settings)
	if err != nil {
		return "", err
	}
	g, err := canonical(groups)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(map[string]any{"settings": s, "hooks": g})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func loadOrcaHooks(root string) (orcaHookSource, error) {
	home := filepath.Dir(root)
	settingsRaw, err := os.ReadFile(filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return orcaHookSource{}, errNoOrcaHooks
		}
		return orcaHookSource{}, fmt.Errorf("read default agy settings: %w", err)
	}
	hooksRaw, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "hooks.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return orcaHookSource{}, errNoOrcaHooks
		}
		return orcaHookSource{}, fmt.Errorf("read default Orca hooks: %w", err)
	}
	settings, err := parseJSONObject(settingsRaw, "default agy settings")
	if err != nil {
		return orcaHookSource{}, err
	}
	hooks, err := parseJSONObject(hooksRaw, "default Orca hooks")
	if err != nil {
		return orcaHookSource{}, err
	}
	src := orcaHookSource{settings: map[string]json.RawMessage{}, hookGroups: map[string]json.RawMessage{}}
	for _, slot := range []string{"title", "statusLine"} {
		if raw, ok := settings[slot]; ok && rawHasCommand(raw, tuiHookNames) {
			src.settings[slot] = raw
		}
	}
	for name, raw := range hooks {
		if rawHasCommand(raw, statusHookNames) {
			src.hookGroups[name] = raw
		}
	}
	if len(src.settings) == 0 || len(src.hookGroups) == 0 {
		return orcaHookSource{}, errNoOrcaHooks
	}
	fp, err := hooksFingerprint(src.settings, src.hookGroups)
	if err != nil {
		return orcaHookSource{}, err
	}
	src.fingerprint = fp
	return src, nil
}

func loadJSONMapFile(path string, allowEmpty bool) (map[string]json.RawMessage, bool, error) {
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !regularPrivateFile(st) {
		return nil, false, fmt.Errorf("unsafe file %s", path)
	}
	raw, err := openPrivateRegular(path, 0)
	if err != nil {
		return nil, false, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		if allowEmpty {
			return map[string]json.RawMessage{}, true, nil
		}
		return nil, true, fmt.Errorf("%s is empty", path)
	}
	m, err := parseJSONObject(raw, path)
	if err != nil {
		return nil, true, err
	}
	return m, true, nil
}

func ownedDirExists(path string) (bool, error) {
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !st.IsDir() || !owned(st) {
		return false, fmt.Errorf("unsafe directory %s", path)
	}
	return true, nil
}

func ensureOwnedDir(path string, create bool) error {
	exists, err := ownedDirExists(path)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if !create {
		return nil
	}
	if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	if _, err := ownedDirExists(path); err != nil {
		return err
	}
	return nil
}

func cloneRawMap(src map[string]json.RawMessage) map[string]json.RawMessage {
	dst := make(map[string]json.RawMessage, len(src))
	for key, value := range src {
		dst[key] = append(json.RawMessage(nil), value...)
	}
	return dst
}

func profileHookMaps(root, name string) (settings, hooks map[string]json.RawMessage, settingsExists, hooksExists bool, err error) {
	profile := filepath.Join(root, name)
	exists, err := ownedDirExists(profile)
	if err != nil {
		return nil, nil, false, false, err
	}
	if !exists {
		return nil, nil, false, false, fmt.Errorf("profile %q not found", name)
	}
	dataPath := filepath.Join(profile, dataDir)
	if exists, err = ownedDirExists(dataPath); err != nil {
		return nil, nil, false, false, err
	}
	settings = map[string]json.RawMessage{}
	if exists {
		loaded, ok, err := loadJSONMapFile(filepath.Join(dataPath, "settings.json"), true)
		if err != nil {
			return nil, nil, false, false, err
		}
		settings, settingsExists = loaded, ok
		if settings == nil {
			settings = map[string]json.RawMessage{}
		}
	}
	configPath := filepath.Join(profile, "config")
	if exists, err = ownedDirExists(configPath); err != nil {
		return nil, nil, false, false, err
	}
	hooks = map[string]json.RawMessage{}
	if exists {
		loaded, ok, err := loadJSONMapFile(filepath.Join(configPath, "hooks.json"), true)
		if err != nil {
			return nil, nil, false, false, err
		}
		hooks, hooksExists = loaded, ok
		if hooks == nil {
			hooks = map[string]json.RawMessage{}
		}
	}
	return settings, hooks, settingsExists, hooksExists, nil
}

func mergeOrcaHooks(targetSettings, targetHooks map[string]json.RawMessage, src orcaHookSource) (map[string]json.RawMessage, map[string]json.RawMessage, error) {
	newSettings := cloneRawMap(targetSettings)
	newHooks := cloneRawMap(targetHooks)
	slots := []string{"title", "statusLine"}
	customOccupied := map[string]bool{}
	for _, slot := range slots {
		if raw, ok := targetSettings[slot]; ok && !rawHasCommand(raw, tuiHookNames) {
			customOccupied[slot] = true
		}
	}
	for _, slot := range slots {
		if raw, ok := newSettings[slot]; ok && rawHasCommand(raw, tuiHookNames) {
			delete(newSettings, slot)
		}
	}
	used := map[string]bool{}
	for _, wanted := range slots {
		raw, ok := src.settings[wanted]
		if !ok {
			continue
		}
		chosen := ""
		if !customOccupied[wanted] {
			chosen = wanted
		} else {
			for _, candidate := range slots {
				if !customOccupied[candidate] {
					chosen = candidate
					break
				}
			}
		}
		if chosen == "" || used[chosen] {
			return nil, nil, fmt.Errorf("profile already uses custom title and statusLine hooks")
		}
		newSettings[chosen] = append(json.RawMessage(nil), raw...)
		used[chosen] = true
	}

	for name, raw := range targetHooks {
		if rawHasCommand(raw, statusHookNames) {
			delete(newHooks, name)
		}
	}
	for name, raw := range src.hookGroups {
		if _, exists := newHooks[name]; exists {
			return nil, nil, fmt.Errorf("profile already has a custom %q hook group", name)
		}
		newHooks[name] = append(json.RawMessage(nil), raw...)
	}
	return newSettings, newHooks, nil
}

func stripOrcaHooks(settings, hooks map[string]json.RawMessage) (map[string]json.RawMessage, map[string]json.RawMessage) {
	newSettings := cloneRawMap(settings)
	newHooks := cloneRawMap(hooks)
	for _, slot := range []string{"title", "statusLine"} {
		if raw, ok := newSettings[slot]; ok && rawHasCommand(raw, tuiHookNames) {
			delete(newSettings, slot)
		}
	}
	for name, raw := range newHooks {
		if rawHasCommand(raw, statusHookNames) {
			delete(newHooks, name)
		}
	}
	return newSettings, newHooks
}

func writeBytesAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if st, err := os.Lstat(path); err == nil {
		if !regularPrivateFile(st) {
			return fmt.Errorf("unsafe file %s", path)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".agys-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(name)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func marshalJSONMap(m map[string]json.RawMessage) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeJSONMapFile(path string, m map[string]json.RawMessage) error {
	data, err := marshalJSONMap(m)
	if err != nil {
		return err
	}
	return writeBytesAtomic(path, data)
}

// writeOrRemoveJSONMapFile writes m, or removes the file when nothing is left.
// After stripping Orca entries an empty object means the file only held what
// enable added, so leaving "{}" behind would be residue the user never had.
func writeOrRemoveJSONMapFile(path string, m map[string]json.RawMessage) error {
	if len(m) > 0 {
		return writeJSONMapFile(path, m)
	}
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !regularPrivateFile(st) {
		return fmt.Errorf("unsafe file %s", path)
	}
	return os.Remove(path)
}

func loadOrcaState(root string) (orcaState, error) {
	var state orcaState
	base, err := privateDir(root, false)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	base.Close()
	dir := filepath.Join(root, orcaStateDirName)
	exists, err := ownedDirExists(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return state, nil
		}
		return state, err
	}
	if !exists {
		return state, nil
	}
	path := filepath.Join(dir, orcaStateFileName)
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	if !regularPrivateFile(st) {
		return state, fmt.Errorf("unsafe file %s", path)
	}
	raw, err := openPrivateRegular(path, 0)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return state, fmt.Errorf("Orca state: %w", err)
	}
	return state, nil
}

func writeOrcaState(root string, state orcaState) error {
	base, err := privateDir(root, true)
	if err != nil {
		return err
	}
	base.Close()
	dir, err := privateDir(filepath.Join(root, orcaStateDirName), true)
	if err != nil {
		return err
	}
	dir.Close()
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeBytesAtomic(filepath.Join(root, orcaStateDirName, orcaStateFileName), raw)
}

func dedupeNames(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

func lockOrcaProfiles(root string, names []string) ([]*os.File, error) {
	var locks []*os.File
	for _, name := range dedupeNames(names) {
		if !validName(name) {
			for _, f := range locks {
				f.Close()
			}
			return nil, fmt.Errorf("invalid profile name: %s", name)
		}
		lock, err := lockProfile(filepath.Join(root, name), true)
		if err != nil {
			for _, f := range locks {
				f.Close()
			}
			return nil, err
		}
		locks = append(locks, lock)
	}
	return locks, nil
}

type orcaApplyPlan struct {
	name            string
	settings, hooks map[string]json.RawMessage
	writeSettings   bool
	writeHooks      bool
	settingsExists  bool
	hooksExists     bool
}

func planOrcaSync(root string, names []string, src orcaHookSource) ([]orcaApplyPlan, error) {
	plans := make([]orcaApplyPlan, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		settings, hooks, settingsExists, hooksExists, err := profileHookMaps(root, name)
		if err != nil {
			return nil, err
		}
		mergedSettings, mergedHooks, err := mergeOrcaHooks(settings, hooks, src)
		if err != nil {
			return nil, fmt.Errorf("profile %q: %w", name, err)
		}
		plans = append(plans, orcaApplyPlan{
			name:           name,
			settings:       mergedSettings,
			hooks:          mergedHooks,
			writeSettings:  !sameRawMap(settings, mergedSettings),
			writeHooks:     !sameRawMap(hooks, mergedHooks),
			settingsExists: settingsExists,
			hooksExists:    hooksExists,
		})
	}
	return plans, nil
}

func applyOrcaPlan(root string, plan orcaApplyPlan) error {
	profile := filepath.Join(root, plan.name)
	if err := ensureOwnedDir(filepath.Join(profile, dataDir), plan.writeSettings); err != nil {
		return err
	}
	if err := ensureOwnedDir(filepath.Join(profile, "config"), plan.writeHooks); err != nil {
		return err
	}
	if plan.writeSettings {
		if err := writeJSONMapFile(filepath.Join(profile, dataDir, "settings.json"), plan.settings); err != nil {
			return err
		}
	}
	if plan.writeHooks {
		if err := writeJSONMapFile(filepath.Join(profile, "config", "hooks.json"), plan.hooks); err != nil {
			return err
		}
	}
	return nil
}

func syncOrcaProfiles(root string, names []string, src orcaHookSource) (int, error) {
	locks, err := lockOrcaProfiles(root, names)
	if err != nil {
		return 0, err
	}
	defer func() {
		for _, lock := range locks {
			lock.Close()
		}
	}()
	plans, err := planOrcaSync(root, names, src)
	if err != nil {
		return 0, err
	}
	written := 0
	for _, plan := range plans {
		if err := applyOrcaPlan(root, plan); err != nil {
			return written, err
		}
		if plan.writeSettings || plan.writeHooks {
			written++
		}
	}
	return written, nil
}

func readProfileNames(root string) ([]string, error) {
	rows, err := profiles(root)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.name
	}
	return names, nil
}

func orcaEnable(root string) error {
	src, err := loadOrcaHooks(root)
	if err != nil {
		return fmt.Errorf("enable Orca integration: %w", err)
	}
	names, err := readProfileNames(root)
	if err != nil {
		return err
	}
	if _, err := syncOrcaProfiles(root, names, src); err != nil {
		return err
	}
	if err := writeOrcaState(root, orcaState{Enabled: true, Fingerprint: src.fingerprint}); err != nil {
		return err
	}
	fmt.Printf("Orca integration enabled for %d profile(s)\n", len(names))
	return nil
}

func orcaSync(root string, names []string) error {
	state, err := loadOrcaState(root)
	if err != nil {
		return err
	}
	if !state.Enabled {
		return errors.New("Orca integration is not enabled; run agys orca enable")
	}
	src, err := loadOrcaHooks(root)
	if err != nil {
		return fmt.Errorf("sync Orca hooks: %w", err)
	}
	if len(names) == 0 {
		names, err = readProfileNames(root)
		if err != nil {
			return err
		}
	}
	names = dedupeNames(names)
	if len(names) == 0 {
		fmt.Println("No profiles to sync.")
		return nil
	}
	written, err := syncOrcaProfiles(root, names, src)
	if err != nil {
		return err
	}
	_ = written
	fmt.Printf("Orca hooks synced for %d profile(s)\n", len(names))
	return nil
}

func orcaDisable(root string) error {
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	names, err := readProfileNames(root)
	if err != nil {
		return err
	}
	locks, err := lockOrcaProfiles(root, names)
	if err != nil {
		return err
	}
	defer func() {
		for _, lock := range locks {
			lock.Close()
		}
	}()
	for _, name := range names {
		settings, hooks, settingsExists, hooksExists, err := profileHookMaps(root, name)
		if err != nil {
			return err
		}
		newSettings, newHooks := stripOrcaHooks(settings, hooks)
		if settingsExists && !sameRawMap(settings, newSettings) {
			if err := ensureOwnedDir(filepath.Join(root, name, dataDir), true); err != nil {
				return err
			}
			if err := writeOrRemoveJSONMapFile(filepath.Join(root, name, dataDir, "settings.json"), newSettings); err != nil {
				return err
			}
		}
		if hooksExists && !sameRawMap(hooks, newHooks) {
			if err := ensureOwnedDir(filepath.Join(root, name, "config"), true); err != nil {
				return err
			}
			if err := writeOrRemoveJSONMapFile(filepath.Join(root, name, "config", "hooks.json"), newHooks); err != nil {
				return err
			}
		}
	}
	if err := writeOrcaState(root, orcaState{Enabled: false}); err != nil {
		return err
	}
	fmt.Printf("Orca integration disabled for %d profile(s)\n", len(names))
	return nil
}

func orcaStatus(root string, asJSON bool) error {
	state, err := loadOrcaState(root)
	if err != nil {
		return err
	}
	src, srcErr := loadOrcaHooks(root)
	if srcErr != nil && !errors.Is(srcErr, errNoOrcaHooks) {
		return srcErr
	}
	result := orcaStatusResult{SchemaVersion: 1, Enabled: state.Enabled, HooksSource: "missing", Profiles: []orcaProfileStatus{}}
	if srcErr == nil {
		result.HooksSource = "available"
		result.HookFingerprint = src.fingerprint
	}
	names, err := readProfileNames(root)
	if err != nil {
		return err
	}
	for _, name := range names {
		settings, hooks, _, _, err := profileHookMaps(root, name)
		if err != nil {
			return err
		}
		result.Profiles = append(result.Profiles, orcaProfileStatus{Name: name, Hooks: profileHooksStatus(settings, hooks, src, srcErr)})
	}
	if asJSON {
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	fmt.Printf("Orca integration: %s\n", map[bool]string{true: "enabled", false: "disabled"}[result.Enabled])
	if result.HooksSource == "available" {
		fmt.Printf("Orca hooks: available (%s)\n", result.HookFingerprint)
	} else {
		fmt.Println("Orca hooks: missing")
	}
	for _, p := range result.Profiles {
		fmt.Printf("%-20s %s\n", p.Name, p.Hooks)
	}
	return nil
}

func orcaCLI(root string, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: agys orca enable|sync|status|disable|start ...")
	}
	switch args[0] {
	case "enable":
		if len(args) != 1 && !(len(args) == 2 && args[1] == "--all") {
			return errors.New("usage: agys orca enable [--all]")
		}
		return orcaEnable(root)
	case "sync":
		return orcaSync(root, args[1:])
	case "status":
		if len(args) == 2 && args[1] == "--json" {
			return orcaStatus(root, true)
		}
		if len(args) != 1 {
			return errors.New("usage: agys orca status [--json]")
		}
		return orcaStatus(root, false)
	case "disable":
		if len(args) != 1 {
			return errors.New("usage: agys orca disable")
		}
		return orcaDisable(root)
	case "start":
		return orcaStart(root, args[1:])
	default:
		return fmt.Errorf("unknown orca command %q", args[0])
	}
}

func profileHooksStatus(settings, hooks map[string]json.RawMessage, src orcaHookSource, srcErr error) string {
	hasAny := false
	for _, slot := range []string{"title", "statusLine"} {
		if raw, ok := settings[slot]; ok && rawHasCommand(raw, tuiHookNames) {
			hasAny = true
		}
	}
	for _, raw := range hooks {
		if rawHasCommand(raw, statusHookNames) {
			hasAny = true
		}
	}
	if srcErr != nil {
		if hasAny {
			return "stale"
		}
		return "missing"
	}
	mergedSettings, mergedHooks, err := mergeOrcaHooks(settings, hooks, src)
	if err != nil {
		return "conflict"
	}
	if sameRawMap(settings, mergedSettings) && sameRawMap(hooks, mergedHooks) && hasAny {
		return "current"
	}
	if !hasAny {
		return "missing"
	}
	return "stale"
}

func maybeAutoSyncNewProfile(root, name string) error {
	state, err := loadOrcaState(root)
	if err != nil {
		return err
	}
	if !state.Enabled {
		return nil
	}
	src, err := loadOrcaHooks(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "agys: Orca hooks unavailable; run agys orca sync after Orca is ready: %v\n", err)
		return nil
	}
	settings, hooks, _, _, err := profileHookMaps(root, name)
	if err != nil {
		return err
	}
	newSettings, newHooks, err := mergeOrcaHooks(settings, hooks, src)
	if err != nil {
		return err
	}
	plan := orcaApplyPlan{
		name: name, settings: newSettings, hooks: newHooks,
		writeSettings: !sameRawMap(settings, newSettings), writeHooks: !sameRawMap(hooks, newHooks),
	}
	return applyOrcaPlan(root, plan)
}
