package main

import (
	"bytes"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite"
)

type orcaSummaryRow struct {
	id, workspace, parent, modified string
	depth                           int
}

func writeOrcaSummaryDB(t *testing.T, path string, rows []orcaSummaryRow) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE conversation_summaries (
		conversation_id TEXT, title TEXT, preview TEXT, step_count INTEGER,
		last_modified_time TEXT, workspace_uris TEXT, status TEXT, source TEXT,
		project_id TEXT, agent_name TEXT, parent_conversation_id TEXT, nesting_depth INTEGER
	)`); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		var parent any
		if row.parent != "" {
			parent = row.parent
		}
		if _, err := db.Exec(`INSERT INTO conversation_summaries
			(conversation_id, title, preview, step_count, last_modified_time, workspace_uris,
			 status, source, project_id, agent_name, parent_conversation_id, nesting_depth)
			VALUES (?, '', '', 0, ?, ?, 'idle', '', 'default-cli-project', '', ?, ?)`,
			row.id, row.modified, `["`+row.workspace+`"]`, parent, row.depth); err != nil {
			t.Fatal(err)
		}
	}
}

func fileURI(path string) string {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	return u.String()
}

const (
	latestID = "b456c8d9-67a9-4af8-ad29-9f9c2009d0f6"
	olderID  = "c456c8d9-67a9-4af8-ad29-9f9c2009d0f6"
	otherID  = "d456c8d9-67a9-4af8-ad29-9f9c2009d0f6"
	nestedID = "e456c8d9-67a9-4af8-ad29-9f9c2009d0f6"
)

func TestOrcaStartResumeSelectsLatestWorkspaceConversation(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "andie")
	makeProfile(t, f, "kivo")
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)

	writeSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("latest"))
	writeSample(t, f.path("andie", "conversations/"+olderID+".db"), testDB("older"))
	writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
		{id: olderID, workspace: fileURI(f.project), modified: "2026-12-20 03:00:00+00:00"},
		{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
		{id: otherID, workspace: "file:///tmp/other-project", modified: "2026-12-20 05:00:00+00:00"},
		{id: nestedID, workspace: fileURI(f.project), modified: "2026-12-20 06:00:00+00:00", parent: latestID, depth: 1},
	})
	summaryPath := f.path("andie", "conversation_summaries.db")
	summaryBefore, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}

	out, diag := orcaStartCall(t, f, "--model", "gemini-4-neon-xhigh", "--prompt-interactive", "[agys-profile=kivo resume=andie]\nnext task")
	if diag != "" {
		t.Fatalf("stderr: %q", diag)
	}
	args, _ := outputSettings(t, out)
	joined := strings.Join(args, "\x00")
	if !strings.Contains(joined, "--conversation="+latestID) {
		t.Fatalf("latest workspace conversation was not selected: %q", args)
	}
	if !strings.Contains(joined, "--gemini_dir="+f.dir("kivo")) || !strings.Contains(joined, "\x00next task") || !strings.Contains(joined, "--model\x00gemini-4-neon-xhigh") {
		t.Fatalf("target/prompt/model wrong: %q", args)
	}
	assertSample(t, f.path("kivo", "conversations/"+latestID+".db"), testDB("latest"))
	assertSample(t, f.path("andie", "conversations/"+olderID+".db"), testDB("older"))
	absent(t, f.path("andie", "conversations/"+latestID+".db"))
	summaryAfter, err := os.ReadFile(summaryPath)
	if err != nil || !bytes.Equal(summaryBefore, summaryAfter) {
		t.Fatalf("summary database was modified: %v", err)
	}
	absent(t, summaryPath+"-wal")
	absent(t, summaryPath+"-shm")
}

func TestOrcaStartResumeSameProfileKeepsConversationInPlace(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "andie")
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)
	writeSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("same"))
	writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
		{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
	})
	out, diag := orcaStartCall(t, f, "--prompt-interactive", "[agys-profile=andie resume=andie]\nmore")
	if diag != "" {
		t.Fatalf("stderr: %q", diag)
	}
	args, _ := outputSettings(t, out)
	if !strings.Contains(strings.Join(args, "\x00"), "--conversation="+latestID) || !strings.Contains(strings.Join(args, "\x00"), "--gemini_dir="+f.dir("andie")) {
		t.Fatalf("same profile resume args: %q", args)
	}
	assertSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("same"))
}

func TestOrcaStartResumeSelectionRefusals(t *testing.T) {
	t.Run("no-matching-workspace", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "andie")
		makeProfile(t, f, "kivo")
		doOrca(t, f, 0, "enable")
		nulArgPrinter(f)
		writeSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("other"))
		writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
			{id: latestID, workspace: "file:///tmp/other-workspace", modified: "2026-12-20 04:00:00+00:00"},
		})
		if out, diag := f.call(2, "", "orca", "start", "--prompt-interactive", "[agys-profile=kivo resume=andie]\nnext"); out != "" || !strings.Contains(diag, "no conversation") || !strings.Contains(diag, "resume=<UUID>") {
			t.Fatalf("out %q diag: %q", out, diag)
		}
		assertSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("other"))
		absent(t, f.path("kivo", "conversations/"+latestID+".db"))
	})
	t.Run("ambiguous-latest-time", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "andie")
		makeProfile(t, f, "kivo")
		doOrca(t, f, 0, "enable")
		nulArgPrinter(f)
		for _, id := range []string{latestID, olderID} {
			writeSample(t, f.path("andie", "conversations/"+id+".db"), testDB(id))
		}
		writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
			{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
			{id: olderID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
		})
		if out, diag := f.call(2, "", "orca", "start", "--prompt-interactive", "[agys-profile=kivo resume=andie]\nnext"); out != "" || !strings.Contains(diag, "multiple conversations") || !strings.Contains(diag, "resume=<UUID>") {
			t.Fatalf("out %q diag: %q", out, diag)
		}
		assertSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB(latestID))
		assertSample(t, f.path("andie", "conversations/"+olderID+".db"), testDB(olderID))
	})
	t.Run("stale-summary-database-missing", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "andie")
		makeProfile(t, f, "kivo")
		doOrca(t, f, 0, "enable")
		nulArgPrinter(f)
		writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
			{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
		})
		if out, diag := f.call(2, "", "orca", "start", "--prompt-interactive", "[agys-profile=kivo resume=andie]\nnext"); out != "" || !strings.Contains(diag, "no database") {
			t.Fatalf("out %q diag: %q", out, diag)
		}
	})
	t.Run("unsafe-summary-link", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "andie")
		makeProfile(t, f, "kivo")
		doOrca(t, f, 0, "enable")
		nulArgPrinter(f)
		outside := filepath.Join(f.home, "outside-summary.db")
		writeSample(t, outside, "outside")
		writeSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("secret"))
		if err := os.Symlink(outside, f.path("andie", "conversation_summaries.db")); err != nil {
			t.Fatal(err)
		}
		if out, diag := f.call(2, "", "orca", "start", "--prompt-interactive", "[agys-profile=kivo resume=andie]\nnext"); out != "" || !strings.Contains(diag, "unsafe conversation summaries") {
			t.Fatalf("out %q diag: %q", out, diag)
		}
		assertSample(t, outside, "outside")
		assertSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("secret"))
	})
	t.Run("duplicate-target-copy", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "andie")
		makeProfile(t, f, "kivo")
		doOrca(t, f, 0, "enable")
		nulArgPrinter(f)
		writeSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("source"))
		writeSample(t, f.path("kivo", "conversations/"+latestID+".db"), testDB("target"))
		writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
			{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
		})
		if out, diag := f.call(2, "", "orca", "start", "--prompt-interactive", "[agys-profile=kivo resume=andie]\nnext"); out != "" || !strings.Contains(diag, "--force") {
			t.Fatalf("out %q diag: %q", out, diag)
		}
		assertSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("source"))
		assertSample(t, f.path("kivo", "conversations/"+latestID+".db"), testDB("target"))
	})
	t.Run("profile-resume-conflicts-with-continue", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "andie")
		makeProfile(t, f, "kivo")
		doOrca(t, f, 0, "enable")
		nulArgPrinter(f)
		writeSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("conflict"))
		writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
			{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
		})
		if out, diag := f.call(2, "", "orca", "start", "--prompt-interactive", "[agys-profile=kivo resume=andie]\nnext", "-c"); out != "" || !strings.Contains(diag, "combine") {
			t.Fatalf("out %q diag: %q", out, diag)
		}
		assertSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("conflict"))
	})
	t.Run("busy-source-conversation", func(t *testing.T) {
		f := setup(t)
		writeOrcaSource(t, f)
		makeProfile(t, f, "andie")
		makeProfile(t, f, "kivo")
		doOrca(t, f, 0, "enable")
		nulArgPrinter(f)
		writeSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("busy"))
		writeOrcaSummaryDB(t, f.path("andie", "conversation_summaries.db"), []orcaSummaryRow{
			{id: latestID, workspace: fileURI(f.project), modified: "2026-12-20 04:00:00+00:00"},
		})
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
		if out, diag := f.call(2, "", "orca", "start", "--prompt-interactive", "[agys-profile=kivo resume=andie]\nnext"); out != "" || !strings.Contains(diag, "in use") {
			t.Fatalf("out %q diag: %q", out, diag)
		}
		assertSample(t, f.path("andie", "conversations/"+latestID+".db"), testDB("busy"))
		lock.Close()
	})
}

func TestOrcaStartRejectsBadResumeDirective(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "andie")
	makeProfile(t, f, "kivo")
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"empty-resume", []string{"--prompt-interactive", "[agys-profile=kivo resume=]\ntask"}, "resume"},
		{"extra-token", []string{"--prompt-interactive", "[agys-profile=kivo resume=andie extra]\ntask"}, "directive"},
		{"multiline-directive", []string{"--prompt-interactive", "[agys-profile=kivo\nresume=andie]\ntask"}, "directive"},
		{"unsafe-resume", []string{"--prompt-interactive", "[agys-profile=kivo resume=../bad]\ntask"}, "resume"},
		{"missing-source-profile", []string{"--prompt-interactive", "[agys-profile=kivo resume=ghost]\ntask"}, "not found"},
		{"unknown-uuid", []string{"--prompt-interactive", "[agys-profile=kivo resume=00112233-4455-6677-8899-aabbccddeeff]\ntask"}, "not found"},
		{"continue-conflict-uuid", []string{"--prompt-interactive", "[agys-profile=kivo resume=" + sampleID + "]\ntask", "-c"}, "combine"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, diag := f.call(2, "", append([]string{"orca", "start"}, tc.args...)...)
			if out != "" || !strings.Contains(diag, tc.want) {
				t.Fatalf("out %q diag %q lacking %q", out, diag, tc.want)
			}
		})
	}
}

func TestOrcaStartResumeDirectiveMovesConversation(t *testing.T) {
	f := setup(t)
	writeOrcaSource(t, f)
	makeProfile(t, f, "andie")
	makeProfile(t, f, "kivo")
	doOrca(t, f, 0, "enable")
	nulArgPrinter(f)
	writeSample(t, f.path("andie", dbName), testDB("from-andie"))
	writeSample(t, f.path("andie", annotation), "title")
	writeSample(t, f.path("andie", attachment), "attachment")

	out, diag := orcaStartCall(t, f, "--prompt-interactive", "[agys-profile=kivo resume="+sampleID+"]\n继续任务")
	if diag != "" {
		t.Fatalf("stderr: %q", diag)
	}
	args, _ := outputSettings(t, out)
	joined := strings.Join(args, "\x00")
	if !strings.Contains(joined, "--gemini_dir="+f.dir("kivo")) {
		t.Fatalf("wrong target profile: %q", args)
	}
	if !strings.Contains(joined, "--conversation="+sampleID) {
		t.Fatalf("conversation resume flag missing: %q", args)
	}
	if strings.Contains(joined, "agys-profile") || !strings.Contains(joined, "\x00继续任务") {
		t.Fatalf("directive/prompt handling wrong: %q", args)
	}
	assertSample(t, f.path("kivo", dbName), testDB("from-andie"))
	assertSample(t, f.path("kivo", annotation), "title")
	assertSample(t, f.path("kivo", attachment), "attachment")
	absent(t, f.path("andie", dbName))
	absent(t, f.path("andie", annotation))
	absent(t, f.path("andie", attachment))
	if _, err := os.Lstat(filepath.Join(f.dir("andie"), "antigravity-cli", "settings.json")); err != nil {
		t.Fatalf("profile settings should stay: %v", err)
	}
}
