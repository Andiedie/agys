package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

const orcaProfilePrefix = "[agys-profile="

type orcaStartOptions struct {
	profile          string
	directiveProfile string
	directiveResume  string
	directiveFound   bool
	modelProfile     string
	modelResume      bool
	// Set when the arguments already say which conversation to open.
	namesConversation bool
	conversationID    string
	promptProvided    bool
	args              []string
}

// splitModelProfile splits MODEL@PROFILE[:resume]. Orca passes a model id
// through unchanged, also to another computer, and can restart a session with
// the same arguments, so the suffix states what the session is, not a one-off
// move: running it twice gives the same result.
func splitModelProfile(value string) (model, profile string, resume, found bool, err error) {
	model, spec, found := strings.Cut(value, "@")
	if !found {
		return value, "", false, false, nil
	}
	profile, action, hasAction := strings.Cut(spec, ":")
	if model == "" || !validName(profile) || hasAction && action != "resume" {
		return "", "", false, false, fmt.Errorf("invalid model %q: use MODEL@PROFILE or MODEL@PROFILE:resume", value)
	}
	return model, profile, hasAction, true, nil
}

func splitOrcaProfileDirective(prompt string) (profile, resume, rest string, found bool, err error) {
	if !strings.HasPrefix(prompt, "[agys-profile") {
		return "", "", "", false, nil
	}
	if !strings.HasPrefix(prompt, orcaProfilePrefix) {
		return "", "", "", false, errors.New("invalid [agys-profile=NAME] directive on the first prompt line")
	}
	end := strings.Index(prompt, "]")
	if end < len(orcaProfilePrefix) {
		return "", "", "", false, errors.New("invalid [agys-profile=NAME] directive on the first prompt line")
	}
	inner := prompt[len(orcaProfilePrefix):end]
	if strings.ContainsAny(inner, "\r\n") {
		return "", "", "", false, errors.New("invalid [agys-profile=NAME] directive: it must occupy the entire first prompt line")
	}
	fields := strings.Fields(inner)
	if len(fields) == 0 || len(fields) > 2 {
		return "", "", "", false, errors.New("invalid [agys-profile=NAME] directive: expected optional resume=NAME or resume=UUID on the first line")
	}
	profile = fields[0]
	if !validName(profile) {
		return "", "", "", false, fmt.Errorf("invalid [agys-profile=NAME] directive: invalid profile name %q", profile)
	}
	if len(fields) == 2 {
		token := fields[1]
		if !strings.HasPrefix(token, "resume=") || token == "resume=" {
			return "", "", "", false, errors.New("invalid [agys-profile=NAME] directive: expected optional resume=NAME or resume=UUID on the first line")
		}
		resume = strings.TrimPrefix(token, "resume=")
		if !validID(resume) && !validName(resume) {
			return "", "", "", false, fmt.Errorf("invalid resume target %q: use a profile name or complete lowercase conversation UUID", resume)
		}
	}
	tail := prompt[end+1:]
	switch {
	case tail == "":
		rest = ""
	case strings.HasPrefix(tail, "\r\n"):
		rest = tail[2:]
	case strings.HasPrefix(tail, "\n"):
		rest = tail[1:]
	default:
		return "", "", "", false, errors.New("invalid [agys-profile=NAME] directive: it must occupy the entire first prompt line")
	}
	return profile, resume, rest, true, nil
}

func isPromptFlag(key string) bool {
	return key == "prompt-interactive" || key == "i"
}

func parseOrcaStartArgs(args []string) (orcaStartOptions, error) {
	var opts orcaStartOptions
	rest := args
	if len(rest) > 0 {
		switch {
		case rest[0] == "--profile":
			if len(rest) < 2 || rest[1] == "" {
				return opts, errors.New("--profile needs a profile name")
			}
			opts.profile = rest[1]
			rest = rest[2:]
		case strings.HasPrefix(rest[0], "--profile="):
			opts.profile = strings.TrimPrefix(rest[0], "--profile=")
			if opts.profile == "" {
				return opts, errors.New("--profile needs a profile name")
			}
			rest = rest[1:]
		}
	}
	if opts.profile != "" && !validName(opts.profile) {
		return opts, fmt.Errorf("invalid profile name %q", opts.profile)
	}

	out := make([]string, 0, len(rest))
	end := false
	promptSeen := false
	values := valueFlags()
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if end {
			out = append(out, arg)
			continue
		}
		if arg == "--" {
			out = append(out, arg)
			end = true
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			out = append(out, arg)
			continue
		}
		trimmed := strings.TrimLeft(arg, "-")
		key, value, inline := strings.Cut(trimmed, "=")
		key = strings.ReplaceAll(key, "_", "-")
		if isPromptFlag(key) {
			if promptSeen {
				return opts, errors.New("multiple --prompt-interactive options are not supported")
			}
			promptSeen = true
			flag := arg
			if cut := strings.Index(flag, "="); cut >= 0 {
				flag = flag[:cut]
			}
			if !inline {
				if i+1 >= len(rest) {
					return opts, errors.New("--prompt-interactive needs a prompt value")
				}
				i++
				value = rest[i]
			}
			if value != "" {
				opts.promptProvided = true
			}
			directive, resume, remaining, found, err := splitOrcaProfileDirective(value)
			if err != nil {
				return opts, err
			}
			if found {
				opts.directiveProfile = directive
				opts.directiveResume = resume
				opts.directiveFound = true
			}
			if found && remaining == "" {
				// The directive alone was the prompt; launch agy interactively.
				continue
			}
			if found {
				out = append(out, flag, remaining)
			} else if inline {
				out = append(out, arg)
			} else {
				out = append(out, arg, value)
			}
			continue
		}
		if key == "model" && (inline || i+1 < len(rest)) {
			if !inline {
				i++
				value = rest[i]
			}
			model, profile, resume, found, err := splitModelProfile(value)
			if err != nil {
				return opts, err
			}
			if found {
				if opts.modelProfile != "" {
					return opts, errors.New("only one --model may name a profile")
				}
				opts.modelProfile, opts.modelResume = profile, resume
			}
			if inline {
				flag, _, _ := strings.Cut(arg, "=")
				out = append(out, flag+"="+model)
			} else {
				out = append(out, arg, model)
			}
			continue
		}
		switch key {
		case "c", "continue":
			opts.namesConversation = true
		case "r", "resume", "conversation":
			opts.namesConversation = true
			id := value
			if !inline && i+1 < len(rest) {
				id = rest[i+1]
			}
			if validID(id) {
				opts.conversationID = id
			}
		}
		out = append(out, arg)
		if values[key] && !inline && i+1 < len(rest) {
			i++
			out = append(out, rest[i])
		}
	}
	opts.args = out
	return opts, nil
}

func resolveOrcaStartProfile(root string, opts orcaStartOptions) (string, bool, error) {
	if opts.directiveFound && opts.modelProfile != "" && opts.directiveProfile != opts.modelProfile {
		return "", false, fmt.Errorf("the prompt selects profile %q but --model selects %q", opts.directiveProfile, opts.modelProfile)
	}
	selected := ""
	switch {
	case opts.directiveFound:
		selected = opts.directiveProfile
	case opts.modelProfile != "":
		selected = opts.modelProfile
	default:
		selected = opts.profile
	}
	if selected != "" {
		if !validName(selected) {
			return "", false, fmt.Errorf("invalid profile name %q", selected)
		}
		return selected, false, nil
	}
	// A restarted session may name only its conversation: open it where it is.
	if opts.conversationID != "" {
		name, err := conversationProfile(root, opts.conversationID)
		if err != nil {
			return "", false, err
		}
		if name == "" {
			return "", false, fmt.Errorf("conversation %s not found in local profiles", opts.conversationID)
		}
		return name, false, nil
	}
	if opts.promptProvided {
		return "", false, errors.New("Orca passed an initial prompt without a profile; use --model MODEL@NAME, a [agys-profile=NAME] first line, or agys orca start --profile NAME")
	}
	name, err := chooseExisting(root)
	if err != nil {
		return "", false, err
	}
	if name == "" {
		return "", true, nil
	}
	return name, false, nil
}

func orcaProfileHookStatus(root, name string, src orcaHookSource) (string, error) {
	settings, hooks, _, _, err := profileHookMaps(root, name)
	if err != nil {
		return "", err
	}
	return profileHooksStatus(settings, hooks, src, nil), nil
}

// Stale means only Orca-managed hooks differ from the current Orca source,
// which is exactly what sync is allowed to replace. Refresh it before launch;
// missing and conflicting hooks still need the user to run agys orca sync.
func ensureOrcaProfileReady(root, name string) error {
	state, err := loadOrcaState(root)
	if err != nil {
		return err
	}
	if !state.Enabled {
		return errors.New("Orca integration is not enabled; run agys orca enable")
	}
	src, err := loadOrcaHooks(root)
	if err != nil {
		return fmt.Errorf("Orca hooks unavailable: %w", err)
	}
	status, err := orcaProfileHookStatus(root, name, src)
	if err != nil {
		return err
	}
	if status == "current" {
		return nil
	}
	if status != "stale" {
		return fmt.Errorf("Orca hooks for profile %q are %s; run agys orca sync", name, status)
	}
	written, err := syncOrcaProfiles(root, []string{name}, src)
	if err != nil {
		return fmt.Errorf("refresh stale Orca hooks for profile %q: %w", name, err)
	}
	status, err = orcaProfileHookStatus(root, name, src)
	if err != nil {
		return err
	}
	if status != "current" {
		return fmt.Errorf("Orca hooks for profile %q are %s after refresh; run agys orca sync", name, status)
	}
	if written > 0 {
		fmt.Fprintf(os.Stderr, "agys: refreshed Orca hooks for profile %q\n", name)
	}
	return nil
}

// Orca runs the Antigravity Command for its settings version probe. That one
// query goes to agy unchanged (same argv and environment) so it does not pick a
// Profile or force file-token storage over a native Keychain login.
func isOrcaVersionProbe(args []string) bool {
	return len(args) == 1 && args[0] == "--version"
}

func orcaStart(root string, args []string) error {
	if len(args) > 0 && args[0] == "acp" {
		return errors.New("ACP is not supported by agys orca start (Orca Chat and Antigravity model discovery are unsupported)")
	}
	if isOrcaVersionProbe(args) {
		bin, err := agyPath()
		if err != nil {
			return err
		}
		return syscall.Exec(bin, append([]string{bin}, args...), os.Environ())
	}
	opts, err := parseOrcaStartArgs(args)
	if err != nil {
		return err
	}
	name, canceled, err := resolveOrcaStartProfile(root, opts)
	if err != nil {
		return err
	}
	if canceled {
		return nil
	}
	if err := ensureOrcaProfileReady(root, name); err != nil {
		return err
	}
	if opts.directiveResume != "" {
		workspace, err := os.Getwd()
		if err != nil {
			return err
		}
		id, err := resolveOrcaResume(root, opts.directiveResume, workspace)
		if err != nil {
			return err
		}
		opts.args = append([]string{"--conversation=" + id}, opts.args...)
	} else if opts.modelResume && !opts.namesConversation {
		workspace, err := os.Getwd()
		if err != nil {
			return err
		}
		id, err := latestWorkspaceConversation(root, workspace)
		if err != nil {
			return err
		}
		// No conversation yet: there is nothing to continue, so start one.
		if id != "" {
			opts.args = append([]string{"--conversation=" + id}, opts.args...)
		}
	}
	return launchProfile(root, name, opts.args, false, true)
}
