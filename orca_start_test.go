package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func orcaStartCall(t *testing.T, f fixture, args ...string) (string, string) {
	t.Helper()
	return f.call(37, "", append([]string{"orca", "start"}, args...)...)
}

func TestOrcaStartPromptDirective(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	makeProfile(t, f, "kivo")
	writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{"model":"shared-model","trustedWorkspaces":["/shared/a"]}`)
	writePrivateFile(t, profileSettingsPath(f, "kivo"), `{"trustedWorkspaces":["/kivo/own"]}`)
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)

	out, diag := orcaStartCall(t, f, "--prompt-interactive", "[agys-profile=kivo]\n检查当前分支\n并汇报")
	if diag != "" {
		t.Fatalf("stderr: %q", diag)
	}
	args, settings := outputSettings(t, out)
	joined := strings.Join(args, "\x00")
	if !strings.Contains(joined, "--gemini_dir="+f.dir("kivo")) || strings.Contains(joined, f.dir("work")+"\x00") {
		t.Fatalf("wrong profile args: %q", args)
	}
	if strings.Contains(joined, "[agys-profile=") || strings.Contains(joined, "agys-profile") {
		t.Fatalf("directive leaked to agy: %q", args)
	}
	if !strings.Contains(joined, "\x00检查当前分支\n并汇报") {
		t.Fatalf("task text changed or not forwarded: %q", args)
	}
	if strings.Count(joined, "--prompt-interactive") != 1 {
		t.Fatalf("prompt flag count: %q", args)
	}
	if settings == nil {
		t.Fatalf("missing --settings: %q", out)
	}
	var model string
	_ = jsonUnmarshal(settings["model"], &model)
	if model != "shared-model" {
		t.Fatalf("shared model missing: %s", out)
	}
	want := "/shared/a\x00/orca/pretrusted\x00/kivo/own"
	if got := strings.Join(trustStrings(t, settings), "\x00"); got != want {
		t.Fatalf("trust = %q want %q", got, want)
	}
}

func jsonUnmarshal(raw []byte, v any) error {
	return json.Unmarshal(raw, v)
}

func TestOrcaStartInlineAndMarkerOnlyPrompt(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)
	out, _ := orcaStartCall(t, f, "--prompt-interactive=[agys-profile=work]\ninline task")
	args, _ := outputSettings(t, out)
	if !strings.Contains(strings.Join(args, "\x00"), "\x00inline task") || strings.Contains(strings.Join(args, "\x00"), "agys-profile") {
		t.Fatalf("inline directive: %q", args)
	}
	// A lone directive line selects the profile and leaves agy interactive.
	out, _ = orcaStartCall(t, f, "--prompt-interactive", "[agys-profile=work]")
	args, _ = outputSettings(t, out)
	if strings.Contains(strings.Join(args, "\x00"), "--prompt-interactive") {
		t.Fatalf("marker-only prompt should be removed: %q", args)
	}
	if !strings.Contains(strings.Join(args, "\x00"), "--gemini_dir="+f.dir("work")) {
		t.Fatalf("wrong profile: %q", args)
	}
}

func TestOrcaStartRejectsMissingOrBadDirective(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no-directive", []string{"--prompt-interactive", "hello"}, "[agys-profile=NAME]"},
		{"invalid-name", []string{"--prompt-interactive", "[agys-profile=Bad]\ntask"}, "invalid"},
		{"malformed-line", []string{"--prompt-interactive", "[agys-profile=work] task"}, "directive"},
		{"unknown-profile", []string{"--prompt-interactive", "[agys-profile=ghost]\ntask"}, "not found"},
		{"missing-value", []string{"--prompt-interactive"}, "needs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, diag := f.call(2, "", append([]string{"orca", "start"}, tc.args...)...)
			if out != "" {
				t.Fatalf("backend ran: %q", out)
			}
			if !strings.Contains(diag, tc.want) {
				t.Fatalf("diagnostic %q lacks %q", diag, tc.want)
			}
		})
	}
}

func TestOrcaStartExplicitProfileAndPrecedence(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	makeProfile(t, f, "kivo")
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)

	out, _ := orcaStartCall(t, f, "--profile", "work", "--prompt-interactive", "[agys-profile=kivo]\nwho wins")
	args, _ := outputSettings(t, out)
	if !strings.Contains(strings.Join(args, "\x00"), "--gemini_dir="+f.dir("kivo")) {
		t.Fatalf("directive should beat --profile: %q", args)
	}
	if strings.Contains(strings.Join(args, "\x00"), "--profile") {
		t.Fatalf("wrapper option leaked: %q", args)
	}
	out, _ = orcaStartCall(t, f, "--profile=work", "-p", "hello")
	args, _ = outputSettings(t, out)
	if !strings.Contains(strings.Join(args, "\x00"), "--gemini_dir="+f.dir("work")) || !strings.Contains(strings.Join(args, "\x00"), "-p\x00hello") {
		t.Fatalf("explicit profile or args wrong: %q", args)
	}
	// No prompt, no selection, no TTY: must fail instead of opening a menu.
	if _, diag := f.call(2, "", "orca", "start"); !strings.Contains(diag, "terminal") && !strings.Contains(diag, "profile") {
		t.Fatalf("noninteractive selection error: %q", diag)
	}
	// An explicit profile may carry a plain prompt with no directive.
	out, _ = orcaStartCall(t, f, "--profile", "work", "--prompt-interactive", "plain task")
	args, _ = outputSettings(t, out)
	if !strings.Contains(strings.Join(args, "\x00"), "--prompt-interactive\x00plain task") {
		t.Fatalf("plain prompt with explicit profile was changed: %q", args)
	}
}

func TestOrcaStartAutoRefreshesStaleHooks(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	makeProfile(t, f, "other")
	writePrivateFile(t, profileSettingsPath(f, "work"), `{"model":"mine","extra":"keep"}`)
	writePrivateFile(t, profileHooksPath(f, "work"), `{"user-hook":{"Stop":[{"type":"command","command":"my-hook"}]}}`)
	nulArgPrinter(f)
	if _, diag := f.call(2, "", "orca", "start", "--profile", "work"); !strings.Contains(diag, "not enabled") {
		t.Fatalf("uninitialized orca start: %q", diag)
	}
	doOrca(t, f, 0, "enable")
	writeOrcaSourceVariant(t, f, "updated")
	out, diag := orcaStartCall(t, f, "--profile", "work")
	if !strings.Contains(diag, "refreshed") || !strings.Contains(diag, "work") {
		t.Fatalf("auto refresh notice missing: %q", diag)
	}
	args, _ := outputSettings(t, out)
	if !strings.Contains(strings.Join(args, "\x00"), "--gemini_dir="+f.dir("work")) {
		t.Fatalf("stale hooks did not launch after refresh: %q", args)
	}
	work := readJSONTestFile(t, profileSettingsPath(f, "work"))
	if work["model"] != "mine" || work["extra"] != "keep" {
		t.Fatalf("auto refresh lost user settings: %v", work)
	}
	workHooks := readJSONTestFile(t, profileHooksPath(f, "work"))
	if _, ok := workHooks["user-hook"]; !ok {
		t.Fatalf("auto refresh lost user hook: %v", workHooks)
	}
	got := statusJSON(t, doOrca(t, f, 0, "status", "--json"))
	states := map[string]string{}
	for _, p := range got.Profiles {
		states[p.Name] = p.Hooks
	}
	if states["work"] != "current" || states["other"] != "stale" {
		t.Fatalf("auto refresh should only update the launched profile: %v", states)
	}
}

func TestOrcaStartStillRefusesMissingOrConflictingHooks(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "work")
		doOrca(t, f, 0, "enable")
		settingsOriginal := `{"model":"mine"}`
		hooksOriginal := `{"user-hook":{"Stop":[{"type":"command","command":"my-hook"}]}}`
		writePrivateFile(t, profileSettingsPath(f, "work"), settingsOriginal)
		writePrivateFile(t, profileHooksPath(f, "work"), hooksOriginal)
		out, diag := f.call(2, "", "orca", "start", "--profile", "work")
		if out != "" || !strings.Contains(diag, "missing") || !strings.Contains(diag, "sync") {
			t.Fatalf("missing hooks accepted: %q %q", out, diag)
		}
		settingsAfter, _ := os.ReadFile(profileSettingsPath(f, "work"))
		hooksAfter, _ := os.ReadFile(profileHooksPath(f, "work"))
		if string(settingsAfter) != settingsOriginal || string(hooksAfter) != hooksOriginal {
			t.Fatal("missing hooks were modified without an explicit sync")
		}
	})

	t.Run("conflict", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "work")
		doOrca(t, f, 0, "enable")
		settingsOriginal := `{"title":{"type":"command","command":"my-title"},"statusLine":{"type":"command","command":"my-status"}}`
		writePrivateFile(t, profileSettingsPath(f, "work"), settingsOriginal)
		out, diag := f.call(2, "", "orca", "start", "--profile", "work")
		if out != "" || !strings.Contains(diag, "conflict") || !strings.Contains(diag, "sync") {
			t.Fatalf("conflicting hooks accepted: %q %q", out, diag)
		}
		settingsAfter, _ := os.ReadFile(profileSettingsPath(f, "work"))
		if string(settingsAfter) != settingsOriginal {
			t.Fatal("conflicting hooks were overwritten")
		}
	})
}

func TestOrcaStartAutoRefreshRefusesActiveProfile(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	doOrca(t, f, 0, "enable")
	writeOrcaSourceVariant(t, f, "updated")
	lock, err := lockProfile(f.dir("work"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	out, diag := f.call(2, "", "orca", "start", "--profile", "work")
	if out != "" || !strings.Contains(diag, "in use") {
		t.Fatalf("auto refresh during active session: %q %q", out, diag)
	}
	got := statusJSON(t, doOrca(t, f, 0, "status", "--json"))
	if len(got.Profiles) != 1 || got.Profiles[0].Hooks != "stale" {
		t.Fatalf("active profile hooks should stay stale: %+v", got)
	}
}

func TestOrcaStartDoesNotRewriteProfileSettings(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "work")
	doOrca(t, f, 0, "enable")
	before, err := os.ReadFile(profileSettingsPath(f, "work"))
	if err != nil {
		t.Fatal(err)
	}
	nulArgPrinter(f)
	orcaStartCall(t, f, "--profile", "work")
	after, err := os.ReadFile(profileSettingsPath(f, "work"))
	if err != nil || string(before) != string(after) {
		t.Fatalf("orca start rewrote profile settings: %v %q", err, after)
	}
}

// Orca's version query reaches agy unchanged even with integration off and no
// profile; ACP (Chat/model discovery) is always rejected instead of being
// handed to agy or opening a profile picker.
func TestOrcaStartPassesVersionProbeAndRejectsACP(t *testing.T) {
	f := setup(t)
	script := "#!/bin/sh\nprintf '%s\\n' \"HOME=$HOME\" \"FORCE=${AGY_CLI_FORCE_FILE_TOKEN_STORAGE-unset}\" \"UPDATE=${AGY_CLI_DISABLE_AUTO_UPDATE-unset}\" \"GEMINI_HOME=${GEMINI_HOME-unset}\"\nprintf '%s\\0' \"$@\"\nexit 37\n"
	if err := os.WriteFile(filepath.Join(f.bin, "agy"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"--version"}
	cmd := f.command(append([]string{"orca", "start"}, args...)...)
	cmd.Env = append(cmd.Env, "GEMINI_HOME=/orca/gemini")
	var out, diag strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &diag
	_ = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 37 {
		t.Fatalf("version probe: exit %d, stderr %q", code, diag.String())
	}
	want := "HOME=" + f.home + "\nFORCE=false\nUPDATE=false\nGEMINI_HOME=/orca/gemini\n" + strings.Join(args, "\x00") + "\x00"
	if out.String() != want {
		t.Fatalf("agy saw %q, want %q", out.String(), want)
	}
	if _, err := os.Lstat(f.dir("")); !os.IsNotExist(err) {
		t.Fatalf("version probe created ~/.agys: %v", err)
	}

	acpArgs := []string{"acp", "--gemini-dir", "/orca/agy-discovery/run-1/agy-home", "--app-data-dir", "antigravity-cli"}
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
			f := setup(t)
			script := "#!/bin/sh\necho unexpected-agy-launch\nexit 37\n"
			if err := os.WriteFile(filepath.Join(f.bin, "agy"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			// enable's own command checks are not invoked by orca enable.
			writeOrcaSource(t, f)
			makeProfile(t, f, "work")
			if enabled {
				doOrca(t, f, 0, "enable")
			}
			out, diag := f.call(2, "", append([]string{"orca", "start"}, acpArgs...)...)
			if out != "" || !strings.Contains(diag, "ACP") || !strings.Contains(diag, "not supported") {
				t.Fatalf("acp was not rejected: %q %q", out, diag)
			}
		})
	}

	// Only the exact version probe passes through; launches still need a profile.
	for _, args := range [][]string{{"--version", "--debug"}, {"--prompt-interactive", "acp"}} {
		if out, diag := f.call(2, "", append([]string{"orca", "start"}, args...)...); out != "" || !strings.Contains(diag, "agys:") {
			t.Fatalf("%q passed through: %q %q", args, out, diag)
		}
	}
}
