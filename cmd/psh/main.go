package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/leonlee233/PolarSkillsHub/internal/psh"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "psh:", err)
		os.Exit(1)
	}
}

const usage = `PolarSkillsHub · private skill libraries for Claude Code, Codex and DSH

  psh init [REMOTE]                  Connect a private Git library (no argument: wizard)
  psh doctor                         Check local setup without contacting the remote
  psh update                         Check recent GitHub releases; no download or install
  psh scan [--agent AGENT]           Discover local skill paths, without uploading
  psh save PATH [--profile NAME]     Commit one skill and push (profile: default)
  psh profile [NAME SKILL...]        List profiles or replace a profile's membership
  psh list [--profile NAME]          Browse the local library
  psh search QUERY                   Search names, descriptions and instructions
  psh show SKILL                     Read one SKILL.md
  psh sync                           Fast-forward the library, not installations
  psh track [SKILL...] --agent AGENT --profile NAME  Link matching saved sources
  psh untrack SKILL...               Disconnect links or dismiss local candidates
  psh watch [--once]                 Sync linked sources continuously or once
  psh service start|stop|status      Manage the optional macOS login watcher
  psh notify PATH                    Sync one linked edit or record a local candidate
  psh push                           Publish pending local commits
  psh install SKILL... --agent AGENT Add or refresh individual installations
  psh use PROFILE --agent AGENT      Replace this target's PSH-managed set
  psh remove SKILL --agent AGENT     Uninstall an unchanged managed skill
  psh status [--agent AGENT]         Inspect Git, links, candidates and installations
  psh version                        Print the build version

  --agent claude|codex|dsh  Codex writes to .agents, also visible to DSH.
  --project DIR             Use a Git project root instead of your home directory.
  --dry-run                 Preview save, profile, install, use, remove, track, notify, untrack or service.
  --local                   Save/profile: commit without pushing.
  --update                  Save: allow replacement of an existing skill.
  --root DIR                Library path (PSH_ROOT or ~/.psh/library).
`

type command struct {
	min, max int
	flags    string
}

var commands = map[string]command{
	"init": {0, 1, ""}, "doctor": {0, 0, ""}, "update": {0, 0, ""},
	"scan": {0, 0, "agent project"}, "list": {0, 0, "profile"}, "search": {1, -1, "profile"}, "show": {1, 1, ""},
	"sync": {0, 0, ""}, "push": {0, 0, ""}, "save": {1, 1, "profile dry-run local update"}, "profile": {0, -1, "dry-run local"},
	"track": {0, -1, "profile agent dry-run"}, "untrack": {1, -1, "dry-run"},
	"watch": {0, 0, "once"}, "service": {1, 1, "dry-run"},
	"notify":  {1, 1, "dry-run"},
	"install": {1, -1, "agent project dry-run"}, "use": {1, 1, "agent project dry-run"}, "remove": {1, 1, "agent project dry-run"}, "status": {0, 0, "agent project"},
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		return nil
	}
	name := args[0]
	if name == "version" || name == "--version" {
		fmt.Println("psh", psh.Version)
		return nil
	}
	spec, ok := commands[name]
	if !ok {
		return fmt.Errorf("unknown command %q; see psh help", name)
	}
	c := psh.Context{Root: os.Getenv("PSH_ROOT")}
	once := false
	var pos []string
	for i := 1; i < len(args); i++ {
		a := args[i]
		if a == "-h" || a == "--help" {
			fmt.Print(usage)
			return nil
		}
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
			continue
		}
		key := strings.TrimPrefix(a, "--")
		if !strings.HasPrefix(a, "--") || !strings.Contains(" root "+spec.flags+" ", " "+key+" ") || strings.ContainsAny(key, " \t") {
			return fmt.Errorf("unknown option for %s: %s", name, a)
		}
		switch key {
		case "once":
			once = true
		case "dry-run":
			c.DryRun = true
		case "local":
			c.Local = true
		case "update":
			c.Update = true
		case "root", "profile", "agent", "project":
			i++
			if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("%s requires a value", a)
			}
			switch key {
			case "root":
				c.Root = args[i]
			case "profile":
				c.Profile = args[i]
			case "agent":
				c.Agent = args[i]
			case "project":
				c.Project = args[i]
			}
		default:
			return fmt.Errorf("invalid option: %s", a)
		}
	}
	if len(pos) < spec.min || (spec.max >= 0 && len(pos) > spec.max) || name == "profile" && len(pos) == 1 {
		return fmt.Errorf("wrong argument count for %s; see psh help", name)
	}
	if c.Agent != "" && c.Agent != "claude" && c.Agent != "codex" && c.Agent != "dsh" {
		return errors.New("expected --agent claude, codex or dsh")
	}
	if name == "update" {
		return psh.Update()
	}
	if c.Root == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		c.Root = filepath.Join(h, ".psh", "library")
	}
	var err error
	c.Root, err = filepath.Abs(c.Root)
	if err != nil {
		return err
	}
	switch name {
	case "doctor":
		return psh.Doctor(c)
	case "watch":
		return psh.Watch(c, once)
	case "service":
		if pos[0] == "start" && !c.DryRun {
			if err := psh.CheckTracking(c); err != nil {
				return err
			}
		}
		return psh.Service(c, pos[0])
	case "init":
		if len(pos) == 0 {
			if info, err := os.Stdin.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
				return errors.New("use psh init REMOTE outside an interactive terminal")
			}
			return initWizard(c, os.Stdin, githubAPI)
		}
		return psh.Init(c, pos[0])
	case "scan":
		return psh.Scan(c)
	case "list":
		return psh.List(c, "")
	case "search":
		return psh.List(c, strings.Join(pos, " "))
	case "show":
		return psh.Show(c, pos[0])
	case "status":
		return psh.Status(c)
	case "profile":
		if len(pos) == 0 {
			return psh.Profiles(c)
		}
	}
	if !c.DryRun {
		unlock, err := c.Lock()
		if err != nil {
			return err
		}
		defer unlock()
	}
	switch name {
	case "track":
		return psh.Track(c, pos)
	case "untrack":
		return psh.Untrack(c, pos)
	case "notify":
		return psh.Notify(c, pos[0])
	case "save":
		return psh.Save(c, pos[0])
	case "push":
		return psh.Push(c)
	case "sync":
		return psh.Sync(c)
	case "profile":
		c.Profile = pos[0]
		return psh.SetProfile(c, pos[1:])
	case "use":
		c.Profile = pos[0]
		return psh.Install(c, nil, true, "")
	case "install":
		return psh.Install(c, pos, false, "")
	case "remove":
		return psh.Install(c, nil, false, pos[0])
	}
	return errors.New("unhandled command")
}
