// Package store owns AliasForge's managed Bash file and startup integration.
package store

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const Header = "# Managed by AliasForge. Use aliasforge to make changes.\n"
const Begin = "# >>> AliasForge >>>"
const End = "# <<< AliasForge <<<"
const LegacyHook = Begin + "\n" +
	"if [ -f \"$HOME/.config/aliasforge/aliases.bash\" ]; then\n" +
	"    \\builtin source \"$HOME/.config/aliasforge/aliases.bash\"\n" +
	"fi\n" + End + "\n"

//go:embed integration.bash
var integrationScript []byte

const Hook = Begin + "\n" +
	"if [ -f \"$HOME/.config/aliasforge/integration.bash\" ]; then\n" +
	"    \\builtin source \"$HOME/.config/aliasforge/integration.bash\"\n" +
	"fi\n" + End + "\n"

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

type Alias struct {
	Name, Command string
}

type Store struct {
	Home string
}

func (s Store) Dir() string         { return filepath.Join(s.Home, ".config", "aliasforge") }
func (s Store) Path() string        { return filepath.Join(s.Dir(), "aliases.bash") }
func (s Store) Integration() string { return filepath.Join(s.Dir(), "integration.bash") }
func (s Store) RC() string          { return filepath.Join(s.Home, ".bashrc") }

func Validate(a Alias) error {
	if !namePattern.MatchString(a.Name) {
		return errors.New("alias name must start with a letter, digit or underscore and contain only letters, digits, _, . or -")
	}
	if strings.TrimSpace(a.Command) == "" {
		return errors.New("command cannot be empty")
	}
	if !utf8.ValidString(a.Command) || strings.ContainsFunc(a.Command, unicode.IsControl) {
		return errors.New("command must be valid single-line text without control characters")
	}
	return nil
}

// Quote embeds literal text inside a Bash single-quoted word.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
func Definition(a Alias) string { return "alias " + a.Name + "=" + Quote(a.Command) }

const managedPrefix = "\\builtin alias -- "

func sorted(m map[string]string) []Alias {
	out := make([]Alias, 0, len(m))
	for name, command := range m {
		out = append(out, Alias{name, command})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func encode(m map[string]string) []byte {
	var b strings.Builder
	b.WriteString(Header)
	for _, a := range sorted(m) {
		b.WriteString(managedPrefix + a.Name + "=" + Quote(a.Command))
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func decode(data []byte) (map[string]string, error) {
	if !bytes.HasPrefix(data, []byte(Header)) {
		return nil, errors.New("not an AliasForge-generated alias file")
	}
	return parseDefinitions(strings.TrimPrefix(string(data), Header), managedPrefix)
}

func parseDefinitions(text, prefix string) (map[string]string, error) {
	m := make(map[string]string)
	for i, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(strings.TrimPrefix(line, prefix), "=")
		if !strings.HasPrefix(line, prefix) || !ok || len(value) < 2 {
			return nil, fmt.Errorf("unrecognized managed alias on line %d; file not changed", i+1)
		}
		command := strings.ReplaceAll(value[1:len(value)-1], "'\\''", "'")
		a := Alias{name, command}
		if Quote(command) != value || Validate(a) != nil {
			return nil, fmt.Errorf("invalid managed alias on line %d; file not changed", i+1)
		}
		if _, exists := m[name]; exists {
			return nil, fmt.Errorf("duplicate alias %q on line %d", name, i+1)
		}
		m[name] = command
	}
	return m, nil
}

// Never follow a final-component symlink when reading or replacing owned files.
func readRegular(path string) ([]byte, os.FileMode, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, fmt.Errorf("%s is not a regular file (symlinks are not modified)", path)
	}
	b, err := os.ReadFile(path)
	return b, info.Mode().Perm(), err
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace non-regular file %s", path)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".aliasforge-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = f.Chmod(mode); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (s Store) withLock(fn func() error) error {
	if err := os.MkdirAll(s.Dir(), 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(s.Dir(), ".lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	return fn()
}

func (s Store) load() (map[string]string, error) {
	data, _, err := readRegular(s.Path())
	if os.IsNotExist(err) {
		return make(map[string]string), nil
	}
	if err != nil {
		return nil, err
	}
	return decode(data)
}

func (s Store) List() ([]Alias, error) {
	m, err := s.load()
	if err != nil {
		return nil, err
	}
	return sorted(m), nil
}

func (s Store) change(fn func(map[string]string) error) error {
	return s.withLock(func() error {
		m, err := s.load()
		if err != nil {
			return err
		}
		if err = fn(m); err != nil {
			return err
		}
		return atomicWrite(s.Path(), encode(m), 0600)
	})
}

func (s Store) Add(a Alias) error {
	if err := Validate(a); err != nil {
		return err
	}
	return s.change(func(m map[string]string) error {
		if _, exists := m[a.Name]; exists {
			return fmt.Errorf("alias %q already exists; use edit", a.Name)
		}
		m[a.Name] = a.Command
		return nil
	})
}

func (s Store) Edit(old string, a Alias) error {
	if err := Validate(a); err != nil {
		return err
	}
	return s.change(func(m map[string]string) error {
		if _, exists := m[old]; !exists {
			return fmt.Errorf("alias %q not found", old)
		}
		if _, exists := m[a.Name]; old != a.Name && exists {
			return fmt.Errorf("alias %q already exists", a.Name)
		}
		delete(m, old)
		m[a.Name] = a.Command
		return nil
	})
}

func (s Store) Delete(name string) error {
	return s.change(func(m map[string]string) error {
		if _, exists := m[name]; !exists {
			return fmt.Errorf("alias %q not found", name)
		}
		delete(m, name)
		return nil
	})
}

func (s Store) snapshot(prefix string, data []byte) (string, error) {
	dir := filepath.Join(s.Dir(), "backups")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, prefix+"-"+time.Now().Format("20060102-150405")+"-*.bak")
	if err != nil {
		return "", err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func (s Store) Backup() (path string, err error) {
	err = s.withLock(func() error {
		m, err := s.load()
		if err != nil {
			return err
		}
		path, err = s.snapshot("aliases", encode(m))
		return err
	})
	return
}

func (s Store) Restore(path string) (previous string, err error) {
	data, _, err := readRegular(path)
	if err != nil {
		return "", err
	}
	m, err := decode(data)
	if err != nil {
		return "", err
	}
	err = s.withLock(func() error {
		if current, err := s.load(); err != nil {
			return err
		} else if previous, err = s.snapshot("before-restore", encode(current)); err != nil {
			return err
		}
		return atomicWrite(s.Path(), encode(m), 0600)
	})
	return
}

// hookBlock recognizes both the original and current exact startup blocks.
// Partial or manually modified markers are rejected rather than duplicated.
func hookBlock(rc []byte) (string, error) {
	text := string(rc)
	b, e := strings.Count(text, Begin), strings.Count(text, End)
	if b == 0 && e == 0 {
		return "", nil
	}
	if b == 1 && e == 1 {
		for _, hook := range []string{Hook, LegacyHook} {
			if strings.Contains(text, hook) {
				return hook, nil
			}
		}
	}
	return "", errors.New("existing AliasForge startup marker is incomplete or modified; inspect ~/.bashrc manually")
}

func (s Store) ensureIntegration() error {
	path := s.Integration()
	data, _, err := readRegular(path)
	if os.IsNotExist(err) {
		return atomicWrite(path, integrationScript, 0600)
	}
	if err != nil {
		return err
	}
	if !bytes.Equal(data, integrationScript) {
		return errors.New("existing integration.bash was modified; refusing to overwrite it")
	}
	return nil
}

func (s Store) Enabled() (bool, error) {
	rc, _, err := readRegular(s.RC())
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	hook, err := hookBlock(rc)
	return hook != "", err
}

// Init creates the managed file if necessary and appends one idempotent hook.
// Backup contains the original .bashrc bytes, if one existed.
func (s Store) Init() (changed bool, backup string, err error) {
	err = s.withLock(func() error {
		rc, mode, err := readRegular(s.RC())
		missing := os.IsNotExist(err)
		if missing {
			rc, mode = nil, 0600
		} else if err != nil {
			return err
		}
		hook, err := hookBlock(rc)
		if err != nil {
			return err
		}
		if _, _, err := readRegular(s.Path()); os.IsNotExist(err) {
			if err := atomicWrite(s.Path(), encode(map[string]string{}), 0600); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else if _, err := s.load(); err != nil {
			return err
		}
		if err := s.ensureIntegration(); err != nil {
			return err
		}
		if hook == Hook {
			return nil
		}
		if !missing {
			backup, err = s.snapshot("bashrc", rc)
			if err != nil {
				return err
			}
		}
		var data []byte
		if hook == LegacyHook {
			data = bytes.Replace(rc, []byte(LegacyHook), []byte(Hook), 1)
		} else {
			data = append([]byte(nil), rc...)
			if len(data) > 0 && data[len(data)-1] != '\n' {
				data = append(data, '\n')
			}
			data = append(data, '\n')
			data = append(data, Hook...)
		}
		if err = atomicWrite(s.RC(), data, mode); err != nil {
			return err
		}
		changed = true
		return nil
	})
	return
}

// Disable removes only the exact managed startup block and preserves aliases.
func (s Store) Disable() (changed bool, backup string, err error) {
	err = s.withLock(func() error {
		rc, mode, err := readRegular(s.RC())
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		hook, err := hookBlock(rc)
		if err != nil || hook == "" {
			return err
		}
		backup, err = s.snapshot("bashrc", rc)
		if err != nil {
			return err
		}
		if err = atomicWrite(s.RC(), bytes.Replace(rc, []byte(hook), nil, 1), mode); err != nil {
			return err
		}
		changed = true
		return nil
	})
	return
}

// Import reads the literal output of Bash alias -p, never executes it.
// The import is all-or-nothing; conflicting managed names are rejected.
func (s Store) Import(path string) (n int, err error) {
	data, _, err := readRegular(path)
	if err != nil {
		return 0, err
	}
	incoming, err := parseDefinitions(string(data), "alias ")
	if err != nil {
		return 0, err
	}
	err = s.change(func(m map[string]string) error {
		for name, cmd := range incoming {
			if previous, exists := m[name]; exists && previous != cmd {
				return fmt.Errorf("alias %q conflicts with a managed alias; import cancelled", name)
			}
		}
		for name, cmd := range incoming {
			if _, exists := m[name]; !exists {
				m[name] = cmd
				n++
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}
