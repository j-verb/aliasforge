// Package app implements the command-line interface and interactive terminal UI.
package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/j-verb/aliasforge/internal/completion"
	"github.com/j-verb/aliasforge/internal/store"

	"github.com/peterh/liner"
)

const Version = "0.1.1"
const reload = "Saved changes activate automatically when you return to an integrated Bash shell. If integration is not active, run aliasforge init and open a new Bash terminal."

const usage = `AliasForge — manage your Bash aliases

Usage:
  aliasforge                         Interactive builder (Tab completion)
  aliasforge init                    Enable aliases from ~/.bashrc (backs it up)
  aliasforge disable                 Remove the startup hook (keeps aliases)
  aliasforge add NAME 'COMMAND'      Create an alias
  aliasforge edit NAME 'COMMAND'     Change an alias command
  aliasforge rename OLD NEW          Rename an alias
  aliasforge delete NAME             Delete an alias
  aliasforge list                    List managed aliases
  aliasforge search TEXT             Find aliases by name or command
  aliasforge import FILE             Import a Bash alias -p export
  aliasforge backup                  Save a snapshot
  aliasforge restore FILE            Restore a snapshot (backs up current aliases)
  aliasforge status                  Show configuration paths and integration
  aliasforge complete 'PREFIX'       Show interactive command/path suggestions
  aliasforge --help                  Show this help
  aliasforge --version               Show version

Quote the entire command so your shell passes it literally, e.g.:
  aliasforge add projects 'cd ~/Projects'
  aliasforge add ll 'ls -lah'
`

func require(args []string, n int, example string) error {
	if len(args) != n {
		return fmt.Errorf("usage: aliasforge %s", example)
	}
	return nil
}
func show(s store.Store, filter string) error {
	aliases, err := s.List()
	if err != nil {
		return err
	}
	n := 0
	for _, a := range aliases {
		if !strings.Contains(strings.ToLower(a.Name+" "+a.Command), strings.ToLower(filter)) {
			continue
		}
		fmt.Printf("  %-18s %s\n", a.Name, a.Command)
		n++
	}
	if n == 0 {
		fmt.Println("  No matching managed aliases.")
	}
	return nil
}
func lookup(s store.Store, name string) (store.Alias, error) {
	aliases, err := s.List()
	if err != nil {
		return store.Alias{}, err
	}
	for _, a := range aliases {
		if a.Name == name {
			return a, nil
		}
	}
	return store.Alias{}, fmt.Errorf("alias %q not found", name)
}
func enable(s store.Store) error {
	changed, backup, err := s.Init()
	if err != nil {
		return err
	}
	if changed {
		fmt.Println("Enabled Bash integration.")
	} else {
		fmt.Println("Bash integration is already enabled.")
	}
	if backup != "" {
		fmt.Println("Original .bashrc backup:", backup)
	}
	fmt.Println("Open a new Bash terminal once to activate automatic refresh.")
	return nil
}
func disable(s store.Store) error {
	changed, backup, err := s.Disable()
	if err != nil {
		return err
	}
	if changed {
		fmt.Println("Startup hook removed; managed aliases preserved.")
	} else {
		fmt.Println("Startup hook is not enabled.")
	}
	if backup != "" {
		fmt.Println("Original .bashrc backup:", backup)
	}
	fmt.Println("Open a new Bash terminal to see the change.")
	return nil
}
func status(s store.Store) error {
	enabled, err := s.Enabled()
	if err != nil {
		return err
	}
	aliases, err := s.List()
	if err != nil {
		return err
	}
	fmt.Printf("Managed alias file: %s\nBash startup file:  %s\nManaged aliases:    %d\nBash integration:  %s\n", s.Path(), s.RC(), len(aliases), map[bool]string{true: "enabled", false: "not enabled (run aliasforge init)"}[enabled])
	return nil
}
func backup(s store.Store) error {
	path, err := s.Backup()
	if err == nil {
		fmt.Println("Backup saved:", path)
	}
	return err
}
func restore(s store.Store, path string) error {
	if strings.HasPrefix(path, "~/") {
		path = s.Home + path[1:]
	}
	old, err := s.Restore(path)
	if err == nil {
		fmt.Println("Restored. Previous aliases backed up to:", old)
		fmt.Println(reload)
	}
	return err
}
func importAliases(s store.Store, path string) error {
	if strings.HasPrefix(path, "~/") {
		path = s.Home + path[1:]
	}
	n, err := s.Import(path)
	if err == nil {
		fmt.Printf("Imported %d new aliases. Existing startup definitions are unchanged.\n", n)
		fmt.Println(reload)
	}
	return err
}
func saved(a store.Alias) { fmt.Println("Saved:", store.Definition(a)); fmt.Println(reload) }
func engine(s store.Store) completion.Engine {
	cwd, _ := os.Getwd()
	aliases, _ := s.List()
	names := make([]string, 0, len(aliases))
	for _, a := range aliases {
		names = append(names, a.Name)
	}
	return completion.Engine{Home: s.Home, Cwd: cwd, Path: os.Getenv("PATH"), Aliases: names}
}

func Run(s store.Store, args []string) error {
	if len(args) == 0 {
		return interactive(s)
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Print(usage)
	case "version", "--version", "-v":
		fmt.Println("AliasForge", Version)
	case "init", "disable", "status", "list", "backup":
		if err := require(args, 1, args[0]); err != nil {
			return err
		}
		switch args[0] {
		case "init":
			return enable(s)
		case "disable":
			return disable(s)
		case "status":
			return status(s)
		case "list":
			return show(s, "")
		case "backup":
			return backup(s)
		}
	case "add", "edit":
		if err := require(args, 3, args[0]+" NAME 'COMMAND'"); err != nil {
			return err
		}
		a := store.Alias{Name: args[1], Command: args[2]}
		var err error
		if args[0] == "add" {
			err = s.Add(a)
		} else {
			err = s.Edit(a.Name, a)
		}
		if err != nil {
			return err
		}
		saved(a)
	case "rename":
		if err := require(args, 3, "rename OLD NEW"); err != nil {
			return err
		}
		a, err := lookup(s, args[1])
		if err != nil {
			return err
		}
		a.Name = args[2]
		if err := s.Edit(args[1], a); err != nil {
			return err
		}
		saved(a)
	case "delete":
		if err := require(args, 2, "delete NAME"); err != nil {
			return err
		}
		if err := s.Delete(args[1]); err != nil {
			return err
		}
		fmt.Println("Deleted:", args[1])
		fmt.Println(reload)
	case "search":
		if err := require(args, 2, "search TEXT"); err != nil {
			return err
		}
		return show(s, args[1])
	case "import":
		if err := require(args, 2, "import FILE"); err != nil {
			return err
		}
		return importAliases(s, args[1])
	case "restore":
		if err := require(args, 2, "restore FILE"); err != nil {
			return err
		}
		return restore(s, args[1])
	case "complete":
		if err := require(args, 2, "complete 'PREFIX'"); err != nil {
			return err
		}
		head, candidates, tail := engine(s).Complete(args[1], utf8.RuneCountInString(args[1]))
		for _, candidate := range candidates {
			fmt.Println(head + candidate + tail)
		}
	default:
		return fmt.Errorf("unknown command %q; run aliasforge --help", args[0])
	}
	return nil
}

type ui struct {
	s    store.Store
	line *liner.State
}

func (u ui) plain(label string) (string, error) {
	u.line.SetWordCompleter(nil)
	return u.line.Prompt(label)
}
func (u ui) name(label string, existing bool) (string, error) {
	u.line.SetWordCompleter(nil)
	if existing {
		names := engine(u.s).Aliases
		u.line.SetCompleter(func(prefix string) []string {
			var result []string
			for _, name := range names {
				if strings.HasPrefix(name, prefix) {
					result = append(result, name)
				}
			}
			return result
		})
	}
	v, err := u.line.Prompt(label)
	return strings.TrimSpace(v), err
}
func (u ui) command(initial string) (string, error) {
	fmt.Println("  Tab completes executables and paths; press Tab twice to list matches.")
	u.line.SetWordCompleter(engine(u.s).Complete)
	return u.line.PromptWithSuggestion("Command: ", initial, utf8.RuneCountInString(initial))
}
func (u ui) confirm(label string) (bool, error) {
	v, err := u.plain(label + " [y/N] ")
	return strings.EqualFold(strings.TrimSpace(v), "y") || strings.EqualFold(strings.TrimSpace(v), "yes"), err
}
func (u ui) create() error {
	name, err := u.name("Alias name: ", false)
	if err != nil {
		return err
	}
	cmd, err := u.command("")
	if err != nil {
		return err
	}
	a := store.Alias{Name: name, Command: cmd}
	if err := store.Validate(a); err != nil {
		return err
	}
	fmt.Println("Preview:", store.Definition(a))
	yes, err := u.confirm("Save alias?")
	if err != nil || !yes {
		return err
	}
	if err := u.s.Add(a); err != nil {
		return err
	}
	saved(a)
	return nil
}
func (u ui) edit() error {
	if err := show(u.s, ""); err != nil {
		return err
	}
	old, err := u.name("Alias to edit (Tab completes): ", true)
	if err != nil {
		return err
	}
	a, err := lookup(u.s, old)
	if err != nil {
		return err
	}
	u.line.SetWordCompleter(nil)
	name, err := u.line.PromptWithSuggestion("Alias name: ", a.Name, utf8.RuneCountInString(a.Name))
	if err != nil {
		return err
	}
	cmd, err := u.command(a.Command)
	if err != nil {
		return err
	}
	a = store.Alias{Name: strings.TrimSpace(name), Command: cmd}
	if err := store.Validate(a); err != nil {
		return err
	}
	fmt.Println("Preview:", store.Definition(a))
	yes, err := u.confirm("Save changes?")
	if err != nil || !yes {
		return err
	}
	if err := u.s.Edit(old, a); err != nil {
		return err
	}
	saved(a)
	return nil
}
func (u ui) remove() error {
	if err := show(u.s, ""); err != nil {
		return err
	}
	name, err := u.name("Alias to delete (Tab completes): ", true)
	if err != nil {
		return err
	}
	a, err := lookup(u.s, name)
	if err != nil {
		return err
	}
	fmt.Println("Delete:", store.Definition(a))
	yes, err := u.confirm("Delete alias?")
	if err != nil || !yes {
		return err
	}
	if err := u.s.Delete(name); err != nil {
		return err
	}
	fmt.Println("Deleted:", name)
	fmt.Println(reload)
	return nil
}
func (u ui) restore() error {
	fmt.Println("  Backups are in", u.s.Dir()+"/backups")
	u.line.SetCompleter(engine(u.s).CompletePath)
	path, err := u.line.Prompt("Backup file (Tab completes): ")
	if err != nil {
		return err
	}
	yes, err := u.confirm("Replace managed aliases with this backup?")
	if err != nil || !yes {
		return err
	}
	return restore(u.s, path)
}
func interactive(s store.Store) error {
	if !liner.TerminalSupported() {
		return errors.New("interactive terminal not supported; run aliasforge --help for commands")
	}
	line := liner.NewLiner()
	defer line.Close()
	line.SetCtrlCAborts(true)
	line.SetTabCompletionStyle(liner.TabPrints)
	fmt.Printf("\n=== AliasForge %s ===\n", Version)
	fmt.Println("Bash alias manager | Ctrl+C cancels a prompt; Ctrl+D exits.")
	u := ui{s: s, line: line}
	for {
		fmt.Println("\n  1) Create alias       5) Search aliases\n  2) List aliases       6) Backup aliases\n  3) Edit / rename      7) Restore backup\n  4) Delete alias       8) Enable Bash integration\n  9) Status            10) Import alias export\n  0) Exit")
		choice, err := u.plain("Choose: ")
		if errors.Is(err, io.EOF) || errors.Is(err, liner.ErrPromptAborted) {
			return nil
		}
		if err != nil {
			return err
		}
		switch strings.TrimSpace(choice) {
		case "0", "q", "quit", "exit":
			return nil
		case "1":
			err = u.create()
		case "2":
			err = show(s, "")
		case "3":
			err = u.edit()
		case "4":
			err = u.remove()
		case "5":
			var filter string
			filter, err = u.plain("Search: ")
			if err == nil {
				err = show(s, filter)
			}
		case "6":
			err = backup(s)
		case "7":
			err = u.restore()
		case "8":
			var yes bool
			yes, err = u.confirm("Add the AliasForge startup hook to ~/.bashrc?")
			if err == nil && yes {
				err = enable(s)
			}
		case "9":
			err = status(s)
		case "10":
			fmt.Println("Create an export in your Bash terminal using: alias -p > ~/aliases-export.bash")
			u.line.SetCompleter(engine(u.s).CompletePath)
			var path string
			path, err = u.line.Prompt("Export file (Tab completes): ")
			if err == nil {
				var yes bool
				yes, err = u.confirm("Import aliases?")
				if err == nil && yes {
					err = importAliases(s, path)
				}
			}
		default:
			fmt.Println("Choose a number from 0 to 10.")
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if errors.Is(err, liner.ErrPromptAborted) {
			fmt.Println("Cancelled.")
			continue
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
		}
	}
}
