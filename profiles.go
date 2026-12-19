package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"

	"golang.org/x/sys/unix"
)

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`).MatchString

// Never chmod a path by name: it could be a link into the user's home.
func privateDir(path string, create bool) (*os.File, error) {
	if create {
		if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
			return nil, err
		}
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err == nil && !owned(st) {
		err = fmt.Errorf("not owner of %s", path)
	}
	if err == nil && st.Mode().Perm() != 0700 {
		err = f.Chmod(0700)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

const dataDir = "antigravity-cli"
const tokenName = "antigravity-oauth-token"

type entry struct{ name, state string }

var credentialFiles = []string{tokenName, tokenName + "-unified"}

func owned(info os.FileInfo) bool {
	return info.Sys().(*syscall.Stat_t).Uid == uint32(os.Geteuid())
}

func regularPrivateFile(info os.FileInfo) bool {
	return info.Mode().IsRegular() && owned(info) && info.Sys().(*syscall.Stat_t).Nlink == 1
}

// Only inspect metadata; listing must never open a credential or run agy.
func localState(path string) string {
	dir := filepath.Join(path, dataDir)
	for _, item := range []string{path, dir} {
		st, err := os.Lstat(item)
		if os.IsNotExist(err) {
			return "missing"
		}
		if err != nil || !st.IsDir() || !owned(st) || st.Mode().Perm() != 0700 {
			return "unsafe"
		}
	}
	state := "missing"
	for _, file := range credentialFiles {
		info, err := os.Lstat(filepath.Join(dir, file))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !regularPrivateFile(info) || info.Mode().Perm() != 0600 {
			return "unsafe"
		}
		if info.Size() == 0 {
			state = "empty"
		} else if state == "missing" {
			state = "saved"
		}
	}
	return state
}

func profiles(root string) ([]entry, error) {
	base, err := privateDir(root, false)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer base.Close()
	dirs, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var rows []entry
	for _, d := range dirs {
		if validName(d.Name()) && (d.IsDir() || d.Type()&os.ModeSymlink != 0) {
			rows = append(rows, entry{d.Name(), localState(filepath.Join(root, d.Name()))})
		}
	}
	return rows, nil
}

type profileInfo struct {
	Name            string `json:"name"`
	CredentialState string `json:"credentialState"`
}

func list(root string, asJSON bool) error {
	rows, err := profiles(root)
	if err != nil {
		return err
	}
	if asJSON {
		result := struct {
			SchemaVersion int           `json:"schemaVersion"`
			Profiles      []profileInfo `json:"profiles"`
		}{1, make([]profileInfo, len(rows))}
		for i, row := range rows {
			result.Profiles[i] = profileInfo{row.name, row.state}
		}
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	if len(rows) == 0 {
		fmt.Println("No profiles. Run agys add NAME to create one.")
		return nil
	}
	fmt.Printf("%-20s %s\n", "PROFILE", "CREDENTIALS")
	for _, p := range rows {
		fmt.Printf("%-20s %s\n", p.name, p.state)
	}
	return nil
}

// Sessions share a lock on the directory itself. Only removal is exclusive.
// Recheck the inode after locking: rm may have finished while we opened it.
func lockProfile(path string, exclusive bool) (*os.File, error) {
	// Do not let a case-insensitive filesystem resolve "work" to "Work".
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	found := false
	for _, entry := range entries {
		if entry.Name() == filepath.Base(path) {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("profile %q not found; use agys add to create it", filepath.Base(path))
	}
	f, err := privateDir(path, false)
	if err != nil {
		return nil, err
	}
	how := unix.LOCK_SH
	if exclusive {
		how = unix.LOCK_EX
	}
	if err = unix.Flock(int(f.Fd()), how|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, fmt.Errorf("profile %q is in use", filepath.Base(path))
		}
		return nil, err
	}
	if !samePath(f) {
		f.Close()
		return nil, errors.New("profile changed; retry")
	}
	return f, nil
}

func samePath(f *os.File) bool {
	opened, err := f.Stat()
	if err != nil {
		return false
	}
	now, err := os.Lstat(f.Name())
	return err == nil && os.SameFile(opened, now)
}

func remove(root, name string) error {
	base, err := privateDir(root, false)
	if err != nil {
		return err
	}
	defer base.Close()
	p, err := lockProfile(filepath.Join(root, name), true)
	if err != nil {
		return err
	}
	defer p.Close()
	fmt.Fprintf(os.Stderr, "Delete %s including conversations and credentials? Type %s to confirm: ", p.Name(), name)
	reply, err := bufio.NewReader(io.LimitReader(os.Stdin, 67)).ReadString('\n')
	if err != nil || reply != name+"\n" {
		return errors.New("removal cancelled")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if !samePath(base) || !samePath(p) {
		return errors.New("profile changed; refusing removal")
	}
	return dir.RemoveAll(name)
}

func secureCredentials(dir string) error {
	for _, file := range credentialFiles {
		path := filepath.Join(dir, file)
		st, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("unsafe credential file: %s", path)
		}
		f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if !os.SameFile(st, info) || !regularPrivateFile(info) {
			return fmt.Errorf("unsafe credential file: %s", path)
		}
		if info.Mode().Perm() != 0600 {
			if err = f.Chmod(0600); err != nil {
				return err
			}
		}
	}
	return nil
}
