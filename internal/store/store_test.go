package store

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	return b
}

func TestCRUDAndBackup(t *testing.T) {
	s := Store{Home: t.TempDir()}
	must(t, s.Add(Alias{"ll", "ls -lah"}))
	must(t, s.Add(Alias{"docs", "cd ~/Documents"}))
	if err := s.Add(Alias{"ll", "other"}); err == nil {
		t.Fatal("duplicate accepted")
	}
	backup, err := s.Backup()
	must(t, err)
	must(t, s.Edit("docs", Alias{"projects", "cd ~/Projects"}))
	must(t, s.Delete("ll"))
	list, err := s.List()
	must(t, err)
	if !reflect.DeepEqual(list, []Alias{{"projects", "cd ~/Projects"}}) {
		t.Fatal(list)
	}
	prev, err := s.Restore(backup)
	must(t, err)
	if _, err := os.Stat(prev); err != nil {
		t.Fatal(err)
	}
	list, err = s.List()
	must(t, err)
	if !reflect.DeepEqual(list, []Alias{{"docs", "cd ~/Documents"}, {"ll", "ls -lah"}}) {
		t.Fatal(list)
	}
	info, err := os.Stat(s.Path())
	must(t, err)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
}
func TestQuoteAndBashSourceDoesNotExecuteCommand(t *testing.T) {
	s := Store{Home: t.TempDir()}
	sentinel := filepath.Join(s.Home, "should-not-exist")
	command := "printf '%s\\n' \"$(touch " + sentinel + ")\""
	must(t, s.Add(Alias{"alias", "echo do-not-override-builtin"}))
	must(t, s.Add(Alias{"say", command}))
	must(t, s.Add(Alias{"zlast", "echo all-good"}))
	list, err := s.List()
	must(t, err)
	if list[1].Command != command {
		t.Fatal(list)
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("Bash missing")
	}
	// Source with alias expansion enabled and an existing alias called "builtin".
	cmd := exec.Command(bash, "--noprofile", "--norc", "-O", "expand_aliases", "-c", "\\builtin alias builtin='false'\n\\builtin source \"$1\"\n\\builtin alias say\n\\builtin alias zlast\n", "bash", s.Path())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %s", err, out)
	}
	if !strings.Contains(string(out), "alias zlast='echo all-good'") || !strings.Contains(string(out), "alias say=") {
		t.Fatal(string(out))
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatalf("command ran during source: %v", err)
	}
}
func TestQuoteRoundTrip(t *testing.T) {
	for _, cmd := range []string{"echo 'one'", "echo \"two\"", "echo $HOME", "echo \\\\", "printf '%s' 'é'", "sudo ", "a'\\''b"} {
		m := map[string]string{"x": cmd}
		got, err := decode(encode(m))
		must(t, err)
		if !reflect.DeepEqual(got, m) {
			t.Fatalf("got %#v, want %#v", got, m)
		}
	}
}
func TestValidation(t *testing.T) {
	for _, a := range []Alias{{"bad=name", "ls"}, {"two words", "ls"}, {"-h", "ls"}, {"x", ""}, {"x", "  "}, {"x", "ls\necho x"}, {"x", "a\x1b"}} {
		if Validate(a) == nil {
			t.Fatalf("accepted %#v", a)
		}
	}
}
func TestInitDisableAndCorruption(t *testing.T) {
	s := Store{Home: t.TempDir()}
	original := []byte("# original startup\nalias original='echo old'")
	must(t, os.WriteFile(s.RC(), original, 0640))
	changed, bak, err := s.Init()
	must(t, err)
	if !changed || !bytes.Equal(read(t, bak), original) {
		t.Fatal("bad backup")
	}
	first := read(t, s.RC())
	if !bytes.HasPrefix(first, original) || strings.Count(string(first), Hook) != 1 {
		t.Fatal(string(first))
	}
	changed, bak, err = s.Init()
	must(t, err)
	if changed || bak != "" || !bytes.Equal(first, read(t, s.RC())) {
		t.Fatal("not idempotent")
	}
	enabled, err := s.Enabled()
	must(t, err)
	if !enabled {
		t.Fatal("not enabled")
	}
	info, err := os.Stat(s.RC())
	must(t, err)
	if info.Mode().Perm() != 0640 {
		t.Fatal(info.Mode())
	}
	changed, _, err = s.Disable()
	must(t, err)
	if !changed || !bytes.HasPrefix(read(t, s.RC()), original) || bytes.Contains(read(t, s.RC()), []byte(Begin)) {
		t.Fatal("disable failed")
	}
	must(t, os.WriteFile(s.RC(), []byte(Begin+"\n"), 0640))
	if _, _, err = s.Init(); err == nil {
		t.Fatal("partial marker accepted")
	}
	must(t, os.WriteFile(s.Path(), []byte(Header+"echo unsafe\n"), 0600))
	if err = s.Add(Alias{"x", "ls"}); err == nil {
		t.Fatal("malformed file overwritten")
	}
	if !bytes.Contains(read(t, s.Path()), []byte("echo unsafe")) {
		t.Fatal("data lost")
	}
}
func TestSymlinksRefused(t *testing.T) {
	s := Store{Home: t.TempDir()}
	target := filepath.Join(s.Home, "real-rc")
	must(t, os.WriteFile(target, []byte("# original\n"), 0600))
	must(t, os.Symlink(target, s.RC()))
	if _, _, err := s.Init(); err == nil {
		t.Fatal("symlink rc accepted")
	}
	if string(read(t, target)) != "# original\n" {
		t.Fatal("symlink target modified")
	}
}
func TestConcurrentAdds(t *testing.T) {
	s := Store{Home: t.TempDir()}
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); errs <- s.Add(Alias{fmt.Sprintf("name%d", i), "echo hi"}) }(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(t, err)
	}
	list, err := s.List()
	must(t, err)
	if len(list) != 20 {
		t.Fatal(len(list))
	}
}
func TestImportLiteralBashExport(t *testing.T) {
	s := Store{Home: t.TempDir()}
	export := filepath.Join(s.Home, "export.bash")
	must(t, os.WriteFile(export, []byte(Definition(Alias{"hello", "echo 'hello'"})+"\n"), 0600))
	n, err := s.Import(export)
	must(t, err)
	if n != 1 {
		t.Fatal(n)
	}
	n, err = s.Import(export)
	must(t, err)
	if n != 0 {
		t.Fatal(n)
	}
	must(t, os.WriteFile(export, []byte("alias hello='other'\nalias new='yes'\n"), 0600))
	if _, err = s.Import(export); err == nil {
		t.Fatal("conflict accepted")
	}
	list, err := s.List()
	must(t, err)
	if len(list) != 1 || list[0].Command != "echo 'hello'" {
		t.Fatal(list)
	}
	must(t, os.WriteFile(export, []byte("touch /tmp/never-executed\n"), 0600))
	if _, err = s.Import(export); err == nil {
		t.Fatal("unsafe import accepted")
	}
}

func TestLegacyHookUpgradePreservesAliases(t *testing.T) {
	s := Store{Home: t.TempDir()}
	must(t, s.Add(Alias{"forker", "cd ~/Documents"}))
	original := []byte("# user's Bash startup\nalias existing='echo original'\n" + LegacyHook + "# end of user file\n")
	must(t, os.WriteFile(s.RC(), original, 0640))
	before := read(t, s.Path())
	changed, backup, err := s.Init()
	must(t, err)
	if !changed || !bytes.Equal(read(t, backup), original) {
		t.Fatal("legacy hook was not backed up")
	}
	if !bytes.Equal(read(t, s.RC()), bytes.Replace(original, []byte(LegacyHook), []byte(Hook), 1)) {
		t.Fatal("unexpected Bash configuration change")
	}
	if !bytes.Equal(read(t, s.Path()), before) {
		t.Fatal("managed aliases changed during migration")
	}
	if !bytes.Equal(read(t, s.Integration()), integrationScript) {
		t.Fatal("integration script missing")
	}
	changed, backup, err = s.Init()
	must(t, err)
	if changed || backup != "" {
		t.Fatal("repeated init was not idempotent")
	}
}

func TestIntegrationFileProtection(t *testing.T) {
	s := Store{Home: t.TempDir()}
	must(t, os.MkdirAll(s.Dir(), 0700))
	must(t, os.WriteFile(s.Integration(), []byte("# user file"), 0600))
	if _, _, err := s.Init(); err == nil {
		t.Fatal("user integration file overwritten")
	}
	if string(read(t, s.Integration())) != "# user file" {
		t.Fatal("user file changed")
	}
}

func TestBackupDiscoveryAndRecovery(t *testing.T) {
	s := Store{Home: t.TempDir()}
	must(t, s.Add(Alias{"forker", "cd ~/Documents"}))
	first, err := s.Backup()
	must(t, err)
	must(t, s.Add(Alias{"ll", "ls -lah"}))
	second, err := s.Backup()
	must(t, err)
	// Make ordering deterministic without relying on FS timestamp resolution.
	must(t, os.Chtimes(first, time.Unix(100, 0), time.Unix(100, 0)))
	must(t, os.Chtimes(second, time.Unix(200, 0), time.Unix(200, 0)))
	must(t, os.WriteFile(filepath.Join(s.BackupDir(), "bashrc-original.bak"), []byte("# Bash startup"), 0600))
	must(t, os.WriteFile(filepath.Join(s.BackupDir(), "aliases-invalid.bak"), []byte("not a backup"), 0600))
	items, skipped, err := s.Backups()
	must(t, err)
	if len(items) != 2 || skipped != 1 || items[0].Path != second || items[0].Count != 2 {
		t.Fatalf("unexpected backups: %#v, %d", items, skipped)
	}
	path, err := s.ResolveBackup("latest")
	must(t, err)
	if path != second {
		t.Fatalf("resolved %q, want %q", path, second)
	}
	path, err = s.ResolveBackup(filepath.Base(first))
	must(t, err)
	if path != first {
		t.Fatalf("resolved %q, want %q", path, first)
	}
	// A corrupted managed file is not a blocker to restoring a valid backup.
	corrupt := []byte("# old file accidentally edited\n")
	must(t, os.WriteFile(s.Path(), corrupt, 0600))
	previous, err := s.Restore(first)
	must(t, err)
	if !bytes.Equal(read(t, previous), corrupt) {
		t.Fatal("original corrupt file not preserved")
	}
	aliases, err := s.List()
	must(t, err)
	if !reflect.DeepEqual(aliases, []Alias{{"forker", "cd ~/Documents"}}) {
		t.Fatalf("bad restore: %v", aliases)
	}
}

func TestPriorIntegrationUpgrade(t *testing.T) {
	s := Store{Home: t.TempDir()}
	must(t, s.Add(Alias{"forker", "cd ~/Documents"}))
	old := bytes.Replace(integrationScript, []byte("ALIASFORGE_BASH_WRAPPER=1 "), nil, 1)
	if fmt.Sprintf("%x", sha256.Sum256(old)) != previousIntegrationHash {
		t.Fatal("old integration fixture mismatch")
	}
	must(t, os.WriteFile(s.Integration(), old, 0600))
	must(t, os.WriteFile(s.RC(), []byte(Hook), 0600))
	changed, backup, err := s.Init()
	must(t, err)
	if !changed || backup != "" {
		t.Fatal("integration script not migrated without touching .bashrc")
	}
	if !bytes.Equal(read(t, s.Integration()), integrationScript) {
		t.Fatal("new integration missing")
	}
	entries, err := os.ReadDir(s.BackupDir())
	must(t, err)
	found := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "integration-") && bytes.Equal(read(t, filepath.Join(s.BackupDir(), entry.Name())), old) {
			found = true
		}
	}
	if !found {
		t.Fatal("original integration not backed up")
	}
	aliases, err := s.List()
	must(t, err)
	if len(aliases) != 1 || aliases[0].Name != "forker" {
		t.Fatal("user aliases modified by update")
	}
}
