package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"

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

// workspaceSummaries returns a profile's top-level conversations recorded for
// workspace, newest first.
func workspaceSummaries(root, profile, workspace string) ([]orcaResumeSummary, error) {
	data, err := privateDir(filepath.Join(root, profile, dataDir), false)
	if err != nil {
		return nil, fmt.Errorf("read source data: %w", err)
	}
	defer data.Close()
	summaryPath := filepath.Join(data.Name(), "conversation_summaries.db")
	info, err := os.Lstat(summaryPath)
	if err != nil {
		return nil, fmt.Errorf("conversation summaries unavailable: %w", err)
	}
	if !regularPrivateFile(info) {
		return nil, errors.New("unsafe conversation summaries file")
	}
	rows, err := readOrcaResumeSummaries(summaryPath)
	if err != nil {
		return nil, fmt.Errorf("read conversation summaries: %w", err)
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
	return matches, nil
}

// latestWorkspaceConversation returns the newest conversation of workspace that
// still exists in some profile, or "" when there is none. A profile's index
// keeps rows for conversations that have since moved away, so the indexes only
// say which IDs belong here and how recent they are; the database files say
// whether each one still exists. Moving it is left to the normal resume path.
func latestWorkspaceConversation(root, workspace string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var names []string
	modified := map[string]time.Time{}
	for _, entry := range entries {
		if !entry.IsDir() || !validName(entry.Name()) {
			continue
		}
		names = append(names, entry.Name())
		rows, err := workspaceSummaries(root, entry.Name(), workspace)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("resume: profile %q: %w", entry.Name(), err)
		}
		for _, row := range rows {
			at := parseModified(row.modified)
			if seen, ok := modified[row.id]; !ok || at.After(seen) {
				modified[row.id] = at
			}
		}
	}
	var ids []string
	for id := range modified {
		for _, name := range names {
			if _, err := os.Lstat(filepath.Join(root, name, dataDir, "conversations", id+".db")); err == nil {
				ids = append(ids, id)
				break
			} else if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
	}
	if len(ids) == 0 {
		return "", nil
	}
	sort.Slice(ids, func(i, j int) bool { return modified[ids[i]].After(modified[ids[j]]) })
	if len(ids) > 1 && modified[ids[0]].Equal(modified[ids[1]]) {
		return "", fmt.Errorf("multiple conversations share the latest time in workspace %q; open one with agys PROFILE --conversation UUID", workspace)
	}
	return ids[0], nil
}

// parseModified reads agy's timestamp; an unreadable one sorts as oldest.
func parseModified(value string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05.999999999-07:00", time.RFC3339Nano} {
		if at, err := time.Parse(layout, value); err == nil {
			return at
		}
	}
	return time.Time{}
}

// conversationProfile returns the profile holding a conversation, or "".
func conversationProfile(root, id string) (string, error) {
	base, err := privateDir(root, false)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer base.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	return (resumeRequest{id: id}).findSource(dir, base, "")
}

func latestOrcaWorkspaceConversation(root, source, workspace string) (string, error) {
	matches, err := workspaceSummaries(root, source, workspace)
	if err != nil {
		return "", err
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
