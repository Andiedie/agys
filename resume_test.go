package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const sampleID = "a456c8d9-67a9-4af8-ad29-9f9c2009d0f6"
const dbName = "conversations/" + sampleID + ".db"
const annotation = "annotations/" + sampleID + ".pbtxt"
const attachment = "brain/" + sampleID + "/.system_generated/logs/turn"

func (f fixture) path(name, file string) string { return filepath.Join(f.dir(name), dataDir, file) }
func writeSample(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
func assertSample(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s: %v, got %q, want %q", path, err, data, want)
	}
}
func sample(t *testing.T) fixture {
	f := setup(t)
	for _, name := range []string{"one", "two"} {
		writeSample(t, f.path(name, "settings.json"), name)
	}
	writeSample(t, f.path("one", dbName), testDB("first"))
	return f
}

// A page-sized fixture with a SQLite header. Native integration uses agy's
// actual database, including its step and summary tables.
func testDB(label string) string {
	page := make([]byte, 4096)
	copy(page, "SQLite format 3\x00")
	page[16], page[31] = 16, 1
	copy(page[100:], label)
	return string(page)
}

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s absent, got %v", path, err)
	}
}

func TestResumeRoundTrip(t *testing.T) {
	f := sample(t)
	writeSample(t, f.path("one", attachment), "a")
	writeSample(t, f.path("one", annotation), "title")
	private := []string{"conversation_summaries.db", "conversations/other.db", tokenName, "trusted_workspaces.json", "settings.json"}
	for _, p := range private {
		for _, name := range []string{"one", "two"} {
			writeSample(t, f.path(name, p), name)
		}
	}
	for _, hop := range []struct {
		from, to string
		args     []string
	}{
		{"one", "two", []string{"two", "--conversation=" + sampleID}},
		{"two", "two", []string{"--profile", "two", "--", "--resume", sampleID}},
		{"two", "one", []string{"one", "-r", sampleID}},
		{"one", "two", []string{"--profile=two", "--conversation", sampleID}},
	} {
		paths := []string{dbName, annotation, attachment}
		before := map[string]os.FileInfo{}
		for _, p := range paths {
			st, err := os.Lstat(f.path(hop.from, p))
			if err != nil {
				t.Fatal(err)
			}
			before[p] = st
		}
		f.call(37, "", hop.args...)
		for _, p := range paths {
			if hop.to != hop.from {
				absent(t, f.path(hop.from, p))
			}
			st, err := os.Lstat(f.path(hop.to, p))
			if err != nil || !os.SameFile(before[p], st) {
				t.Fatalf("%s should have moved intact: %v", p, err)
			}
		}
		if hop.from != hop.to {
			absent(t, f.path(hop.from, "brain/"+sampleID))
		}
		for _, p := range private {
			for _, name := range []string{"one", "two"} {
				assertSample(t, f.path(name, p), name)
			}
		}
		writeSample(t, f.path(hop.to, dbName), testDB(hop.to))
	}
	absent(t, filepath.Join(f.dir(".resume"), sampleID, "state.json"))
	assertSample(t, f.path("two", dbName), testDB("two"))
}

func TestDuplicateID(t *testing.T) {
	f := sample(t)
	writeSample(t, f.path("two", dbName), testDB("duplicate"))
	writeSample(t, f.path("two", annotation), "local-only")
	writeSample(t, f.path("one", attachment), "other")
	_, diag := f.call(2, "", "two", "-r", sampleID)
	if !strings.Contains(diag, "--force") || !strings.Contains(diag, "one") || !strings.Contains(diag, "two") {
		t.Fatal(diag)
	}
	assertSample(t, f.path("two", dbName), testDB("duplicate"))
	assertSample(t, f.path("one", dbName), testDB("first"))
	out, _ := f.call(37, "", "two", "--force", "--resume="+sampleID, "-p", "next")
	if strings.Contains(out, "--force") || !strings.Contains(out, "--resume="+sampleID+"\n-p\nnext") {
		t.Fatal(out)
	}
	assertSample(t, f.path("two", dbName), testDB("first"))
	assertSample(t, f.path("two", attachment), "other")
	absent(t, f.path("two", annotation))
	absent(t, f.path("one", dbName))
	absent(t, f.path("one", attachment))
	f.call(37, "", "two", "-r", sampleID, "--force")
	assertSample(t, f.path("two", dbName), testDB("first"))
}

func TestAmbiguousSources(t *testing.T) {
	f := sample(t)
	writeSample(t, f.path("three", dbName), testDB("first"))
	for _, local := range []bool{false, true} {
		if local {
			writeSample(t, f.path("two", dbName), testDB("mine"))
		}
		f.call(2, "", "two", "-r", sampleID, "--force")
		f.call(2, "", "two", "-r", sampleID)
		for _, n := range []string{"one", "three"} {
			assertSample(t, f.path(n, dbName), testDB("first"))
		}
		if local {
			assertSample(t, f.path("two", dbName), testDB("mine"))
		} else {
			absent(t, f.path("two", dbName))
		}
	}
}

func TestResumeArgs(t *testing.T) {
	f := sample(t)
	for _, args := range [][]string{{"-c"}, {"-p", "-r"}, {"--model", "--force"}, {"--prompt=--resume=" + sampleID}, {"--settings", "--conversation=" + sampleID}, {"--help", "-r", sampleID}, {"--remote-agent", "-r", sampleID}, {"conversations", "clean", "--force"}, {"--", "--", "-r", sampleID}} {
		out, _ := f.call(37, "", append([]string{"two"}, args...)...)
		if !strings.Contains(out, args[len(args)-1]+"\n") {
			t.Fatal(out)
		}
	}
	if _, err := os.Stat(f.dir(".resume")); !os.IsNotExist(err) {
		t.Fatal("non-resume command created metadata")
	}
	for _, args := range [][]string{{"--force"}, {"-r"}, {"-r", "../outside"}, {"--conversation="}, {"-r", sampleID, "--resume", sampleID}, {"-c", "-r", sampleID}, {"-r", sampleID, "--force", "--force"}, {"-r", sampleID, "--force=true"}, {"-r", sampleID, "--not-an-agy-flag", "--force"}, {"-r", sampleID, "--model"}, {"-r", sampleID, "-p", "--server"}, {"-r", "00112233-4455-6677-8899-aabbccddeeff"}} {
		f.call(2, "", append([]string{"two"}, args...)...)
		if _, err := os.Stat(f.path("two", dbName)); !os.IsNotExist(err) {
			t.Fatal("invalid request moved data", args)
		}
	}
	out, _ := f.call(37, "", "two", "--model", "test", "-r="+sampleID, "-p", "--force")
	if !strings.Contains(out, "-p\n--force\n") {
		t.Fatal(out)
	}
}

func TestResumeBusy(t *testing.T) {
	for _, name := range []string{"one", "two"} {
		for _, kind := range []string{"flock", "fcntl"} {
			t.Run(name+"-"+kind, func(t *testing.T) {
				f := sample(t)
				path := f.path(name, "presence/"+sampleID+".lock")
				writeSample(t, path, "")
				lock, err := os.OpenFile(path, os.O_RDWR, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer lock.Close()
				if kind == "flock" {
					err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
				} else {
					err = unix.FcntlFlock(lock.Fd(), unix.F_SETLK, &unix.Flock_t{Type: unix.F_WRLCK})
				}
				if err != nil {
					t.Fatal(err)
				}
				_, diag := f.call(2, "", "two", "-r", sampleID, "--force")
				if !strings.Contains(diag, "in use") {
					t.Fatal(diag)
				}
				if _, err = os.Stat(f.path("two", dbName)); !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if err = lock.Close(); err != nil {
					t.Fatal(err)
				}
				f.call(37, "", "two", "-r", sampleID)
			})
		}
	}
}

func TestResumeLockLifetime(t *testing.T) {
	f := sample(t)
	f.backend(`printf 'ready\n'; read -r answer`)
	c := f.command("two", "-r", sampleID)
	pipe, err := c.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		pipe.Close()
		if c.ProcessState == nil {
			c.Process.Kill()
			c.Wait()
		}
	}()
	if s, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || s != "ready\n" {
		t.Fatal(s, err)
	}
	f.call(2, "", "one", "-r", sampleID, "--force")
	f.call(2, "two\n", "rm", "two")
	other := "00112233-4455-6677-8899-aabbccddeeff"
	writeSample(t, f.path("one", "conversations/"+other+".db"), testDB("another"))
	f.call(0, "done\n", "two", "-r", other)
	if _, err = pipe.Write([]byte("done\n")); err != nil {
		t.Fatal(err)
	}
	if err = c.Wait(); err != nil {
		t.Fatal(err)
	}
	f.call(0, "done\n", "one", "-r", sampleID)
}

func TestResumeRefusals(t *testing.T) {
	for _, kind := range []string{"-wal", "-shm", "-journal", "orphan", "truncated", "symlink", "hardlink", "target", "presence", "parent", "fifo", "pending", "unsafeLock"} {
		t.Run(kind, func(t *testing.T) {
			f := sample(t)
			outside := filepath.Join(f.home, "outside")
			writeSample(t, outside, "private")
			dir := filepath.Join(f.dir(".resume"), sampleID)
			link := func(path string, hard bool) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				fn := os.Symlink
				if hard {
					fn = os.Link
				}
				if err := fn(outside, path); err != nil {
					t.Fatal(err)
				}
			}
			switch kind {
			case "-wal", "-shm", "-journal":
				writeSample(t, f.path("one", dbName+kind), "")
			case "orphan":
				writeSample(t, f.path("two", attachment), "orphan")
			case "truncated":
				writeSample(t, f.path("one", dbName), "SQLite format 3\x00")
			case "symlink", "hardlink":
				link(f.path("one", attachment), kind == "hardlink")
			case "target":
				link(f.path("two", dbName), false)
			case "presence":
				link(f.path("two", "presence/"+sampleID+".lock"), false)
			case "parent":
				link(f.path("two", "brain"), false)
			case "fifo":
				if err := os.Mkdir(f.path("one", "annotations"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := unix.Mkfifo(f.path("one", annotation), 0600); err != nil {
					t.Fatal(err)
				}
			case "unsafeLock":
				link(dir, false)
			case "pending":
				writeSample(t, dir+"/pending/old", "keep")

			}
			f.call(2, "", "two", "-r", sampleID, "--force")
			assertSample(t, outside, "private")
			if kind == "pending" {
				assertSample(t, dir+"/pending/old", "keep")
			}
			if kind != "target" {
				if _, err := os.Lstat(f.path("two", dbName)); !os.IsNotExist(err) {
					t.Fatal("unexpected move")
				}
			}
		})
	}
}

func TestMoveRollback(t *testing.T) {
	f := sample(t)
	root, err := os.OpenRoot(f.dir(""))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, n := range []string{"one", "two"} {
		writeSample(t, f.path(n, attachment), n)
		writeSample(t, f.path(n, annotation), n)
		writeSample(t, f.path(n, dbName), testDB(n))
	}
	req := resumeRequest{id: sampleID}
	var moves []relocation
	for _, name := range []string{"two", "one"} {
		dir := name + "/" + dataDir
		parts, err := req.inspect(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range parts {
			to := "pending/" + filepath.Base(p.relative)
			if name == "one" {
				to = "two/" + dataDir + "/" + p.relative
			}
			moves = append(moves, relocation{dir + "/" + p.relative, to, p.info})
		}
	}
	// The final move collides with a new file. Neither it nor the original
	// destination parked during a forced transfer may be overwritten.
	writeSample(t, f.dir("unexpected"), "keep")
	moves[len(moves)-1].to = "unexpected"
	if err = relocate(root, "pending", moves); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected a collision, got %v", err)
	}
	for _, n := range []string{"one", "two"} {
		assertSample(t, f.path(n, dbName), testDB(n))
		assertSample(t, f.path(n, attachment), n)
		assertSample(t, f.path(n, annotation), n)
	}
	assertSample(t, f.dir("unexpected"), "keep")
	absent(t, f.dir("pending"))
}

func TestMoveRejectsLateChange(t *testing.T) {
	f := sample(t)
	root, err := os.OpenRoot(f.dir(""))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	data := "one/" + dataDir
	parts, err := (resumeRequest{id: sampleID}).inspect(root, data)
	if err != nil {
		t.Fatal(err)
	}
	writeSample(t, f.path("one", dbName), testDB("changed before rename"))
	changed := parts[0].info.ModTime().Add(time.Second)
	if err = os.Chtimes(f.path("one", dbName), changed, changed); err != nil {
		t.Fatal(err)
	}
	if err = relocate(root, "pending", []relocation{{data + "/" + dbName, "new.db", parts[0].info}}); err == nil {
		t.Fatal("moved modified database")
	}
	assertSample(t, f.path("one", dbName), testDB("changed before rename"))
	absent(t, f.dir("new.db"))
}
func TestLateJournal(t *testing.T) {
	f := sample(t)
	root, err := os.OpenRoot(f.dir(""))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	dir := "one/" + dataDir
	st, err := root.Lstat(dir + "/" + dbName)
	if err != nil {
		t.Fatal(err)
	}
	writeSample(t, f.path("one", dbName+"-wal"), "pending")
	if err = relocate(root, "pending", []relocation{{dir + "/" + dbName, "moved.db", st}}); err == nil {
		t.Fatal("moved with new WAL")
	}
	assertSample(t, f.path("one", dbName), testDB("first"))
	absent(t, f.dir("moved.db"))
}

func TestResumeOptionSpelling(t *testing.T) {
	for _, bad := range []string{"---r", "---conversation", "--r", "-resume", "-conversation"} {
		req, _, err := parseLaunch([]string{bad, sampleID})
		if err == nil && req.id != "" {
			t.Fatalf("unexpected move with %s", bad)
		}
	}
}

func TestResumeHelp(t *testing.T) {
	f := setup(t)
	out, _ := f.call(0, "", "--help")
	for _, opt := range []string{"-r", "--conversation", "--resume", "--force", "move"} {
		if !strings.Contains(out, opt) {
			t.Fatal(opt)
		}
	}
}

// Measure the ID lookup, locks, validation and moves without starting agy.
func BenchmarkMove(b *testing.B) {
	for _, size := range []int64{1, 128} {
		b.Run(fmt.Sprintf("%dMiB", size), func(b *testing.B) {
			home := b.TempDir()
			for _, name := range []string{"one", "two"} {
				if err := os.MkdirAll(filepath.Join(home, name, dataDir, "conversations"), 0700); err != nil {
					b.Fatal(err)
				}
			}
			src := filepath.Join(home, "one", dataDir)
			path := filepath.Join(src, dbName)
			if err := os.WriteFile(path, []byte(testDB("bench")), 0600); err != nil {
				b.Fatal(err)
			}
			if err := os.Truncate(path, size<<20); err != nil {
				b.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(filepath.Join(src, attachment)), 0700); err != nil {
				b.Fatal(err)
			}
			for i := 0; i < 18; i++ {
				if err := os.WriteFile(filepath.Join(src, attachment)+fmt.Sprint(i), make([]byte, 17326), 0600); err != nil {
					b.Fatal(err)
				}
			}
			if err := os.Mkdir(filepath.Join(src, "annotations"), 0700); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, annotation), make([]byte, 113), 0600); err != nil {
				b.Fatal(err)
			}
			req := resumeRequest{id: sampleID}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				base, err := privateDir(home, false)
				if err != nil {
					b.Fatal(err)
				}
				lock, err := req.prepare(base, []string{"two", "one"}[i%2])
				base.Close()
				if err != nil {
					b.Fatal(err)
				}
				lock.Close()
			}
		})
	}
}
