// Package completion provides filesystem, executable and Bash builtin suggestions.
// It never evaluates shell expressions or runs user commands.
package completion

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Engine struct {
	Home    string
	Cwd     string
	Path    string
	Aliases []string
}

var builtins = strings.Fields("alias bg bind break builtin cd command continue declare dirs disown echo enable eval exec exit export false fc fg getopts hash help history jobs kill let local logout mapfile popd printf pushd pwd read readarray readonly return set shift shopt source test times trap true type typeset ulimit umask unalias unset wait")

// token finds the current simple shell word and earlier words in its pipeline
// segment. It handles spaces, single/double quotes and backslash escapes.
func token(left string) (start int, active string, earlier []string, supported bool) {
	var word strings.Builder
	var quote rune
	escaped, inWord := false, false
	start = len(left)
	supported = true
	for i, r := range left {
		if escaped {
			word.WriteRune(r)
			escaped = false
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			if quote == '"' && r == '\\' {
				escaped = true
				continue
			}
			if quote == '"' && (r == '$' || r == '`') {
				supported = false
			}
			word.WriteRune(r)
			continue
		}
		if unicode.IsSpace(r) || strings.ContainsRune("|&;", r) {
			if inWord {
				earlier = append(earlier, word.String())
			}
			if strings.ContainsRune("|&;", r) {
				earlier = nil
			}
			word.Reset()
			inWord = false
			supported = true
			start = i + utf8.RuneLen(r)
			continue
		}
		if !inWord {
			start, inWord = i, true
		}
		switch r {
		case '\\':
			escaped = true
		case '\'', '"':
			quote = r
		case '$', '`', '>', '<', '*', '?', '[', ']', '{', '}', '(', ')':
			supported = false
			word.WriteRune(r)
		default:
			word.WriteRune(r)
		}
	}
	return start, word.String(), earlier, supported && !escaped
}

// escapeWord quotes special characters without preventing intentional ~/ expansion.
func escapeWord(s string, tilde bool) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsSpace(r) || strings.ContainsRune("\\\"'`$&;|<>*?[]{}()!#~", r) {
			if !(tilde && i == 0 && r == '~') {
				b.WriteByte('\\')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

func safe(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}

func (e Engine) commands(prefix string) []string {
	var result []string
	for _, name := range append(append([]string{}, builtins...), e.Aliases...) {
		if strings.HasPrefix(name, prefix) && safe(name) {
			result = append(result, escapeWord(name, false))
		}
	}
	for _, dir := range filepath.SplitList(e.Path) {
		if dir == "" {
			dir = e.Cwd
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(e.Cwd, dir)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			name := ent.Name()
			if !strings.HasPrefix(name, prefix) || !safe(name) {
				continue
			}
			info, err := os.Stat(filepath.Join(dir, name))
			if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
				result = append(result, escapeWord(name, false))
			}
		}
	}
	return result
}

func (e Engine) paths(prefix string, dirOnly, execOnly, tilde bool) []string {
	if strings.HasPrefix(prefix, "-") {
		return nil
	}
	if prefix == "~" && tilde {
		return []string{"~/"}
	}
	slash := strings.LastIndexByte(prefix, '/')
	displayDir, base := prefix[:slash+1], prefix[slash+1:]
	dir := displayDir
	if tilde && strings.HasPrefix(dir, "~/") {
		dir = filepath.Join(e.Home, dir[2:])
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(e.Cwd, dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	result := []string{}
	for _, ent := range entries {
		name := ent.Name()
		if !safe(name) || !strings.HasPrefix(name, base) || (strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if info.IsDir() {
			result = append(result, escapeWord(displayDir+name+"/", tilde))
		} else if !dirOnly && (!execOnly || (info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0)) {
			result = append(result, escapeWord(displayDir+name, tilde))
		}
	}
	return result
}

func uniqueSorted(values []string) []string {
	sort.Strings(values)
	out := []string{}
	for _, value := range values {
		if len(out) == 0 || value != out[len(out)-1] {
			out = append(out, value)
		}
	}
	return out
}

// Complete is a liner WordCompleter. pos is a rune offset.
func (e Engine) Complete(line string, pos int) (head string, candidates []string, tail string) {
	runes := []rune(line)
	if pos < 0 || pos > len(runes) {
		return line, nil, ""
	}
	left, tail := string(runes[:pos]), string(runes[pos:])
	start, prefix, words, ok := token(left)
	head = left[:start]
	if !ok {
		return head, nil, tail
	}
	raw := left[start:]
	tilde := strings.HasPrefix(raw, "~") && (prefix == "~" || strings.HasPrefix(prefix, "~/"))
	command := len(words) == 0 || (len(words) == 1 && (words[0] == "sudo" || words[0] == "command" || words[0] == "builtin"))
	pathLike := strings.Contains(prefix, "/") || tilde
	directory := len(words) > 0 && (words[0] == "cd" || words[0] == "pushd")
	if command && !pathLike {
		candidates = e.commands(prefix)
	} else {
		candidates = e.paths(prefix, directory, command, tilde)
	}
	return head, uniqueSorted(candidates), tail
}

// CompletePath is for prompts containing exactly one literal file path.
func (e Engine) CompletePath(prefix string) []string {
	if prefix == "~" {
		return []string{"~/"}
	}
	i := strings.LastIndexByte(prefix, '/')
	displayDir, base := prefix[:i+1], prefix[i+1:]
	dir := displayDir
	if strings.HasPrefix(dir, "~/") {
		dir = filepath.Join(e.Home, dir[2:])
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(e.Cwd, dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		name := entry.Name()
		if !safe(name) || !strings.HasPrefix(name, base) || (strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if info.IsDir() {
			name += "/"
		}
		out = append(out, displayDir+name)
	}
	return uniqueSorted(out)
}
