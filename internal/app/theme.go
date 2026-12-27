package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/j-verb/aliasforge/internal/store"
	"github.com/mattn/go-runewidth"
	"golang.org/x/sys/unix"
)

// theme is deliberately separate from the application logic. The interactive
// UI gets ANSI styling; ordinary commands stay suitable for scripts and pipes.
type theme struct {
	width int
	color bool
	boxes bool
}

func terminalTheme() theme {
	width := 80
	size, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	tty := err == nil
	if tty && size.Col > 0 {
		width = int(size.Col)
	}
	term := os.Getenv("TERM")
	_, noColor := os.LookupEnv("NO_COLOR")
	return theme{width: width, color: tty && term != "dumb" && term != "" && !noColor, boxes: tty && term != "dumb" && term != "" && runewidth.StringWidth("─") == 1}
}

func (t theme) style(code, s string) string {
	if !t.color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (t theme) accent(s string) string  { return t.style("1;36", s) }
func (t theme) heading(s string) string { return t.style("1", s) }
func (t theme) note(s string) string    { return t.style("2", s) }
func (t theme) success(s string) string { return t.style("1;32", s) }
func (t theme) warning(s string) string { return t.style("1;33", s) }
func (t theme) failure(s string) string { return t.style("1;31", s) }

func spaces(n int) string {
	if n < 0 {
		n = 0
	}
	return strings.Repeat(" ", n)
}

func pad(s string, width int) string {
	return s + spaces(width-runewidth.StringWidth(s))
}

type menuItem struct {
	key   string
	label string
}

var manageMenu = []menuItem{
	{"1", "Create alias"},
	{"2", "List aliases"},
	{"3", "Edit / rename"},
	{"4", "Delete alias"},
	{"5", "Search aliases"},
}
var toolsMenu = []menuItem{
	{"6", "Backup aliases"},
	{"7", "Restore backup"},
	{"8", "Enable Bash integration"},
	{"9", "Status"},
	{"10", "Import alias export"},
}

func (t theme) item(m menuItem) string {
	key := fmt.Sprintf("%2s)", m.key)
	return t.accent(key) + " " + m.label
}

func itemWidth(m menuItem) int {
	return 4 + runewidth.StringWidth(m.label)
}

func (t theme) menu(count, hook string, hookEnabled bool) string {
	var b strings.Builder
	// Leave space at the right edge so the terminal never auto-wraps a frame.
	w := min(t.width-2, 76)
	if !t.boxes || w < 36 {
		fmt.Fprintf(&b, "%s  %s\n%s · %s\n\n", t.accent("AliasForge"), "v"+Version, count, hook)
		fmt.Fprintln(&b, t.heading("Manage aliases"))
		for _, m := range manageMenu {
			fmt.Fprintln(&b, t.item(m))
		}
		fmt.Fprintln(&b, t.heading("Tools"))
		for _, m := range toolsMenu {
			fmt.Fprintln(&b, t.item(m))
		}
		fmt.Fprintln(&b, t.item(menuItem{"0", "Exit"}))
		return b.String()
	}

	border := func(s string) string { return t.style("36", s) }
	rule := func(a, z string) string { return border(a + strings.Repeat("─", w-2) + z) }
	row := func(content string, visibleWidth int) {
		fmt.Fprintln(&b, border("│")+" "+content+spaces(w-4-visibleWidth)+" "+border("│"))
	}
	pair := func(left, right, leftStyle, rightStyle string) {
		row(leftStyle+spaces(w-4-runewidth.StringWidth(left)-runewidth.StringWidth(right))+rightStyle, w-4)
	}
	fmt.Fprintln(&b, rule("╭", "╮"))
	pair("AliasForge", "v"+Version, t.accent("AliasForge"), t.note("v"+Version))
	row(t.note("Bash alias manager"), len("Bash alias manager"))
	fmt.Fprintln(&b, rule("├", "┤"))
	hookStyle := t.warning(hook)
	if hookEnabled {
		hookStyle = t.success(hook)
	}
	if runewidth.StringWidth(count)+runewidth.StringWidth(hook)+2 <= w-4 {
		pair(count, hook, t.heading(count), hookStyle)
	} else {
		row(t.heading(count), runewidth.StringWidth(count))
		row(hookStyle, runewidth.StringWidth(hook))
	}
	fmt.Fprintln(&b, rule("├", "┤"))
	inner := w - 4
	if inner >= 60 {
		leftWidth := inner / 2
		row(t.heading("MANAGE ALIASES")+spaces(leftWidth-len("MANAGE ALIASES"))+t.heading("TOOLS"), leftWidth+len("TOOLS"))
		for i, m := range manageMenu {
			n := toolsMenu[i]
			row(t.item(m)+spaces(leftWidth-itemWidth(m))+t.item(n), leftWidth+itemWidth(n))
		}
	} else {
		row(t.heading("MANAGE ALIASES"), len("MANAGE ALIASES"))
		for _, m := range manageMenu {
			row(t.item(m), itemWidth(m))
		}
		row("", 0)
		row(t.heading("TOOLS"), len("TOOLS"))
		for _, m := range toolsMenu {
			row(t.item(m), itemWidth(m))
		}
	}
	fmt.Fprintln(&b, rule("├", "┤"))
	row(t.item(menuItem{"0", "Exit"}), itemWidth(menuItem{"0", "Exit"}))
	fmt.Fprintln(&b, rule("╰", "╯"))
	return b.String()
}

// wrapCells preserves the original text while wrapping at terminal cell widths,
// including wide Unicode characters and combining marks.
func wrapCells(s string, limit int) []string {
	if limit < 2 {
		limit = 2
	}
	var lines []string
	var current strings.Builder
	width := 0
	for _, r := range s {
		n := runewidth.RuneWidth(r)
		if width+n > limit && current.Len() > 0 {
			lines = append(lines, current.String())
			current.Reset()
			width = 0
		}
		current.WriteRune(r)
		width += n
	}
	return append(lines, current.String())
}

// aliases renders a responsive table and never elides a saved command.
func (t theme) aliases(items []store.Alias, filter string) string {
	var b strings.Builder
	var matches []store.Alias
	for _, a := range items {
		if strings.Contains(strings.ToLower(a.Name+" "+a.Command), strings.ToLower(filter)) {
			matches = append(matches, a)
		}
	}
	fmt.Fprintf(&b, "%s\n", t.heading(fmt.Sprintf("Aliases · %d", len(matches))))
	if len(matches) == 0 {
		fmt.Fprintln(&b, t.note("  No matching managed aliases."))
		return b.String()
	}
	width := min(t.width-2, 76)
	if width < 45 {
		for _, a := range matches {
			for _, line := range wrapCells(a.Name, max(2, width-2)) {
				fmt.Fprintln(&b, "  "+t.accent(line))
			}
			for _, line := range wrapCells(a.Command, max(2, width-4)) {
				fmt.Fprintln(&b, "    "+line)
			}
		}
		return b.String()
	}
	nameWidth := len("NAME")
	for _, a := range matches {
		nameWidth = max(nameWidth, runewidth.StringWidth(a.Name))
	}
	nameWidth = min(nameWidth, min(24, width/3))
	commandWidth := width - nameWidth - 4
	fmt.Fprintf(&b, "  %s  %s\n", t.heading(pad("NAME", nameWidth)), t.heading("COMMAND"))
	fmt.Fprintln(&b, "  "+t.note(strings.Repeat("─", width-2)))
	for _, a := range matches {
		names := wrapCells(a.Name, nameWidth)
		commands := wrapCells(a.Command, commandWidth)
		for i := 0; i < max(len(names), len(commands)); i++ {
			var name, cmd string
			if i < len(names) {
				name = names[i]
			}
			if i < len(commands) {
				cmd = commands[i]
			}
			fmt.Fprintf(&b, "  %s  %s\n", t.accent(pad(name, nameWidth)), cmd)
		}
	}
	return b.String()
}
