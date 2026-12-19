package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"
)

var validID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString

// Keep the per-ID lock across exec. Profile directory locks only prevent rm.
func (req resumeRequest) prepare(base *os.File, target string) (*os.File, error) {
	parent, err := privateDir(filepath.Join(base.Name(), ".resume"), true)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	lock, err := privateDir(filepath.Join(parent.Name(), req.id), true)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("conversation %s in use: %w", req.id, err)
	}
	if _, err = unix.FcntlInt(lock.Fd(), unix.F_SETFD, 0); err != nil {
		lock.Close()
		return nil, err
	}
	if err = req.move(base, target, lock); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

func (req resumeRequest) move(base *os.File, target string, lock *os.File) error {
	root, err := os.OpenRoot(base.Name())
	if err != nil {
		return err
	}
	defer root.Close()
	dir := ".resume/" + req.id
	if _, err = root.Lstat(dir + "/pending"); !os.IsNotExist(err) {
		return fmt.Errorf("check interrupted transfer in %s/pending before resuming", lock.Name())
	}
	source, err := req.findSource(root, base, target)
	if err != nil {
		return err
	}
	if source != "" {
		profile, err := lockProfile(filepath.Join(base.Name(), source), false)
		if err != nil {
			return err
		}
		defer profile.Close()
		data, err := privateDir(filepath.Join(profile.Name(), dataDir), false)
		if err != nil {
			return err
		}
		defer data.Close()
	}
	// Hold both native presence locks across validation and every rename.
	var plan []relocation
	for _, name := range []string{target, source} {
		if name == "" {
			continue
		}
		data := name + "/" + dataDir
		presence, err := req.presence(root, data)
		if err != nil {
			return fmt.Errorf("conversation %s in %q: %w", req.id, name, err)
		}
		defer presence.Close()
		parts, err := req.inspect(root, data)
		if err != nil {
			return fmt.Errorf("conversation in %q: %w", name, err)
		}
		if name == target && source == "" {
			if len(parts) == 0 {
				return fmt.Errorf("conversation %s not found in local profiles", req.id)
			}
			return nil
		}
		if name == target && len(parts) > 0 && !req.force {
			return fmt.Errorf("conversation %s exists in %q and %q; --force discards the copy in %q and moves the one from %q", req.id, target, source, target, source)
		}
		if name == source && len(parts) == 0 {
			return errors.New("source conversation disappeared; retry")
		}
		for _, p := range parts {
			from := data + "/" + p.relative
			to := dir + "/pending/" + filepath.Base(p.relative)
			if name == source {
				to = target + "/" + dataDir + "/" + p.relative
				if err = checkDir(root, filepath.Dir(to), true); err != nil {
					return err
				}
			}
			plan = append(plan, relocation{from, to, p.info})
		}
	}
	if !samePath(base) || !samePath(lock) {
		return errors.New("conversation path changed; retry")
	}
	return relocate(root, dir+"/pending", plan)
}

// Look up only the requested database. A second external match is ambiguous
// even with --force. A missing external match means resume locally.
func (req resumeRequest) findSource(root *os.Root, base *os.File, target string) (string, error) {
	entries, err := base.ReadDir(-1)
	if err != nil {
		return "", err
	}
	var source string
	for _, entry := range entries {
		name := entry.Name()
		if !validName(name) || name == target || !entry.IsDir() {
			continue
		}
		data := name + "/" + dataDir
		if err = checkDir(root, data, false); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", err
		}
		if err = checkDir(root, data+"/conversations", false); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", err
		}
		if _, err = root.Lstat(data + "/conversations/" + req.id + ".db"); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", err
		}
		if source != "" {
			return "", fmt.Errorf("conversation %s has multiple possible sources; refusing to move", req.id)
		}
		source = name
	}
	return source, nil
}

func (req resumeRequest) presence(root *os.Root, data string) (*os.File, error) {
	dir := data + "/presence"
	if err := checkDir(root, dir, true); err != nil {
		return nil, err
	}
	f, err := checkedOpen(root, dir+"/"+req.id+".lock", os.O_RDWR|os.O_CREATE)
	if err != nil {
		return nil, err
	}
	// Darwin unifies flock and fcntl. Linux has separate lock domains.
	err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == nil && runtime.GOOS == "linux" {
		err = unix.FcntlFlock(f.Fd(), unix.F_SETLK, &unix.Flock_t{Type: unix.F_WRLCK})
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("in use or cannot lock: %w", err)
	}
	return f, nil
}

func checkedOpen(root *os.Root, path string, flags int) (*os.File, error) {
	st, err := root.Lstat(path)
	if err != nil && !(os.IsNotExist(err) && flags&os.O_CREATE != 0) {
		return nil, err
	}
	if st != nil && !regularPrivateFile(st) {
		return nil, fmt.Errorf("unsafe file %q", path)
	}
	f, err := root.OpenFile(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !regularPrivateFile(info) || st != nil && !os.SameFile(info, st) {
		f.Close()
		return nil, fmt.Errorf("unsafe or changed file %q", path)
	}
	return f, nil
}
