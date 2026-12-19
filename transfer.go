package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func (req resumeRequest) paths() []string {
	return []string{"annotations/" + req.id + ".pbtxt", "brain/" + req.id, "conversations/" + req.id + ".db"}
}

// Parents are checked before children. Native subdirectories can be 0755
// inside a private profile. Never follow links or repair source file modes.
func checkDir(root *os.Root, path string, create bool) error {
	if create {
		if err := root.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
			return err
		}
	}
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || !owned(info) {
		return fmt.Errorf("unsafe directory %q", path)
	}
	return nil
}

func (req resumeRequest) checkDB(root *os.Root, data string) error {
	dir := data + "/conversations"
	if err := checkDir(root, dir, false); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return checkJournals(root, dir+"/"+req.id+".db")
}

func checkJournals(root *os.Root, path string) error {
	for _, ext := range []string{"-wal", "-shm", "-journal"} {
		_, err := root.Lstat(path + ext)
		if !os.IsNotExist(err) {
			return fmt.Errorf("SQLite %s file present or inaccessible; close agy and retry", ext)
		}
	}
	return nil
}

type part struct {
	relative string
	info     os.FileInfo
}

// Read only the SQLite header and the selected tree's metadata. Reject
// orphaned attachments instead of silently overwriting them with --force.
func (req resumeRequest) inspect(root *os.Root, data string) ([]part, error) {
	if err := req.checkDB(root, data); err != nil {
		return nil, err
	}
	var found []part
	var database bool
	for _, rel := range req.paths() {
		path := data + "/" + rel
		if err := checkDir(root, filepath.Dir(path), false); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		st, err := root.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		switch filepath.Dir(rel) {
		case "brain":
			if !st.IsDir() {
				return nil, errors.New("unsafe conversation directory")
			}
			err = fs.WalkDir(root.FS(), path, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				info, err := root.Lstat(p)
				if err != nil {
					return err
				}
				if !(info.IsDir() && owned(info)) && !regularPrivateFile(info) {
					return fmt.Errorf("unsafe conversation attachment %q", p)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		case "conversations":
			if err = checkHeader(root, path, st); err != nil {
				return nil, err
			}
			database = true
		default:
			if !regularPrivateFile(st) {
				return nil, errors.New("unsafe annotation")
			}
		}
		found = append(found, part{rel, st})
	}
	if !database && len(found) > 0 {
		return nil, errors.New("orphaned conversation files; refusing to overwrite")
	}
	return found, nil
}

func checkHeader(root *os.Root, path string, st os.FileInfo) error {
	f, err := checkedOpen(root, path, os.O_RDONLY)
	if err != nil {
		return err
	}
	defer f.Close()
	var header [100]byte
	if _, err = f.ReadAt(header[:], 0); err != nil || string(header[:16]) != "SQLite format 3\x00" {
		return errors.New("invalid SQLite conversation header")
	}
	page := int64(binary.BigEndian.Uint16(header[16:18]))
	if page == 1 {
		page = 65536
	}
	if page < 512 || page&(page-1) != 0 || st.Size()%page != 0 || int64(binary.BigEndian.Uint32(header[28:32]))*page > st.Size() {
		return errors.New("invalid or truncated SQLite conversation")
	}
	return nil
}

type relocation struct {
	from, to string
	original os.FileInfo
}

// Each individual rename is exclusive. For --force, first park the old
// destination in pending/. Move the incoming DB last. A process killed
// mid-transfer leaves this marker in place, blocking a destructive retry.
func relocate(root *os.Root, pending string, plan []relocation) (result error) {
	if err := root.Mkdir(pending, 0700); err != nil {
		return err
	}
	done := 0
	defer func() {
		if result != nil {
			for i := done - 1; i >= 0; i-- {
				p := plan[i]
				if err := renamePart(root, p.to, p.from, p.original); err != nil {
					result = errors.Join(result, fmt.Errorf("rollback failed; preserve %s for recovery: %w", pending, err))
					return
				}
			}
		}
		if err := root.RemoveAll(pending); err != nil {
			result = errors.Join(result, fmt.Errorf("check transfer residue at %s: %w", pending, err))
		}
	}()
	for _, p := range plan {
		if err := renamePart(root, p.from, p.to, p.original); err != nil {
			return fmt.Errorf("moving %s: %w", p.from, err)
		}
		done++
	}
	return nil
}

func renamePart(root *os.Root, from, to string, original os.FileInfo) error {
	dirs := [2]*os.File{}
	for i, path := range []string{from, to} {
		f, err := root.OpenFile(filepath.Dir(path), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		dirs[i] = f
	}
	st, err := root.Lstat(from)
	if err != nil {
		return err
	}
	if !os.SameFile(st, original) || !owned(st) || !st.ModTime().Equal(original.ModTime()) ||
		!st.IsDir() && (!regularPrivateFile(st) || st.Size() != original.Size()) {
		return errors.New("conversation changed during move")
	}
	if filepath.Ext(from) == ".db" {
		for _, db := range []string{from, to} {
			if err := checkJournals(root, db); err != nil {
				return err
			}
		}
	}
	return renameExclusive(int(dirs[0].Fd()), filepath.Base(from), int(dirs[1].Fd()), filepath.Base(to))
}
