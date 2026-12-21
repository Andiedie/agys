package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type orcaResumeSummary struct {
	id, workspaceURIs, parent, modified string
	depth                               int
}

// resolveOrcaResume returns the conversation UUID named by a resume= directive.
// A UUID is used directly; a source Profile selects the newest top-level
// conversation in the current workspace whose files are safe and complete.
func resolveOrcaResume(root, selector, workspace string) (string, error) {
	if validID(selector) {
		return selector, nil
	}
	if !validName(selector) {
		return "", fmt.Errorf("invalid resume target %q: use a profile name or complete lowercase conversation UUID", selector)
	}
	source := selector
	profile, err := lockProfile(filepath.Join(root, source), false)
	if err != nil {
		return "", fmt.Errorf("resume source profile %q: %w", source, err)
	}
	if err := profile.Close(); err != nil {
		return "", err
	}
	id, err := latestOrcaWorkspaceConversation(root, source, workspace)
	if err != nil {
		return "", fmt.Errorf("resume profile %q: %w", source, err)
	}
	return id, nil
}

func latestOrcaWorkspaceConversation(root, source, workspace string) (string, error) {
	dataDirPath := filepath.Join(root, source, dataDir)
	data, err := privateDir(dataDirPath, false)
	if err != nil {
		return "", fmt.Errorf("read source data: %w", err)
	}
	defer data.Close()
	summaryPath := filepath.Join(data.Name(), "conversation_summaries.db")
	info, err := os.Lstat(summaryPath)
	if err != nil {
		return "", fmt.Errorf("conversation summaries unavailable: %w", err)
	}
	if !regularPrivateFile(info) {
		return "", errors.New("unsafe conversation summaries file")
	}
	rows, err := readOrcaResumeSummaries(summaryPath)
	if err != nil {
		return "", fmt.Errorf("read conversation summaries: %w", err)
	}
	var matches []orcaResumeSummary
	for _, row := range rows {
		if !validID(row.id) || row.parent != "" || row.depth != 0 {
			continue
		}
		if !orcaWorkspaceMatches(row.workspaceURIs, workspace) {
			continue
		}
		matches = append(matches, row)
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("no conversation in workspace %q; use resume=<UUID>", workspace)
	}
	best := matches[0]
	for _, candidate := range matches[1:] {
		if candidate.modified == best.modified {
			return "", fmt.Errorf("multiple conversations share the latest time in workspace %q; use resume=<UUID>", workspace)
		}
		break
	}

	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer rootFS.Close()
	parts, err := (resumeRequest{id: best.id}).inspect(rootFS, source+"/"+dataDir)
	if err != nil {
		return "", fmt.Errorf("conversation %s in profile %q: %w", best.id, source, err)
	}
	foundDB := false
	for _, part := range parts {
		if part.relative == "conversations/"+best.id+".db" {
			foundDB = true
			break
		}
	}
	if !foundDB {
		return "", fmt.Errorf("latest conversation %s has no database in profile %q; use resume=<UUID>", best.id, source)
	}
	return best.id, nil
}

func readOrcaResumeSummaries(path string) ([]orcaResumeSummary, error) {
	u := &url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	q := u.Query()
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(5000)")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query(`SELECT conversation_id, COALESCE(workspace_uris, ''), COALESCE(parent_conversation_id, ''), COALESCE(nesting_depth, 0), COALESCE(last_modified_time, '')
		FROM conversation_summaries
		ORDER BY last_modified_time DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []orcaResumeSummary
	for rows.Next() {
		var row orcaResumeSummary
		if err := rows.Scan(&row.id, &row.workspaceURIs, &row.parent, &row.depth, &row.modified); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func orcaWorkspaceMatches(raw, workspace string) bool {
	var uris []string
	if err := json.Unmarshal([]byte(raw), &uris); err != nil {
		return false
	}
	want := filepath.Clean(workspace)
	wantResolved, _ := filepath.EvalSymlinks(want)
	for _, rawURI := range uris {
		u, err := url.Parse(rawURI)
		if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || u.Path == "" {
			continue
		}
		got := filepath.Clean(u.Path)
		if got == want {
			return true
		}
		if wantResolved != "" {
			if gotResolved, err := filepath.EvalSymlinks(got); err == nil && gotResolved == wantResolved {
				return true
			}
		}
	}
	return false
}
