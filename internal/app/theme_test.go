package app

import (
	"regexp"
	"strings"
	"testing"

	"github.com/j-verb/aliasforge/internal/store"
	"github.com/mattn/go-runewidth"
)

var ansiStyle = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func noStyle(value string) string {
	return ansiStyle.ReplaceAllString(value, "")
}

func TestMenuLayoutAtTerminalWidths(t *testing.T) {
	for _, width := range []int{38, 48, 64, 66, 80, 100, 160} {
		for _, color := range []bool{false, true} {
			th := theme{width: width, color: color, boxes: true}
			menu := th.menu("42 managed aliases", "Bash hook: not enabled", false)
			for _, label := range []string{"AliasForge", "v" + Version, "42 managed aliases", "Bash hook: not enabled", "Create alias", "Enable Bash integration", "Import alias export", "Exit"} {
				if !strings.Contains(noStyle(menu), label) {
					t.Errorf("width %d: missing %q", width, label)
				}
			}
			for _, line := range strings.Split(strings.TrimRight(noStyle(menu), "\n"), "\n") {
				if runewidth.StringWidth(line) > width-2 {
					t.Errorf("width %d: overlong line %q", width, line)
				}
			}
			if strings.Contains(menu, "\x1b[") != color {
				t.Errorf("width %d: color mismatch", width)
			}
			if width >= 66 {
				// Check layout structurally rather than requiring a specific gap.
				pairFound := false
				for _, line := range strings.Split(noStyle(menu), "\n") {
					if strings.Contains(line, "MANAGE ALIASES") && strings.Contains(line, "TOOLS") {
						pairFound = true
					}
				}
				if !pairFound {
					t.Errorf("width %d: missing two-column header", width)
				}
			}
		}
	}
}

func TestMenuFallback(t *testing.T) {
	menu := theme{width: 24, color: false, boxes: false}.menu("1 managed alias", "Bash hook: enabled", true)
	if strings.ContainsAny(menu, "╭╮╰╯│") || strings.Contains(menu, "\x1b[") || !strings.Contains(menu, "10) Import alias export") {
		t.Fatalf("unexpected plain menu: %s", menu)
	}
}

func TestAliasTableWidthAndFilter(t *testing.T) {
	items := []store.Alias{
		{Name: "a-very-long-alias-name", Command: "echo " + strings.Repeat("資料", 40)},
		{Name: "forker", Command: "cd ~/Documents"},
	}
	for _, width := range []int{28, 42, 60, 100} {
		th := theme{width: width, color: true, boxes: true}
		got := noStyle(th.aliases(items, ""))
		for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
			if runewidth.StringWidth(line) > width-2 {
				t.Errorf("width %d: line too long: %q", width, line)
			}
		}
		if strings.Count(got, "資料") != 40 { // Some pairs may straddle a wrap; verify individual runes too.
			if strings.Count(got, "資") != 40 || strings.Count(got, "料") != 40 {
				t.Errorf("width %d: command content lost", width)
			}
		}
		if !strings.Contains(got, "forker") {
			t.Errorf("width %d: alias missing", width)
		}
		if filtered := noStyle(th.aliases(items, "documents")); !strings.Contains(filtered, "Aliases · 1") || strings.Contains(filtered, "a-very-long") {
			t.Errorf("unexpected filtered aliases: %s", filtered)
		}
	}
}
