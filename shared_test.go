package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func nulArgPrinter(f fixture) {
	f.backend("printf '%s\\0' \"$@\"\nexit 37")
}

func argPrinter(f fixture) {
	f.backend("printf '%s\\n' \"$@\"\nexit 37")
}

func makeProfile(t *testing.T, f fixture, name string) {
	t.Helper()
	if err := os.MkdirAll(f.dir(name), 0700); err != nil {
		t.Fatal(err)
	}
}

func writePrivateFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func outputSettings(t *testing.T, out string) ([]string, map[string]json.RawMessage) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	var args []string
	if strings.Contains(out, "\x00") {
		args = strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
		lines = args
	} else {
		for _, line := range lines {
			if line == "" {
				continue
			}
			args = append(args, line)
		}
	}
	if len(lines) < 1 || len(args) < 1 {
		t.Fatalf("no native arguments: %q", out)
	}
	var found []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--settings" {
			if i+1 >= len(args) {
				t.Fatalf("--settings without value: %q", args)
			}
			found = append(found, args[i+1])
			i++
		}
	}
	if len(found) != 1 {
		return args, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(found[0]), &m); err != nil {
		t.Fatalf("invalid --settings JSON %q: %v", found[0], err)
	}
	return args, m
}

func trustStrings(t *testing.T, m map[string]json.RawMessage) []string {
	t.Helper()
	raw, ok := m["trustedWorkspaces"]
	if !ok {
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("invalid trustedWorkspaces: %v", err)
	}
	return list
}

func TestLaunchAppliesSharedSettings(t *testing.T) {
	f := setup(t)
	argPrinter(f)
	makeProfile(t, f, "work")
	writePrivateFile(t, filepath.Join(f.dir("work"), dataDir, "settings.json"), `{"model":"profile-model","extra":"keep","trustedWorkspaces":["/profile/c","/shared/a"]}`)
	writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{
  "model": "shared-model",
  "showFeedbackSurvey": false,
  "toolPermission": "always-proceed",
  "trustedWorkspaces": ["/shared/a", "/shared/b"]
}`)
	before, err := os.ReadFile(filepath.Join(f.dir("work"), dataDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := f.call(37, "", "work", "-p", "hi")
	args, settings := outputSettings(t, out)
	if settings == nil {
		t.Fatalf("missing --settings in %q", out)
	}
	if !strings.Contains(strings.Join(args, " "), "--gemini_dir="+f.dir("work")) || !strings.Contains(strings.Join(args, " "), "-p hi") {
		t.Fatalf("native arguments not preserved: %q", args)
	}
	var model string
	if err := json.Unmarshal(settings["model"], &model); err != nil || model != "shared-model" {
		t.Fatalf("model = %q, err %v", model, err)
	}
	if string(settings["showFeedbackSurvey"]) != "false" || string(settings["toolPermission"]) != `"always-proceed"` {
		t.Fatalf("shared scalar values missing: %s", out)
	}
	if _, ok := settings["extra"]; ok {
		t.Fatal("profile-only setting was copied into the overlay")
	}
	wantTrust := []string{"/shared/a", "/shared/b", "/profile/c"}
	if got := trustStrings(t, settings); strings.Join(got, "\x00") != strings.Join(wantTrust, "\x00") {
		t.Fatalf("trustedWorkspaces = %q, want %q", got, wantTrust)
	}
	after, err := os.ReadFile(filepath.Join(f.dir("work"), dataDir, "settings.json"))
	if err != nil || string(after) != string(before) {
		t.Fatalf("profile settings changed: %v %q", err, after)
	}
}

func TestLaunchDoesNotUseDefaultAGYTrustUnlessOrca(t *testing.T) {
	f := setup(t)
	argPrinter(f)
	makeProfile(t, f, "work")
	writePrivateFile(t, filepath.Join(f.home, ".gemini", "antigravity-cli", "settings.json"), `{"trustedWorkspaces":["/default/only"]}`)
	writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{"trustedWorkspaces":["/shared/a"]}`)
	out, _ := f.call(37, "", "work")
	_, settings := outputSettings(t, out)
	if got := trustStrings(t, settings); strings.Join(got, "\x00") != "/shared/a" {
		t.Fatalf("normal launch included default trust: %q", got)
	}
}

func TestExplicitSettingsOverrideAndTrustUnion(t *testing.T) {
	f := setup(t)
	argPrinter(f)
	makeProfile(t, f, "work")
	writePrivateFile(t, filepath.Join(f.dir("work"), dataDir, "settings.json"), `{"trustedWorkspaces":["/profile/c"]}`)
	writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{"model":"shared-model","showFeedbackSurvey":false,"trustedWorkspaces":["/shared/a"]}`)
	out, _ := f.call(37, "", "work", "--settings", `{"model":"launch-model","showFeedbackSurvey":true,"trustedWorkspaces":["/launch/d","/shared/a"]}`)
	args, settings := outputSettings(t, out)
	if strings.Count(strings.Join(args, " "), "--settings") != 1 {
		t.Fatalf("expected one --settings argument: %q", args)
	}
	var model string
	if err := json.Unmarshal(settings["model"], &model); err != nil || model != "launch-model" {
		t.Fatalf("model = %q, err %v", model, err)
	}
	if string(settings["showFeedbackSurvey"]) != "true" {
		t.Fatalf("explicit setting did not win: %s", out)
	}
	want := "/shared/a\x00/profile/c\x00/launch/d"
	if got := strings.Join(trustStrings(t, settings), "\x00"); got != want {
		t.Fatalf("trust union = %q, want %q", got, want)
	}
}

func TestExplicitSettingsFileIsMerged(t *testing.T) {
	f := setup(t)
	argPrinter(f)
	makeProfile(t, f, "work")
	writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{"model":"shared-model"}`)
	extra := filepath.Join(f.home, "extra.json")
	writePrivateFile(t, extra, `{"showFeedbackSurvey":true}`)
	out, _ := f.call(37, "", "work", "--settings="+extra)
	_, settings := outputSettings(t, out)
	if string(settings["showFeedbackSurvey"]) != "true" || string(settings["model"]) != `"shared-model"` {
		t.Fatalf("settings merge = %s", out)
	}
}

func TestRejectUnsafeSharedSettings(t *testing.T) {
	for _, tc := range []struct {
		name string
		prep func(*testing.T, fixture)
	}{
		{"invalid-json", func(t *testing.T, f fixture) {
			writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{`)
		}},
		{"unknown-key", func(t *testing.T, f fixture) {
			writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{"hooks":{}}`)
		}},
		{"bad-trust-type", func(t *testing.T, f fixture) {
			writePrivateFile(t, filepath.Join(f.dir("_shared"), "settings.json"), `{"trustedWorkspaces":"/tmp"}`)
		}},
		{"symlink", func(t *testing.T, f fixture) {
			other := filepath.Join(f.home, "other.json")
			writePrivateFile(t, other, `{"model":"x"}`)
			if err := os.MkdirAll(f.dir("_shared"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(other, filepath.Join(f.dir("_shared"), "settings.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"broad-mode", func(t *testing.T, f fixture) {
			path := filepath.Join(f.dir("_shared"), "settings.json")
			writePrivateFile(t, path, `{"model":"x"}`)
			if err := os.Chmod(path, 0644); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			argPrinter(f)
			makeProfile(t, f, "work")
			tc.prep(t, f)
			if out, diag := f.call(2, "", "work"); !strings.Contains(diag, "agys") || out != "" {
				t.Fatalf("unsafe shared settings accepted: %q %q", out, diag)
			}
		})
	}
}
