package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testTUICommand  = `/bin/sh -c 'ORCA_PANE_KEY=${ORCA_PANE_KEY-} /Users/andie/.orca/agent-hooks/antigravity-tui-state.sh'`
	testHookCommand = `/bin/sh -c 'ORCA_ANTIGRAVITY_EVENT=PreInvocation /bin/sh /Users/andie/.orca/agent-hooks/antigravity-hook.sh'`
)

func writeOrcaSource(t *testing.T, f fixture) {
	t.Helper()
	settings := `{
  "model": "default-model",
  "title": {"type": "command", "command": ` + jsonString(testTUICommand) + `},
  "trustedWorkspaces": ["/orca/pretrusted"]
}`
	hooks := `{"orca-status": {"PreInvocation": [{"type": "command", "command": ` + jsonString(testHookCommand) + `}], "Stop": [{"type": "command", "command": ` + jsonString(testHookCommand) + `}]}}`
	writePrivateFile(t, filepath.Join(f.home, ".gemini", "antigravity-cli", "settings.json"), settings)
	writePrivateFile(t, filepath.Join(f.home, ".gemini", "config", "hooks.json"), hooks)
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func readJSONTestFile(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return m
}

func profileSettingsPath(f fixture, name string) string {
	return filepath.Join(f.dir(name), dataDir, "settings.json")
}

func profileHooksPath(f fixture, name string) string {
	return filepath.Join(f.dir(name), "config", "hooks.json")
}

func statusJSON(t *testing.T, out string) orcaStatusResult {
	t.Helper()
	var got orcaStatusResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid status JSON %q: %v", out, err)
	}
	return got
}

func doOrca(t *testing.T, f fixture, want int, args ...string) string {
	t.Helper()
	out, diag := f.call(want, "", append([]string{"orca"}, args...)...)
	if want == 0 && diag != "" && strings.Contains(diag, "agys:") {
		t.Fatalf("unexpected stderr: %q", diag)
	}
	return out
}

func TestOrcaEnableSyncStatusDisable(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	makeProfile(t, f, "other")
	// User content must survive the merge.
	writePrivateFile(t, profileSettingsPath(f, "work"), `{"model":"mine","extra":"keep"}`)
	writePrivateFile(t, profileHooksPath(f, "work"), `{"user-hook":{"Stop":[{"type":"command","command":"my-hook"}]}}`)

	if out := doOrca(t, f, 0, "enable"); !strings.Contains(out, "2 profile") {
		t.Fatalf("enable output: %q", out)
	}
	for _, name := range []string{"work", "other"} {
		s := readJSONTestFile(t, profileSettingsPath(f, name))
		if _, ok := s["title"]; !ok {
			t.Fatalf("%s missing title hook: %v", name, s)
		}
		h := readJSONTestFile(t, profileHooksPath(f, name))
		if _, ok := h["orca-status"]; !ok {
			t.Fatalf("%s missing orca-status hook: %v", name, h)
		}
	}
	work := readJSONTestFile(t, profileSettingsPath(f, "work"))
	if work["model"] != "mine" || work["extra"] != "keep" {
		t.Fatalf("user settings lost: %v", work)
	}
	workHooks := readJSONTestFile(t, profileHooksPath(f, "work"))
	if _, ok := workHooks["user-hook"]; !ok {
		t.Fatalf("user hook lost: %v", workHooks)
	}
	if st, err := os.Stat(filepath.Join(f.dir("_orca"), "state.json")); err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("state file: %v %v", st, err)
	}
	got := statusJSON(t, doOrca(t, f, 0, "status", "--json"))
	if !got.Enabled || got.HooksSource != "available" || got.HookFingerprint == "" || len(got.Profiles) != 2 {
		t.Fatalf("status: %+v", got)
	}
	for _, p := range got.Profiles {
		if p.Hooks != "current" {
			t.Fatalf("profile not current: %+v", got)
		}
	}

	// Simulate an Orca hook update; status detects stale, sync repairs.
	writeOrcaSourceVariant(t, f, "changed")
	if got = statusJSON(t, doOrca(t, f, 0, "status", "--json")); got.Profiles[0].Hooks != "stale" && got.Profiles[1].Hooks != "stale" {
		t.Fatalf("stale not detected: %+v", got)
	}
	doOrca(t, f, 0, "sync", "work", "work")
	got = statusJSON(t, doOrca(t, f, 0, "status", "--json"))
	states := map[string]string{}
	for _, p := range got.Profiles {
		states[p.Name] = p.Hooks
	}
	if states["work"] != "current" || states["other"] != "stale" {
		t.Fatalf("selective sync wrong: %v", states)
	}
	doOrca(t, f, 0, "sync")
	got = statusJSON(t, doOrca(t, f, 0, "status", "--json"))
	for _, p := range got.Profiles {
		if p.Hooks != "current" {
			t.Fatalf("sync all did not refresh: %+v", got)
		}
	}

	doOrca(t, f, 0, "disable")
	work = readJSONTestFile(t, profileSettingsPath(f, "work"))
	if _, ok := work["title"]; ok || work["model"] != "mine" || work["extra"] != "keep" {
		t.Fatalf("disable settings result: %v", work)
	}
	workHooks = readJSONTestFile(t, profileHooksPath(f, "work"))
	if _, ok := workHooks["orca-status"]; ok {
		t.Fatalf("disable left orca hook: %v", workHooks)
	}
	if _, ok := workHooks["user-hook"]; !ok {
		t.Fatalf("disable removed user hook: %v", workHooks)
	}
	// "other" had neither file before enable; disable must not leave "{}" behind.
	for _, path := range []string{profileSettingsPath(f, "other"), profileHooksPath(f, "other")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("disable left %s behind: %v", path, err)
		}
	}
	got = statusJSON(t, doOrca(t, f, 0, "status", "--json"))
	if got.Enabled {
		t.Fatalf("still enabled: %+v", got)
	}
}

func writeOrcaSourceVariant(t *testing.T, f fixture, marker string) {
	t.Helper()
	// Distinct content but still recognizable Orca-managed hooks.
	cmd := testTUICommand + " # " + marker
	hcmd := testHookCommand + " # " + marker
	settings := `{"title":{"type":"command","command":` + jsonString(cmd) + `}}`
	hooks := `{"orca-status":{"PreInvocation":[{"type":"command","command":` + jsonString(hcmd) + `}]}}`
	writePrivateFile(t, filepath.Join(f.home, ".gemini", "antigravity-cli", "settings.json"), settings)
	writePrivateFile(t, filepath.Join(f.home, ".gemini", "config", "hooks.json"), hooks)
}

func TestOrcaEnableNeedsSourceHooks(t *testing.T) {
	f := setup(t)
	makeProfile(t, f, "work")
	if _, diag := f.call(2, "", "orca", "enable"); !strings.Contains(diag, "hooks") {
		t.Fatalf("missing source accepted: %q", diag)
	}
	if _, err := os.Stat(filepath.Join(f.dir("_orca"), "state.json")); !os.IsNotExist(err) {
		t.Fatalf("state written without source: %v", err)
	}
}

func TestOrcaSyncRefusesActiveProfile(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	doOrca(t, f, 0, "enable")
	lock, err := lockProfile(f.dir("work"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if _, diag := f.call(2, "", "orca", "sync"); !strings.Contains(diag, "in use") {
		t.Fatalf("sync during active session: %q", diag)
	}
}

func TestOrcaHookConflictsDoNotOverwrite(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	writePrivateFile(t, profileSettingsPath(f, "work"), `{"title":{"type":"command","command":"my-title"},"statusLine":{"type":"command","command":"my-status"}}`)
	original, _ := os.ReadFile(profileSettingsPath(f, "work"))
	if _, diag := f.call(2, "", "orca", "enable"); !strings.Contains(diag, "title") && !strings.Contains(diag, "statusLine") {
		t.Fatalf("conflict not reported: %q", diag)
	}
	after, _ := os.ReadFile(profileSettingsPath(f, "work"))
	if string(after) != string(original) {
		t.Fatal("conflict modified user settings")
	}
	if _, err := os.Stat(filepath.Join(f.dir("_orca"), "state.json")); !os.IsNotExist(err) {
		t.Fatalf("state written after conflict: %v", err)
	}
}

func TestOrcaHookGroupConflictDoesNotOverwrite(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	settingsOriginal := `{"model":"mine"}`
	hooksOriginal := `{"orca-status":{"Stop":[{"type":"command","command":"my-hook"}]},"keep":{"Stop":[{"type":"command","command":"keep-me"}]}}`
	writePrivateFile(t, profileSettingsPath(f, "work"), settingsOriginal)
	writePrivateFile(t, profileHooksPath(f, "work"), hooksOriginal)
	if _, diag := f.call(2, "", "orca", "enable"); !strings.Contains(diag, "orca-status") {
		t.Fatalf("hook group conflict not reported: %q", diag)
	}
	afterSettings, _ := os.ReadFile(profileSettingsPath(f, "work"))
	afterHooks, _ := os.ReadFile(profileHooksPath(f, "work"))
	if string(afterSettings) != settingsOriginal || string(afterHooks) != hooksOriginal {
		t.Fatal("hook group conflict modified profile files")
	}
	if _, err := os.Stat(filepath.Join(f.dir("_orca"), "state.json")); !os.IsNotExist(err) {
		t.Fatalf("state written after conflict: %v", err)
	}
	got := statusJSON(t, doOrca(t, f, 0, "status", "--json"))
	if len(got.Profiles) != 1 || got.Profiles[0].Hooks != "conflict" {
		t.Fatalf("status should report conflict: %+v", got)
	}
}

func TestOrcaStatusAndEnableRejectUnsafeTargets(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	host := filepath.Join(f.home, "host")
	if err := os.MkdirAll(host, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(host, filepath.Join(f.dir("work"), dataDir)); err != nil {
		t.Fatal(err)
	}
	if _, diag := f.call(2, "", "orca", "enable"); !strings.Contains(diag, "unsafe") && !strings.Contains(diag, "directory") {
		t.Fatalf("symlink target not rejected: %q", diag)
	}
}

func TestDoctorChecksSharedAndOrcaHooks(t *testing.T) {
	f := setup(t)
	f.backend(`if [ "$1" = "--gemini_dir=$HOME/profile" ] && [ "$2" = "--no-server" ] && [ "$3" = login ] && [ "$4" = --status ] && [ -f "$HOME/profile/antigravity-cli/antigravity-oauth-token" ]; then
 echo 'Error: failed to load saved credentials: failed to unmarshal token: unexpected end of JSON input' >&2; exit 1
fi
exit 7`)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{"model":"shared-model"}`)
	doOrca(t, f, 0, "enable")
	out, _ := f.call(0, "", "doctor")
	for _, want := range []string{"Shared settings: valid", "Orca hooks work: current"} {
		if !strings.Contains(out, want) {
			t.Fatalf("doctor output lacks %q: %q", want, out)
		}
	}
	writeOrcaSourceVariant(t, f, "new")
	if _, diag := f.call(2, "", "doctor"); !strings.Contains(diag, "orca sync") {
		t.Fatalf("doctor did not report stale hooks: %q", diag)
	}
}

func TestOrcaAutoSyncOnAdd(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	doOrca(t, f, 0, "enable")
	f.call(37, "", "add", "fresh", "--no-browser")
	s := readJSONTestFile(t, profileSettingsPath(f, "fresh"))
	if _, ok := s["title"]; !ok {
		t.Fatalf("new profile missing title: %v", s)
	}
	h := readJSONTestFile(t, profileHooksPath(f, "fresh"))
	if _, ok := h["orca-status"]; !ok {
		t.Fatalf("new profile missing hooks: %v", h)
	}
	got := statusJSON(t, doOrca(t, f, 0, "status", "--json"))
	for _, p := range got.Profiles {
		if p.Name == "fresh" && p.Hooks != "current" {
			t.Fatalf("fresh profile status: %+v", got)
		}
	}
}
