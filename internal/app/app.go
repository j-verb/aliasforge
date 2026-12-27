// Package app implements the command-line interface and interactive terminal UI.
package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/j-verb/aliasforge/internal/completion"
	"github.com/j-verb/aliasforge/internal/store"

	"github.com/peterh/liner"
)

const Version = "0.1.3"

func liveSyncActive() bool { return os.Getenv("ALIASFORGE_BASH_WRAPPER") == "1" }

func reload() string {
	if liveSyncActive() {
		return "Verified on disk; Bash will refresh automatically when AliasForge returns."
	}
	return "Verified on disk, but live Bash activation is not detected. Run aliasforge init and open a new Bash terminal once. To load aliases in this terminal now: source ~/.config/aliasforge/aliases.bash"
}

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
  aliasforge backups                 List available alias snapshots
  aliasforge restore FILE|latest     Restore a snapshot (backs up current aliases)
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
	fmt.Printf("Managed alias file: %s\nBash startup file:  %s\nManaged aliases:    %d\nBash integration:   %s\nCurrent shell sync: %s\n", s.Path(), s.RC(), len(aliases), map[bool]string{true: "startup hook present", false: "not enabled (run aliasforge init)"}[enabled], map[bool]string{true: "active", false: "not detected (run aliasforge init, then open a new Bash terminal)"}[liveSyncActive()])
	return nil
}
func backup(s store.Store) error {
	path, err := s.Backup()
	if err == nil {
		fmt.Println("Backup saved:", path)
	}
	return err
}
func listBackups(s store.Store) error {
	items, skipped, err := s.Backups()
	if err != nil {
		return err
	}
	if len(items) == 0 {
		fmt.Println("No valid alias backups found. Use aliasforge backup to create one.")
	}
	for _, b := range items {
		fmt.Printf("%s  %d aliases  %s\n", b.Modified.Format("2006-01-02 15:04:05"), b.Count, b.Path)
	}
	if skipped > 0 {
		fmt.Printf("Skipped %d invalid or unreadable alias backups.\n", skipped)
	}
	return nil
}

func restore(s store.Store, path string) error {
	resolved, err := s.ResolveBackup(path)
	if err != nil {
		return err
	}
	old, err := s.Restore(resolved)
	if err != nil {
		return err
	}
	items, err := s.List()
	if err != nil {
		return err
	}
	fmt.Printf("Restored and verified %d aliases. Previous aliases backed up to: %s\n", len(items), old)
	fmt.Println(reload())
	return nil
}
func importAliases(s store.Store, path string) error {
	if strings.HasPrefix(path, "~/") {
		path = s.Home + path[1:]
	}
	n, err := s.Import(path)
	if err == nil {
		fmt.Printf("Imported %d new aliases. Existing startup definitions are unchanged.\n", n)
		fmt.Println(reload())
	}
	return err
}
func saved(a store.Alias) { fmt.Println("Saved:", store.Definition(a)); fmt.Println(reload()) }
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
	case "init", "disable", "status", "list", "backup", "backups":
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
		case "backups":
			return listBackups(s)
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
		fmt.Println(reload())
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
	s          store.Store
	line       *liner.State
	theme      theme
	notice     string
	noticeType string
}

func (u ui) menu() {
	aliases, err := u.s.List()
	count := "Aliases unavailable"
	if err == nil {
		count = fmt.Sprintf("%d managed aliases", len(aliases))
		if len(aliases) == 1 {
			count = "1 managed alias"
		}
	}
	enabled, err := u.s.Enabled()
	hook := "Bash hook: not enabled"
	if enabled {
		hook = "Live sync: not detected"
		if liveSyncActive() {
			hook = "Live sync: active"
		}
	}
	if err != nil {
		hook = "Bash hook: check status"
	}
	fmt.Println()
	fmt.Print(u.theme.menu(count, hook, enabled && liveSyncActive()))
	if u.notice != "" {
		switch u.noticeType {
		case "ok":
			fmt.Println(u.theme.success("  " + u.notice))
		case "error":
			fmt.Println(u.theme.failure("  " + u.notice))
		default:
			fmt.Println(u.theme.warning("  " + u.notice))
		}
	}
	if enabled && !liveSyncActive() {
		fmt.Println(u.theme.warning("  Live activation not detected. Run aliasforge init, then open a new Bash terminal."))
	}
	fmt.Println(u.theme.note("  Ctrl+C cancel  ·  Ctrl+D exit  ·  q quit"))
}

func (u ui) section(title string) {
	fmt.Println()
	fmt.Println(u.theme.accent(title))
	fmt.Println(u.theme.note(strings.Repeat("─", max(4, min(u.theme.width-2, 48)))))
}

func (u ui) show(filter string) error {
	items, err := u.s.List()
	if err != nil {
		return err
	}
	fmt.Print(u.theme.aliases(items, filter))
	return nil
}

func (u ui) preview(prefix string, a store.Alias) {
	fmt.Println()
	fmt.Println(u.theme.heading(prefix + ": " + store.Definition(a)))
}

func (u ui) refreshNote() {
	if liveSyncActive() {
		fmt.Println(u.theme.note("Verified on disk. Changes go live when you exit."))
	} else {
		fmt.Println(u.theme.warning("Verified on disk; live activation is not detected. Run aliasforge init and open a new Bash terminal once."))
	}
}

func (u *ui) saved(a store.Alias) {
	fmt.Println(u.theme.success("Saved: " + store.Definition(a)))
	u.notice = "Saved and verified: " + a.Name
	u.noticeType = "ok"
	u.refreshNote()
}

func (u *ui) cancel() {
	u.notice = "Cancelled. No changes saved."
	u.noticeType = "warn"
	fmt.Println(u.theme.note(u.notice))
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
	fmt.Println(u.theme.note("  Tab completes commands and paths · Tab twice lists matches."))
	u.line.SetWordCompleter(engine(u.s).Complete)
	return u.line.PromptWithSuggestion("Command: ", initial, utf8.RuneCountInString(initial))
}
func (u ui) confirm(label string) (bool, error) {
	v, err := u.plain(label + " [y/N] ")
	return strings.EqualFold(strings.TrimSpace(v), "y") || strings.EqualFold(strings.TrimSpace(v), "yes"), err
}
func (u *ui) create() error {
	u.section("Create alias")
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
	u.preview("Preview", a)
	yes, err := u.confirm("Save alias?")
	if err != nil {
		return err
	}
	if !yes {
		u.cancel()
		return nil
	}
	if err := u.s.Add(a); err != nil {
		return err
	}
	u.saved(a)
	return nil
}
func (u *ui) edit() error {
	u.section("Edit / rename alias")
	if err := u.show(""); err != nil {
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
	u.preview("Preview", a)
	yes, err := u.confirm("Save changes?")
	if err != nil {
		return err
	}
	if !yes {
		u.cancel()
		return nil
	}
	if err := u.s.Edit(old, a); err != nil {
		return err
	}
	u.saved(a)
	return nil
}
func (u *ui) remove() error {
	u.section("Delete alias")
	if err := u.show(""); err != nil {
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
	u.preview("Delete", a)
	yes, err := u.confirm("Delete alias?")
	if err != nil {
		return err
	}
	if !yes {
		u.cancel()
		return nil
	}
	if err := u.s.Delete(name); err != nil {
		return err
	}
	fmt.Println(u.theme.success("Deleted: " + name))
	u.notice = "Deleted and verified: " + name
	u.noticeType = "ok"
	u.refreshNote()
	return nil
}
func (u *ui) backup() error {
	u.section("Backup aliases")
	path, err := u.s.Backup()
	if err != nil {
		return err
	}
	fmt.Println(u.theme.success("Backup saved: " + path))
	u.notice = "Backup saved. Choose 7 to find and restore it."
	u.noticeType = "ok"
	return nil
}

func (u *ui) restore() error {
	u.section("Restore backup")
	items, skipped, err := u.s.Backups()
	if err != nil {
		return err
	}
	if len(items) == 0 {
		fmt.Println(u.theme.warning("No valid alias backups found. Use menu 6 to create a backup."))
	}
	if skipped > 0 {
		fmt.Printf("  Skipped %d invalid or unreadable alias backups.\n", skipped)
	}
	for i, b := range items {
		fmt.Printf("  %s  %s · %d aliases\n", u.theme.accent(fmt.Sprintf("%2d)", i+1)), b.Modified.Format("2006-01-02 15:04:05"), b.Count)
		fmt.Println(u.theme.note("      " + filepath.Base(b.Path)))
	}
	fmt.Println("  0) Cancel   F) Choose another file")
	var path string
	for {
		choice, err := u.plain("Backup number: ")
		if err != nil {
			return err
		}
		choice = strings.TrimSpace(choice)
		switch strings.ToLower(choice) {
		case "0", "q", "":
			u.cancel()
			return nil
		case "f":
			u.line.SetCompleter(engine(u.s).CompletePath)
			path, err = u.line.Prompt("Backup file (Tab completes): ")
			if err != nil {
				return err
			}
		default:
			n, e := strconv.Atoi(choice)
			if e != nil || n < 1 || n > len(items) {
				fmt.Println(u.theme.warning("Choose a listed backup number, F, or 0."))
				continue
			}
			path = items[n-1].Path
		}
		break
	}
	path, err = u.s.ResolveBackup(path)
	if err != nil {
		return err
	}
	preview, err := u.s.ReadBackup(path)
	if err != nil {
		return err
	}
	fmt.Println(u.theme.heading("Selected: " + filepath.Base(path)))
	fmt.Print(u.theme.aliases(preview, ""))
	if len(preview) == 0 {
		fmt.Println(u.theme.warning("This backup is empty; restoring it removes all managed aliases."))
	}
	yes, err := u.confirm("Replace current aliases with this backup?")
	if err != nil {
		return err
	}
	if !yes {
		u.cancel()
		return nil
	}
	old, err := u.s.Restore(path)
	if err != nil {
		return err
	}
	current, err := u.s.List()
	if err != nil {
		return err
	}
	u.notice = fmt.Sprintf("Restored and verified %d aliases.", len(current))
	u.noticeType = "ok"
	fmt.Println(u.theme.success(u.notice))
	fmt.Println("Previous alias file backed up to:", old)
	u.refreshNote()
	return nil
}
func interactive(s store.Store) error {
	if !liner.TerminalSupported() {
		return errors.New("interactive terminal not supported; run aliasforge --help for commands")
	}
	line := liner.NewLiner()
	defer line.Close()
	line.SetCtrlCAborts(true)
	line.SetTabCompletionStyle(liner.TabPrints)
	u := ui{s: s, line: line, theme: terminalTheme()}
	for {
		u.theme = terminalTheme()
		u.menu()
		choice, err := u.plain("Choose: ")
		if errors.Is(err, io.EOF) || errors.Is(err, liner.ErrPromptAborted) {
			return nil
		}
		if err != nil {
			return err
		}
		u.notice = ""
		u.noticeType = ""
		switch strings.TrimSpace(choice) {
		case "0", "q", "quit", "exit":
			return nil
		case "1":
			err = u.create()
		case "2":
			fmt.Println()
			err = u.show("")
		case "3":
			err = u.edit()
		case "4":
			err = u.remove()
		case "5":
			u.section("Search aliases")
			var filter string
			filter, err = u.plain("Search: ")
			if err == nil {
				err = u.show(filter)
			}
		case "6":
			err = u.backup()
		case "7":
			err = u.restore()
		case "8":
			u.section("Bash integration")
			var yes bool
			yes, err = u.confirm("Add the AliasForge startup hook to ~/.bashrc?")
			if err == nil && yes {
				err = enable(s)
			}
		case "9":
			u.section("Status")
			err = status(s)
		case "10":
			u.section("Import aliases")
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
			fmt.Println(u.theme.warning("Choose a number from 0 to 10."))
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if errors.Is(err, liner.ErrPromptAborted) {
			u.cancel()
			continue
		}
		if err != nil {
			u.notice = "Error: " + err.Error()
			u.noticeType = "error"
			fmt.Fprintln(os.Stderr, u.theme.failure(u.notice))
		}
	}
}
