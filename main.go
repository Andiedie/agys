// Command agys launches independent Antigravity CLI profiles.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const version = "0.7.0"
const usage = `agys — run Antigravity CLI profiles side by side

  agys                              choose a profile in a terminal
  agys NAME [--] [AGY_ARGS...]       run an existing profile
  agys --profile NAME [AGY_ARGS...] select explicitly, even for a reserved name
  agys NAME -r UUID [--force]       resume here or move one local conversation
       --resume UUID and --conversation=UUID also work
       --force discards a duplicate in NAME when one other profile has the ID
  agys add NAME [--no-browser]      create a profile and start agy login
  agys orca enable|sync|status|disable
                                   manage Orca terminal Agent hooks
  agys orca start [--profile NAME]  Orca command entry; the profile may come from
       [AGY_ARGS...]                --model MODEL@NAME[:resume], or a first prompt
                                    line [agys-profile=NAME [resume=PROFILE|UUID]]
                                    :resume continues this workspace's latest
                                    conversation in that profile
  agys ls [--json] | agys list      list local credential files (offline)
  agys rm NAME                      confirm removal of all local profile data
  agys doctor                       check the client and profile storage
  agys --help | --version

Examples: agys work models     agys --profile work -p 'Review this project'
Credentials are stored as files in ~/.agys. Keep that directory private.`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "agys:", err)
		os.Exit(2)
	}
}

func run(args []string) error {
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help":
			fmt.Println(usage)
			return nil
		case "--version":
			fmt.Println("agys", version)
			return nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) || strings.Contains(home+"/", "/../") {
		return errors.New("HOME must be an absolute path without .. components")
	}
	root := filepath.Join(home, ".agys")
	if len(args) == 0 {
		name, create, err := choose(root)
		if err != nil || name == "" {
			return err
		}
		if create {
			return launch(root, name, []string{"login"}, true)
		}
		return launch(root, name, nil, false)
	}
	switch args[0] {
	case "doctor":
		if len(args) != 1 {
			return errors.New("usage: agys doctor")
		}
		return doctor(root)
	case "ls", "list":
		asJSON := len(args) == 2 && args[1] == "--json"
		if len(args) != 1 && !asJSON {
			return errors.New("usage: agys ls [--json]")
		}
		return list(root, asJSON)
	case "add":
		if len(args) < 2 || len(args) > 3 || len(args) == 3 && args[2] != "--no-browser" {
			return errors.New("usage: agys add NAME [--no-browser]")
		}
		return launch(root, args[1], append([]string{"login"}, args[2:]...), true)
	case "orca":
		return orcaCLI(root, args[1:])
	case "rm":
		if len(args) != 2 || !validName(args[1]) {
			return errors.New("usage: agys rm NAME")
		}
		return remove(root, args[1])
	case "--profile":
		args = args[1:]
		if len(args) == 0 {
			return errors.New("--profile needs a name")
		}
	default:
		args[0] = strings.TrimPrefix(args[0], "--profile=")
	}
	name := args[0]
	args = args[1:]
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	return launch(root, name, args, false)
}
