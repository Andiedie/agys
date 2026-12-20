package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Use stderr for the menu. Restore the terminal before replacing the process.
func choose(root string) (name string, create bool, err error) {
	return chooseMenu(root, true)
}

func chooseExisting(root string) (string, error) {
	name, _, err := chooseMenu(root, false)
	return name, err
}

func chooseMenu(root string, includeNew bool) (name string, create bool, err error) {
	fd := int(os.Stdin.Fd())
	out := int(os.Stderr.Fd())
	if !term.IsTerminal(fd) || !term.IsTerminal(out) {
		if includeNew {
			return "", false, errors.New("use agys --profile NAME outside a terminal")
		}
		return "", false, errors.New("no profile selected; pass [agys-profile=NAME] or --profile NAME outside a terminal")
	}
	rows, err := profiles(root)
	if err != nil {
		return "", false, err
	}
	if includeNew {
		rows = append(rows, entry{"+ New profile", ""})
	} else if len(rows) == 0 {
		return "", false, errors.New("no profiles found; create one with agys add NAME")
	}
	// Keep catchable termination on the normal cleanup path until the tty is restored.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer stop()
	state, err := term.MakeRaw(fd)
	if err != nil {
		return "", false, err
	}
	defer func() {
		fmt.Fprint(os.Stderr, "\x1b[?25h\x1b[?1049l")
		// Do not leave queued paste fragments for a shell or a login prompt.
		err = errors.Join(err, flushInput(fd), term.Restore(fd, state))
	}()
	fmt.Fprint(os.Stderr, "\x1b[?1049h\x1b[?25l")
	pos := 0
	for {
		width, height, e := term.GetSize(out)
		if e != nil || width == 0 {
			width = 80
		}
		if e != nil || height == 0 {
			height = 24
		}
		size := max(1, height-7)
		start := max(0, pos-size+1)
		var screen strings.Builder
		screen.WriteString("\x1b[H\x1b[2J\r\n  agys    Select profile\r\n\r\n")
		for i := start; i < min(len(rows), start+size); i++ {
			item := rows[i]
			prefix := "  "
			if i == pos {
				screen.WriteString("\x1b[7m")
				prefix = "> "
			}
			line := fmt.Sprintf("  %s%-*s  %s", prefix, min(32, max(16, width-20)), item.name, item.state)
			if len(item.name)+5 > width && width >= 5 {
				line = line[:width-4] + "..."
			}
			fmt.Fprintf(&screen, "%.*s\x1b[0m\r\n", max(1, width-1), line)
		}
		screen.WriteString("\r\n  ↑/↓ Select   Enter Open   Esc Cancel")
		if _, err = io.WriteString(os.Stderr, screen.String()); err != nil {
			return "", false, err
		}
		key, e := readKey(ctx, fd)
		if e != nil {
			return "", false, e
		}
		switch key {
		case 'k', up:
			pos = (pos + len(rows) - 1) % len(rows)
		case 'j', down:
			pos = (pos + 1) % len(rows)
		case 3, 4, 27, 'q':
			return "", false, nil
		case '\r', '\n':
			if includeNew && pos == len(rows)-1 {
				fmt.Fprint(os.Stderr, "\r\n\r\n  \x1b[?25hName: ")
				name, err = readName(ctx, fd)
				return name, true, err
			}
			if len(rows[pos].name)+5 > width {
				return "", false, errors.New("name clipped: widen the terminal or use agys --profile NAME")
			}
			return rows[pos].name, false, nil
		}
	}
}

const (
	up = 256 + iota
	down
)

// Poll in short intervals so an external signal can interrupt an idle selector.
func keyByte(ctx context.Context, fd int, continuation bool) (int, error) {
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		n, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 120)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n == 0 {
			if continuation {
				return 27, nil
			}
			continue
		}
		var b [1]byte
		if _, err = io.ReadFull(os.Stdin, b[:]); err != nil {
			return 0, err
		}
		return int(b[0]), ctx.Err()
	}
}

func readKey(ctx context.Context, fd int) (int, error) {
	key, err := keyByte(ctx, fd, false)
	if err != nil || key != 27 {
		return key, err
	}
	prefix, err := keyByte(ctx, fd, true)
	if err != nil || prefix != '[' && prefix != 'O' {
		return 27, err
	}
	code, err := keyByte(ctx, fd, true)
	if err != nil {
		return 0, err
	}
	switch code {
	case 'A':
		return up, nil
	case 'B':
		return down, nil
	}
	return 0, nil
}

func readName(ctx context.Context, fd int) (string, error) {
	name := ""
	// An invalid byte rejects the entire line. Continue through Enter even if
	// the rest of the line has not yet arrived from the terminal.
	var invalid error
	for {
		key, err := readKey(ctx, fd)
		if err != nil {
			return "", err
		}
		switch key {
		case 3, 4, 27:
			return "", nil
		case '\r', '\n':
			return name, invalid
		case 8, 127:
			if len(name) > 0 {
				name = name[:len(name)-1]
				fmt.Fprint(os.Stderr, "\b \b")
			}
		default:
			if key < 32 || key > 126 {
				invalid = errors.New("use only ASCII letters, numbers, - and _ for a profile name")
				continue
			}
			if len(name) == 64 {
				invalid = errors.New("name exceeds 64 characters")
				continue
			}
			if invalid != nil {
				continue
			}
			name += string(byte(key))
			fmt.Fprintf(os.Stderr, "%c", key)
		}
	}
}
