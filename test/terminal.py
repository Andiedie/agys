"""End-to-end checks for the selector and restoration of the caller's TTY."""
import os
import pty
import select
import signal
import struct
import subprocess
import sys
import tempfile
import termios
import time
import fcntl
from pathlib import Path

exe = str(Path(sys.argv[1]).resolve())


def check(home, actions, expected, width=80, args=()):
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 20, width, 0, 0))
    state = termios.tcgetattr(slave)
    env = {"HOME": str(home), "PATH": f"{home}:/bin:/usr/bin", "TERM": "xterm-256color"}
    proc = subprocess.Popen([exe, *args], cwd=home, env=env, stdin=slave, stdout=slave, stderr=slave)
    try:
        pending = b""
        for marker, keys in actions:
            end = time.monotonic() + 5
            while marker not in pending:
                wait = end - time.monotonic()
                if wait <= 0 or not select.select([master], [], [], wait)[0]:
                    raise AssertionError((marker, pending, proc.poll()))
                pending += os.read(master, 65536)
            pending = pending.split(marker, 1)[1]
            if isinstance(keys, signal.Signals):
                proc.send_signal(keys)
            elif keys:
                os.write(master, keys)
        result = proc.wait(timeout=5)
        assert result == expected, (result, pending)
        # Darwin sets PENDIN on return to canonical mode, until the tty is polled.
        assert not select.select([slave], [], [], 0)[0], "input left for the caller"
        assert termios.tcgetattr(slave) == state, "terminal attributes changed"
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()
        os.close(slave)
        os.close(master)


with tempfile.TemporaryDirectory() as tmp:
    home = Path(tmp).resolve()
    agy = home / "agy"
    agy.write_text('''#!/bin/sh
if [ "$1" = --version ]; then echo 1.6.0; exit; fi
[ -t 0 ] && [ -t 1 ] && [ -t 2 ] || exit 4
printf 'native:%s:%s\n' "${1##*/}" "$3"
exit 19
''')
    agy.chmod(0o700)
    menu = b"New profile"
    check(home, [(menu, b"\x1b")], 0)
    check(home, [(menu, b"\r"), (b"Name:", b"work\r"), (b"native:work:login", None)], 19)
    (home / ".agys" / "alpha").mkdir(mode=0o700)
    check(home, [(menu, b"\x1b[B\r"), (b"native:work:", None)], 19)
    check(home, [(menu, b"\x1b[B\x1b[A\r"), (b"native:alpha:", None)], 19)
    check(home, [(menu, b"\x03")], 0)
    restored = b"\x1b[?25h\x1b[?1049l"
    for sig in (signal.SIGTERM, signal.SIGINT):
        check(home, [(menu, sig), (restored, None)], 2)
    create = b"\x1b[A\r"
    for bad in (b"abc\x1b[Btail", "wörk".encode(), b"group\tfixtureonly", b"a"*65+b"suffix"):
        check(home, [(menu, create), (b"Name:", bad + b"\r")], 2)
    check(home, [(menu, create), (b"Name:", b"name\tinvalid\rmore\r")], 2)
    check(home, [(menu, create), (b"Name:", b"\x1b")], 0)
    assert sorted(d.name for d in (home / ".agys").iterdir()) == ["alpha", "work"]
    for suffix in ("a", "b"):
        (home / ".agys" / ("a" * 40 + suffix)).mkdir(mode=0o700)
    check(home, [(menu, b"\r"), (b"--profile", None)], 2, width=40)

    import json
    gemini = home / ".gemini"
    (gemini / "antigravity-cli").mkdir(parents=True, mode=0o700)
    (gemini / "config").mkdir(parents=True, mode=0o700)
    (gemini / "antigravity-cli" / "settings.json").write_text(json.dumps({
        "title": {"type": "command", "command": "/bin/sh -c '/agent-hooks/antigravity-tui-state.sh'"}
    }))
    (gemini / "config" / "hooks.json").write_text(json.dumps({
        "orca-status": {"Stop": [{"type": "command", "command": "/bin/sh /agent-hooks/antigravity-hook.sh"}]}
    }))
    env = {"HOME": str(home), "PATH": f"{home}:/bin:/usr/bin", "TERM": "xterm-256color"}
    subprocess.run([exe, "orca", "enable"], cwd=home, env=env, check=True,
                   stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    check(home, [(b"Select profile", b"\x1b[B\x1b[B\r"), (b"native:alpha:", None)], 19, args=("orca", "start"))
    check(home, [(b"native:alpha:", None)], 19,
          args=("orca", "start", "--prompt-interactive", "[agys-profile=alpha]\nhello"))
    print("ok: create, select, cancel, tty, signals, input integrity, narrow display, orca start")
