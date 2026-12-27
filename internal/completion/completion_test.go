package completion

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"unicode/utf8"
)

func TestCompletion(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"bin", "Projects", "Project files", ".secret", "sub"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []struct {
		name string
		mode os.FileMode
	}{
		{"bin/neovim-test", 0700}, {"bin/neovim-text", 0600}, {"Notes.txt", 0600}, {"sub/run", 0700}, {"sub/noexec", 0600},
	} {
		if err := os.WriteFile(filepath.Join(root, file.name), nil, file.mode); err != nil {
			t.Fatal(err)
		}
	}
	e := Engine{Home: root, Cwd: root, Path: filepath.Join(root, "bin"), Aliases: []string{"neovim-alias"}}
	for _, test := range []struct {
		line, head string
		want       []string
	}{
		{"neovim", "", []string{"neovim-alias", "neovim-test"}},
		{"sudo neovim", "sudo ", []string{"neovim-alias", "neovim-test"}},
		{"echo hi | neovim", "echo hi | ", []string{"neovim-alias", "neovim-test"}},
		{"cd ~/Pro", "cd ", []string{"~/Project\\ files/", "~/Projects/"}},
		{"cd Project\\ f", "cd ", []string{"Project\\ files/"}},
		{"cd \"Project f", "cd ", []string{"Project\\ files/"}},
		{"cd N", "cd ", []string{}},
		{"cat N", "cat ", []string{"Notes.txt"}},
		{"./sub/", "", []string{"./sub/run"}},
		{"cd .s", "cd ", []string{".secret/"}},
		{"cd ~/", "cd ", []string{"~/Project\\ files/", "~/Projects/", "~/bin/", "~/sub/"}},
	} {
		head, got, tail := e.Complete(test.line, utf8.RuneCountInString(test.line))
		if head != test.head || tail != "" || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%q: got %q %#v %q; want %q %#v", test.line, head, got, tail, test.head, test.want)
		}
	}
	if got := e.CompletePath("~/Project f"); !reflect.DeepEqual(got, []string{"~/Project files/"}) {
		t.Fatal(got)
	}
	_, got, _ := e.Complete("cd $HOME/Pro", 12)
	if len(got) != 0 {
		t.Fatal("expanded variable")
	}
}
