package main

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const suffixModel = "gemini-4-neon-xhigh"

func modelFixture(t *testing.T) fixture {
	t.Helper()
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "andie")
	makeProfile(t, f, "kivo")
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)
	return f
}

// startArgs runs agys orca start and returns agy's arguments as NUL-joined text.
func startArgs(t *testing.T, f fixture, args ...string) string {
	t.Helper()
	out, diag := orcaStartCall(t, f, args...)
	if diag != "" {
		t.Fatalf("stderr: %q", diag)
	}
	got, _ := outputSettings(t, out)
	return "\x00" + strings.Join(got, "\x00") + "\x00"
}

func wantProfile(t *testing.T, f fixture, args, name string) {
	t.Helper()
	if !strings.Contains(args, "\x00--gemini_dir="+f.dir(name)+"\x00") {
		t.Fatalf("want profile %s: %q", name, args)
	}
}

func wantConversation(t *testing.T, args, id string) {
	t.Helper()
	if id == "" {
		if strings.Contains(args, "--conversation") {
			t.Fatalf("unexpected conversation: %q", args)
		}
		return
	}
	if strings.Count(args, "--conversation") != 1 || !strings.Contains(args, id) {
		t.Fatalf("want conversation %s: %q", id, args)
	}
}

func conversationFile(id string) string { return "conversations/" + id + ".db" }

func TestOrcaStartModelSelectsProfile(t *testing.T) {
	f := modelFixture(t)
	for _, args := range [][]string{
		{"--model", suffixModel + "@kivo"},
		{"--model=" + suffixModel + "@kivo"},
		{"--profile", "andie", "--model", suffixModel + "@kivo"},
		{"--model", suffixModel + "@kivo", "--prompt-interactive", "plain task"},
		{"--model", suffixModel + "@kivo", "--prompt-interactive", "[agys-profile=kivo]\nplain task"},
	} {
		got := startArgs(t, f, args...)
		wantProfile(t, f, got, "kivo")
		wantConversation(t, got, "")
		if strings.Contains(got, "@") {
			t.Fatalf("%q: suffix reached agy: %q", args, got)
		}
		if !strings.Contains(got, "\x00--model\x00"+suffixModel+"\x00") && !strings.Contains(got, "\x00--model="+suffixModel+"\x00") {
			t.Fatalf("%q: model lost: %q", args, got)
		}
	}
}

func TestOrcaStartModelSuffixRefusals(t *testing.T) {
	f := modelFixture(t)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"empty-profile", []string{"--model", suffixModel + "@"}, "invalid model"},
		{"empty-model", []string{"--model", "@kivo"}, "invalid model"},
		{"bad-name", []string{"--model", suffixModel + "@Kivo"}, "invalid model"},
		{"bad-action", []string{"--model", suffixModel + "@kivo:resume=andie"}, "invalid model"},
		{"empty-action", []string{"--model", suffixModel + "@kivo:"}, "invalid model"},
		{"unknown-profile", []string{"--model", suffixModel + "@ghost"}, "ghost"},
		{"two-models", []string{"--model", suffixModel + "@kivo", "--model", suffixModel + "@andie"}, "only one"},
		{"prompt-conflict", []string{"--model", suffixModel + "@kivo", "--prompt-interactive", "[agys-profile=andie]\ntask"}, "selects"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, diag := f.call(2, "", append([]string{"orca", "start"}, tc.args...)...)
			if out != "" || !strings.Contains(diag, tc.want) {
				t.Fatalf("out %q diag %q lacking %q", out, diag, tc.want)
			}
		})
	}
	if _, err := os.Lstat(f.dir("ghost")); !os.IsNotExist(err) {
		t.Fatalf("unknown profile was created: %v", err)
	}
}

// The same arguments must work on the first start and on every restart, and the
// index row left behind in the old profile must not matter.
func TestOrcaStartModelResumeIsRepeatable(t *testing.T) {
	f := modelFixture(t)
	writeSample(t, f.path("andie", conversationFile(latestID)), testDB("work"))
	writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
		{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00.5+00:00"},
	})

	for round := 1; round <= 2; round++ {
		got := startArgs(t, f, "--model", suffixModel+"@kivo:resume")
		wantProfile(t, f, got, "kivo")
		wantConversation(t, got, latestID)
		assertSample(t, f.path("kivo", conversationFile(latestID)), testDB("work"))
		absent(t, f.path("andie", conversationFile(latestID)))
	}

	// agy records the continued conversation in the new profile; switch back.
	writeOrcaSummaryDB(t, f.path("kivo", "conversation_summaries.db"), []orcaSummaryRow{
		{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00.75+00:00"},
	})
	got := startArgs(t, f, "--model="+suffixModel+"@andie:resume")
	wantProfile(t, f, got, "andie")
	wantConversation(t, got, latestID)
	assertSample(t, f.path("andie", conversationFile(latestID)), testDB("work"))
	absent(t, f.path("kivo", conversationFile(latestID)))
}

func TestOrcaStartModelResumePicksNewestAcrossProfiles(t *testing.T) {
	f := modelFixture(t)
	writeSample(t, f.path("andie", conversationFile(olderID)), testDB("older"))
	writeSample(t, f.path("kivo", conversationFile(latestID)), testDB("newest"))
	// "…:00.5" sorts before "…:00+" as text but is later in time.
	writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
		{id: olderID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
		{id: otherID, workspace: "file:///tmp/other-project", modified: "2026-12-20 09:00:00+00:00"},
		{id: nestedID, workspace: fileURI(f.project), modified: "2026-12-20 09:00:00+00:00", parent: olderID, depth: 1},
		// Deleted conversation that the index still lists.
		{id: sampleID, workspace: fileURI(f.project), modified: "2026-12-20 08:00:00+00:00"},
	})
	writeOrcaSummaryDB(t, f.path("kivo", "conversation_summaries.db"), []orcaSummaryRow{
		{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00.5+00:00"},
	})
	got := startArgs(t, f, "--model", suffixModel+"@andie:resume")
	wantProfile(t, f, got, "andie")
	wantConversation(t, got, latestID)
	assertSample(t, f.path("andie", conversationFile(latestID)), testDB("newest"))
	assertSample(t, f.path("andie", conversationFile(olderID)), testDB("older"))
}

func TestOrcaStartModelResumeWithNothingStartsNew(t *testing.T) {
	f := modelFixture(t)
	wantConversation(t, startArgs(t, f, "--model", suffixModel+"@kivo:resume"), "")
	writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
		{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
		{id: olderID, workspace: "file:///tmp/other-project", modified: "2026-12-20 04:00:00+00:00"},
	})
	got := startArgs(t, f, "--model", suffixModel+"@kivo:resume")
	wantProfile(t, f, got, "kivo")
	wantConversation(t, got, "")
}

func TestOrcaStartNamedConversationWins(t *testing.T) {
	f := modelFixture(t)
	writeSample(t, f.path("andie", conversationFile(olderID)), testDB("named"))
	writeSample(t, f.path("andie", conversationFile(latestID)), testDB("latest"))
	writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
		{id: olderID, workspace: fileURI(f.project), modified: "2026-12-20 03:00:00+00:00"},
		{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
	})
	got := startArgs(t, f, "--model", suffixModel+"@kivo:resume", "--conversation", olderID)
	wantProfile(t, f, got, "kivo")
	wantConversation(t, got, olderID)
	assertSample(t, f.path("andie", conversationFile(latestID)), testDB("latest"))

	got = startArgs(t, f, "--model", suffixModel+"@kivo:resume", "-c")
	wantConversation(t, got, "")
	assertSample(t, f.path("andie", conversationFile(latestID)), testDB("latest"))

	// With no profile named, open the conversation where it is.
	for _, args := range [][]string{{"--conversation", olderID}, {"--conversation=" + olderID, "--model", suffixModel}} {
		got = startArgs(t, f, args...)
		wantProfile(t, f, got, "kivo")
		wantConversation(t, got, olderID)
	}
	if out, diag := f.call(2, "", "orca", "start", "--conversation", otherID); out != "" || !strings.Contains(diag, "not found") {
		t.Fatalf("unknown conversation: out %q diag %q", out, diag)
	}
}

func TestOrcaStartModelResumeRefusals(t *testing.T) {
	prepare := func(t *testing.T, rows ...orcaSummaryRow) fixture {
		f := modelFixture(t)
		for i := range rows {
			rows[i].workspace = fileURI(f.project)
			writeSample(t, f.path("andie", conversationFile(rows[i].id)), testDB(rows[i].id))
		}
		writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), rows)
		return f
	}
	refuse := func(t *testing.T, f fixture, want string) {
		t.Helper()
		out, diag := f.call(2, "", "orca", "start", "--model", suffixModel+"@kivo:resume")
		if out != "" || !strings.Contains(diag, want) {
			t.Fatalf("out %q diag %q lacking %q", out, diag, want)
		}
		assertSample(t, f.path("andie", conversationFile(latestID)), testDB(latestID))
	}
	row := func(id, modified string) orcaSummaryRow { return orcaSummaryRow{id: id, modified: modified} }

	t.Run("open-elsewhere", func(t *testing.T) {
		f := prepare(t, row(latestID, "2026-12-20 04:00:00+00:00"))
		presence := f.path("andie", "presence/"+latestID+".lock")
		writeSample(t, presence, "")
		lock, err := os.OpenFile(presence, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
			t.Fatal(err)
		}
		refuse(t, f, "in use")
	})
	t.Run("two-copies", func(t *testing.T) {
		f := prepare(t, row(latestID, "2026-12-20 04:00:00+00:00"))
		writeSample(t, f.path("kivo", conversationFile(latestID)), testDB("copy"))
		refuse(t, f, "--force")
	})
	t.Run("same-time", func(t *testing.T) {
		f := prepare(t, row(latestID, "2026-12-20 04:00:00+00:00"), row(olderID, "2026-12-20 04:00:00+00:00"))
		refuse(t, f, "multiple conversations")
	})
	t.Run("unsafe-index", func(t *testing.T) {
		f := prepare(t, row(latestID, "2026-12-20 04:00:00+00:00"))
		writeSample(t, f.path("kivo", "outside.db"), "outside")
		if err := os.Symlink(f.path("kivo", "outside.db"), f.path("kivo", "conversation_summaries.db")); err != nil {
			t.Fatal(err)
		}
		refuse(t, f, "unsafe conversation summaries")
	})
}
