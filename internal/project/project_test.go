package project

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// tree creates folders (ending in /) and files under a new folder.
func tree(t *testing.T, entries map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range entries {
		path := filepath.Join(root, filepath.FromSlash(name))
		var err error
		if strings.HasSuffix(name, "/") {
			err = os.MkdirAll(path, 0o700)
		} else {
			text = strings.ReplaceAll(text, "ROOT", filepath.ToSlash(root))
			err = errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestNames(t *testing.T) {
	root := tree(t, map[string]string{
		"shop/.git/":                    "",
		"shop/web/src/":                 "",
		"shop/vendor/kit/.git":          "gitdir: ../../.git/modules/kit\n",
		"trees/topic/.git":              "gitdir: ROOT/shop/.git/worktrees/topic\n",
		"trees/relative/.git":           "gitdir: ../../shop/.git/worktrees/relative\n",
		"trees/network/.git":            "gitdir: //host/share/remote/.git/worktrees/x\n",
		"trees/odd/.git":                "something else",
		"shop/.claude/worktrees/live/":  "",
		"notes/drafts/":                 "",
		"code/users/auth/.git/":         "",
		"person/.git/":                  "",
		"person/documents/":             "",
		"trees/of-person/.git":          "gitdir: ROOT/person/.git/worktrees/of-person\n",
		"scratch/clone/.git/":           "",
		"scratch/tree/.git":             "gitdir: ROOT/shop/.git/worktrees/tree\n",
		"deep/.claude/worktrees/x/.git": "gitdir: ROOT/shop/.git/worktrees/x\n",
	})
	at := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	finder := New(at("person"), at("scratch"))
	cases := []struct {
		name string
		of   func(string) string
		path string
		want string
	}{
		{"a file of a repository", finder.OfFile, "shop/web/src/app.ts", "shop"},
		{"a file in a folder that is gone", finder.OfFile, "shop/removed/deeper/a.ts", "shop"},
		{"a submodule goes by its own folder", finder.OfFile, "shop/vendor/kit/a.go", "kit"},
		{"a linked working tree goes by its repository", finder.OfFile, "trees/topic/a.go", "shop"},
		{"a relative link of a working tree", finder.OfFile, "trees/relative/a.go", "shop"},
		{"a repository on the network is named from the text", finder.OfFile, "trees/network/a.go", "remote"},
		{"an unknown .git file", finder.OfDir, "trees/odd", "odd"},
		{"a working tree inside the repository", finder.OfFile, "shop/.claude/worktrees/live/a.go", "shop"},
		{"a removed working tree", finder.OfDir, "gone-repo/.claude/worktrees/x/sub", "gone-repo"},
		{"a removed working tree of the other kind", finder.OfFile, "gone-repo/.worktrees/x/a.go", "gone-repo"},
		{"an existing tree under a marker", finder.OfDir, "deep/.claude/worktrees/x", "shop"},
		{"a folder outside any repository", finder.OfDir, "notes/drafts", "drafts"},
		{"a file outside any repository", finder.OfFile, "notes/drafts/a.md", ""},
		{"the home folder", finder.OfDir, "person", ""},
		{"a file of a repository in the home folder", finder.OfFile, "person/documents/a.md", ""},
		{"a folder under a home repository goes by itself", finder.OfDir, "person/documents", "documents"},
		{"a working tree of a home repository", finder.OfFile, "trees/of-person/a.go", ""},
		{"a repository under a folder of the project called users", finder.OfFile, "code/users/auth/a.go", "auth"},
		{"a temporary folder", finder.OfDir, "scratch", ""},
		{"a repository in a temporary folder", finder.OfFile, "scratch/clone/a.go", ""},
		{"a working tree in a temporary folder", finder.OfFile, "scratch/tree/a.go", "shop"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.of(at(c.path)); got != c.want {
				t.Errorf("%s: got %q, want %q", c.path, got, c.want)
			}
		})
	}
}

func TestOnlyLocalFullPathsAreTouched(t *testing.T) {
	cases := []string{
		`\\host\share\repo\a.go`, `//host/share/repo/a.go`, `\/host/share/a.go`, `/\host/share/a.go`, `\\?\UNC\host\share\a.go`,
		`\\.\pipe\x`, `\??\UNC\host\share\a.go`, `repo\a.go`, `./a.go`, `C:a.go`, `~/a.go`, "", "/a\x00b",
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, `\repo\a.go`, `/c/repo/a.go`)
	}
	finder := New("")
	for _, path := range cases {
		if local(path) {
			t.Errorf("%q would be looked at on disk", path)
		}
		if file, dir := finder.OfFile(path), finder.OfDir(path); file != "" || dir != "" {
			t.Errorf("%q got names %q and %q", path, file, dir)
		}
	}
}

func TestHomeFoldersAreNeverNamed(t *testing.T) {
	volume := filepath.VolumeName(t.TempDir()) + string(filepath.Separator)
	cases := []struct {
		path string
		want string
	}{
		{"Users/nobody-here", ""},
		{"home/nobody-here", ""},
		{"mnt/c/Users/nobody-here", ""},
		{"Users/nobody-here/work-here", "work-here"},
	}
	finder := New("")
	for _, c := range cases {
		if got := finder.OfDir(volume + filepath.FromSlash(c.path)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.path, got, c.want)
		}
	}
}

func TestRootsAndOddNames(t *testing.T) {
	root := tree(t, map[string]string{"a/": ""})
	volume := filepath.VolumeName(root) + string(filepath.Separator)
	finder := New("")
	if got := finder.OfDir(volume); got != "" {
		t.Errorf("the root of a drive got the name %q", got)
	}
	long := strings.Repeat("ż", 80)
	if got := finder.OfDir(filepath.Join(root, long)); got != strings.Repeat("ż", 64) {
		t.Errorf("a long name was not cut to 64 characters: %q", got)
	}
	if got := finder.OfDir(filepath.Join(root, "a\tb\x01c")); got != "abc" {
		t.Errorf("control characters stayed in %q", got)
	}
}
