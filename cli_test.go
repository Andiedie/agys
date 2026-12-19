package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Launch the entry point in a separate process: it must exec, not return.
func TestMain(m *testing.M) {
	if os.Getenv("AGYS_TEST_CLI") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type fixture struct {
	t                  *testing.T
	home, bin, project string
}

func setup(t *testing.T) fixture {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(dir, "test home")
	f := fixture{t, home, filepath.Join(home, "bin"), filepath.Join(home, "project")}
	for _, d := range []string{f.bin, f.project} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	f.backend(`printf '%s\n' "$HOME" "$PWD" "$AGY_CLI_DISABLE_AUTO_UPDATE" "$AGY_CLI_FORCE_FILE_TOKEN_STORAGE" "$@"
cat
printf '%s\n' diagnostics >&2
exit 37`)
	return f
}

func (f fixture) backend(body string) {
	f.t.Helper()
	s := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo \"${TEST_VERSION:-1.6.0}\"; exit; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(f.bin, "agy"), []byte(s), 0700); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) command(args ...string) *exec.Cmd {
	f.t.Helper()
	self, err := os.Executable()
	if err != nil {
		f.t.Fatal(err)
	}
	c := exec.Command(self, args...)
	c.Dir = f.project
	c.Env = []string{"AGYS_TEST_CLI=1", "GORACE=atexit_sleep_ms=0", "HOME=" + f.home, "PATH=" + f.bin + ":/bin:/usr/bin", "TMPDIR=" + f.home, "AGY_CLI_DISABLE_AUTO_UPDATE=false", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=false"}
	return c
}

func (f fixture) call(want int, input string, args ...string) (string, string) {
	f.t.Helper()
	cmd := f.command(args...)
	cmd.Stdin = strings.NewReader(input)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
		f.t.Fatalf("%q expected %d, got %v: %q %q", args, want, err, out.String(), stderr.String())
	}
	return out.String(), stderr.String()
}

func (f fixture) dir(name string) string { return filepath.Join(f.home, ".agys", name) }

func TestLaunch(t *testing.T) {
	f := setup(t)
	if err := os.MkdirAll(f.dir("work"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"work"}, {"--profile", "work", "--"}, {"--profile=work"}} {
		out, diag := f.call(37, "line 1\n", append(args, "-p", "literal $HOME; *.go", "--model", "model name")...)
		want := strings.Join([]string{f.home, f.project, "true", "true", "--gemini_dir=" + f.dir("work"), "--no-server", "-p", "literal $HOME; *.go", "--model", "model name", "line 1", ""}, "\n")
		if out != want || diag != "diagnostics\n" {
			t.Fatalf("got %q %q", out, diag)
		}
	}
	for _, d := range []string{f.dir(""), f.dir("work"), filepath.Join(f.dir("work"), "antigravity-cli")} {
		if st, err := os.Stat(d); err != nil || st.Mode().Perm() != 0700 {
			t.Fatalf("permissions %s: %v %v", d, st, err)
		}
	}
}

func TestAddAndList(t *testing.T) {
	f := setup(t)
	if out, _ := f.call(0, "", "ls"); !strings.Contains(out, "agys add") {
		t.Fatal(out)
	}
	for _, name := range []string{"work", "alpha", "ls"} {
		out, _ := f.call(37, "", "add", name, "--no-browser")
		if !strings.HasSuffix(out, "login\n--no-browser\n") {
			t.Fatal(out)
		}
		f.call(2, "", "add", name)
	}
	token := filepath.Join(f.dir("work"), "antigravity-cli", "antigravity-oauth-token")
	if err := os.WriteFile(token, []byte("PRIVATE_MARKER"), 0600); err != nil {
		t.Fatal(err)
	}
	f.call(37, "", "--profile", "ls", "models")
	if err := os.Remove(filepath.Join(f.bin, "agy")); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"ls", "list"} {
		out, _ := f.call(0, "", sub)
		if got := strings.Join(strings.Fields(out), " "); got != "PROFILE CREDENTIALS alpha missing ls missing work saved" {
			t.Fatal(got)
		}
	}
	f.call(0, "", "--help")
	f.call(0, "", "--version")
}

func TestBadNames(t *testing.T) {
	f := setup(t)
	for _, name := range []string{"", ".", "..", "Work", "a.b", "/etc", "work/test", "-a", strings.Repeat("a", 65), "a\n"} {
		f.call(2, "", "add", name)
		f.call(2, "", "--profile", name)
		f.call(2, "", "rm", name)
	}
	f.call(2, "", "missing")
	f.call(2, "", "--profile")
	f.call(2, "", "ls", "oops")
	if _, err := os.Lstat(f.dir("missing")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestRemove(t *testing.T) {
	f := setup(t)
	f.call(37, "", "add", "work")
	outside := filepath.Join(f.home, "host")
	if err := os.WriteFile(outside, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.dir("work"), "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.home, filepath.Join(f.dir("work"), "hosthome")); err != nil {
		t.Fatal(err)
	}
	f.call(2, "yes\n", "rm", "work")
	f.call(2, "work", "rm", "work")
	f.call(0, "work\n", "rm", "work")
	if b, err := os.ReadFile(outside); err != nil || string(b) != "keep" {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.dir("work")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestConcurrentSessions(t *testing.T) {
	f := setup(t)
	f.call(37, "", "add", "work")
	f.call(37, "", "add", "other")
	f.backend(`printf '%s %s\n' "$$" "$1"; read -r answer`)
	var running []*exec.Cmd
	var inputs []io.WriteCloser
	for _, name := range []string{"work", "work", "other"} {
		c := f.command(name)
		w, err := c.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if c.ProcessState == nil {
				c.Process.Kill()
				c.Wait()
			}
		})
		s, err := bufio.NewReader(r).ReadString('\n')
		if err != nil || s != fmt.Sprintf("%d --gemini_dir=%s\n", c.Process.Pid, f.dir(name)) {
			t.Fatalf("launch %q: %v", s, err)
		}
		running = append(running, c)
		inputs = append(inputs, w)
	}
	f.call(0, "", "ls")
	for i, name := range []string{"work", "work", "other"} {
		if _, s := f.call(2, name+"\n", "rm", name); !strings.Contains(s, "in use") {
			t.Fatal(s)
		}
		if i == 0 {
			running[i].Process.Kill()
			running[i].Wait()
		} else {
			fmt.Fprintln(inputs[i], "done")
			if err := running[i].Wait(); err != nil {
				t.Fatal(err)
			}
		}
		inputs[i].Close()
		if i > 0 {
			f.call(0, name+"\n", "rm", name)
		}
	}
}

func TestUnsafePaths(t *testing.T) {
	for _, part := range []string{"root", "profile", "data", "credential", "hardlink"} {
		t.Run(part, func(t *testing.T) {
			f := setup(t)
			host := filepath.Join(f.home, "host")
			dest := map[string]string{"root": f.dir(""), "profile": f.dir("work"), "data": filepath.Join(f.dir("work"), "antigravity-cli"), "credential": filepath.Join(f.dir("work"), "antigravity-cli", "antigravity-oauth-token"), "hardlink": filepath.Join(f.dir("work"), "antigravity-cli", "antigravity-oauth-token")}[part]
			if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
				t.Fatal(err)
			}
			var err error
			if part == "credential" || part == "hardlink" {
				err = os.WriteFile(host, []byte("keep"), 0644)
			} else {
				err = os.Mkdir(host, 0755)
			}
			if err != nil {
				t.Fatal(err)
			}
			before, _ := os.Stat(host)
			if part == "hardlink" {
				err = os.Link(host, dest)
			} else {
				err = os.Symlink(host, dest)
			}
			if err != nil {
				t.Fatal(err)
			}
			f.call(2, "", "work", "login")
			if part == "root" || part == "profile" {
				f.call(2, "work\n", "rm", "work")
			}
			if st, err := os.Stat(host); err != nil || st.Mode() != before.Mode() {
				t.Fatal("host changed")
			}
		})
	}
}

func TestTightenCredentials(t *testing.T) {
	f := setup(t)
	f.call(37, "", "add", "work")
	token := filepath.Join(f.dir("work"), "antigravity-cli", "antigravity-oauth-token")
	if err := os.WriteFile(token, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(token, 0644); err != nil {
		t.Fatal(err)
	}
	f.call(37, "", "work", "models")
	if st, err := os.Stat(token); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("unsafe mode")
	}
}

func TestIsolationGuards(t *testing.T) {
	f := setup(t)
	f.call(37, "", "add", "work")
	for _, args := range [][]string{{"--gemini_dir=/elsewhere"}, {"--", "-gemini_dir", "/elsewhere"}, {"--app-data-dir", "/elsewhere"}, {"--server"}, {"--no-server=false"}, {"--mode", "auto", "server", "start"}, {"acp", "--stdio"}, {"--model=m", "update"}, {"remote-control", "start"}, {"install"}, {"--hub"}, {"--hub-port=4401"}, {"--hub-port", "4401"}, {"-p", "--server"}, {"--cli_dir_name=bad"}, {"--", "--", "update"}} {
		f.call(2, "", append([]string{"work"}, args...)...)
	}
	for _, args := range [][]string{{"-p", "update"}, {"--prompt=--server"}, {"-p", "server"}, {"-c"}, {"--model", "model name", "-p", "install"}, {"usage"}, {"login", "--status"}, {"logout"}} {
		f.call(37, "", append([]string{"work"}, args...)...)
	}
}

func TestClientVersions(t *testing.T) {
	f := setup(t)
	f.call(37, "", "add", "work")
	for _, tc := range []struct {
		version  string
		noServer bool
	}{
		{"1.5.32", false},
		{"1.6.0", true},
		{"1.6.1", true},
		{"2.0.0", true},
	} {
		c := f.command("work")
		c.Env = append(c.Env, "TEST_VERSION="+tc.version)
		out, err := c.CombinedOutput()
		if err == nil || c.ProcessState.ExitCode() != 37 {
			t.Fatalf("version %q rejected: %v: %q", tc.version, err, out)
		}
		if !bytes.Contains(out, []byte("--gemini_dir="+f.dir("work")+"\n")) {
			t.Fatalf("version %q did not get its profile directory: %q", tc.version, out)
		}
		if got := bytes.Contains(out, []byte("--no-server")); got != tc.noServer {
			t.Fatalf("version %q: --no-server = %v, want %v: %q", tc.version, got, tc.noServer, out)
		}
	}
	c := f.command("work")
	c.Env = append(c.Env, "AGY_ADC_AUTH=true")
	if out, err := c.CombinedOutput(); err == nil || !bytes.Contains(out, []byte("AGY_ADC_AUTH")) {
		t.Fatal(string(out))
	}
}

func TestDoctor(t *testing.T) {
	f := setup(t)
	f.backend(`if [ "$1" = "--gemini_dir=$HOME/profile" ] && [ "$2" = "--no-server" ] && [ "$3" = login ] && [ "$4" = --status ] && [ -f "$HOME/profile/antigravity-cli/antigravity-oauth-token" ]; then
 echo 'Error: failed to load saved credentials: failed to unmarshal token: unexpected end of JSON input' >&2; exit 1
fi
exit 7`)
	if out, _ := f.call(0, "", "doctor"); !strings.Contains(out, "1.6.0") || !strings.Contains(out, "read path: OK") {
		t.Fatal(out)
	}
	if _, err := os.Lstat(f.dir("")); !os.IsNotExist(err) {
		t.Fatal("doctor created profile storage")
	}
	f.backend(`echo 'private data'; exit 1`)
	if out, s := f.call(2, "", "doctor"); strings.Contains(out+s, "private data") {
		t.Fatal("exposed output")
	}
}

func TestNoTerminal(t *testing.T) {
	f := setup(t)
	if _, s := f.call(2, "work\n"); !strings.Contains(s, "--profile") {
		t.Fatal(s)
	}
}

func TestProfileMetadata(t *testing.T) {
	f := setup(t)
	f.call(37, "", "add", "work")
	token := filepath.Join(f.dir("work"), "antigravity-cli", "antigravity-oauth-token-unified")
	if err := os.Symlink(f.project, token); err != nil {
		t.Fatal(err)
	}
	if out, _ := f.call(0, "", "ls"); !strings.Contains(out, "unsafe") {
		t.Fatal(out)
	}
	f.call(2, "", "work")
}

func TestWorkSpelling(t *testing.T) {
	f := setup(t)
	if err := os.MkdirAll(f.dir("Work"), 0700); err != nil {
		t.Fatal(err)
	}
	f.call(2, "work\n", "rm", "work")
	if _, err := os.Stat(f.dir("Work")); err != nil {
		t.Fatal(err)
	}
}

func TestGitAndSSHEnvironment(t *testing.T) {
	f := setup(t)
	f.call(37, "", "add", "work")
	f.backend(`set -eu
[ -z "${GEMINI_HOME-}" ]
[ "$SSH_AUTH_SOCK" = "$HOME/agent.sock" ]
[ "$PWD" = "$HOME/project" ]
git init -q
git status --porcelain
git config --global user.name
printf '%s\n' "$SSH_AUTH_SOCK"`)
	if err := os.WriteFile(filepath.Join(f.home, ".gitconfig"), []byte("[user]\n  name = local-fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := f.command("work")
	c.Env = append(c.Env, "GEMINI_HOME=/ignore", "SSH_AUTH_SOCK="+filepath.Join(f.home, "agent.sock"))
	if out, err := c.CombinedOutput(); err != nil || string(out) != "local-fixture\n"+filepath.Join(f.home, "agent.sock")+"\n" {
		t.Fatalf("toolchain: %s %v", out, err)
	}
}
func TestRejectAmbiguousHome(t *testing.T) {
	f := setup(t)
	one, two := filepath.Join(f.home, "one"), filepath.Join(f.home, "two")
	for _, tree := range []string{one, two} {
		if err := os.MkdirAll(filepath.Join(tree, "me", ".agys", "work"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(two, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(two, "sub"), filepath.Join(one, "link")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"rm", "work"}, {"work"}, {"add", "other"}} {
		c := f.command(args...)
		c.Env = append(c.Env, "HOME="+one+"/link/../me")
		c.Stdin = strings.NewReader("work\n")
		if out, err := c.CombinedOutput(); err == nil || !bytes.Contains(out, []byte("HOME")) {
			t.Errorf("accepted ambiguous home: %v %s", err, out)
		}
	}
	for _, tree := range []string{one, two} {
		if _, err := os.Stat(filepath.Join(tree, "me", ".agys", "work")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(tree, "me", ".agys", "other")); !os.IsNotExist(err) {
			t.Fatal("unwanted creation")
		}
	}
}
func TestDoctorRelativeTemp(t *testing.T) {
	f := setup(t)
	f.backend(`case "$HOME" in /*) ;; *) exit 4 ;; esac
[ -f "$HOME/profile/antigravity-cli/antigravity-oauth-token" ] || exit 5
echo 'failed to unmarshal token: unexpected end of JSON input' >&2; exit 1`)
	c := f.command("doctor")
	c.Env = append(c.Env, "TMPDIR=.")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("doctor: %s %v", out, err)
	}
}
func TestListJSON(t *testing.T) {
	f := setup(t)
	if err := os.Remove(filepath.Join(f.bin, "agy")); err != nil {
		t.Fatal(err)
	}
	out, diag := f.call(0, "", "ls", "--json")
	if out != "{\"schemaVersion\":1,\"profiles\":[]}\n" || diag != "" {
		t.Fatalf("empty: %q %q", out, diag)
	}
	for _, name := range []string{"work", "blank", "empty", "danger"} {
		d := filepath.Join(f.dir(name), dataDir)
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(d, tokenName)
		switch name {
		case "work":
			if err := os.WriteFile(path+"-unified", []byte("not-for-output"), 0600); err != nil {
				t.Fatal(err)
			}
		case "empty":
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
		case "danger":
			if err := os.Symlink("not-here", path); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, alias := range []string{"ls", "list"} {
		out, diag = f.call(0, "", alias, "--json")
		want := `{"schemaVersion":1,"profiles":[{"name":"blank","credentialState":"missing"},{"name":"danger","credentialState":"unsafe"},{"name":"empty","credentialState":"empty"},{"name":"work","credentialState":"saved"}]}`
		if strings.TrimSpace(out) != want || diag != "" {
			t.Fatalf("got %q stderr=%q", out, diag)
		}
		bad, _ := f.call(2, "", alias, "--json", "unexpected")
		if bad != "" {
			t.Fatal(bad)
		}
	}
}
