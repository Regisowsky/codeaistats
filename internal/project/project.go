// Package project names the git repository a path belongs to, by the name of its root folder. The paths come from transcripts and
// are not trusted: only full local paths are looked at, and nothing but .git files is read.
package project

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

const (
	maxName    = 64
	maxPath    = 4096
	maxGitFile = 4096
)

// Folders that hold linked working trees of the repository they are in.
var worktreeMarkers = []string{"/.claude/worktrees/", "/.worktrees/"}

// Finder resolves paths and remembers the answer for each folder. It is not safe for concurrent use.
type Finder struct {
	home string
	temp []string
	// The answers of repository and name by folder.
	repos, names map[string]string
}

// New returns a finder that never names the home folder or anything inside the temporary folders.
func New(home string, temp ...string) *Finder {
	return &Finder{home: home, temp: temp, repos: map[string]string{}, names: map[string]string{}}
}

// System returns a finder for the folders of this computer.
func System() *Finder {
	home, _ := os.UserHomeDir()
	temp := []string{os.TempDir()}
	if runtime.GOOS != "windows" {
		temp = append(temp, "/tmp", "/private/tmp")
	}
	return New(home, temp...)
}

// OfFile returns the repository that holds a file, or "".
func (f *Finder) OfFile(path string) string {
	if !local(path) {
		return ""
	}
	return f.repository(filepath.Dir(filepath.Clean(path)))
}

// OfDir returns the repository that holds a working folder, else the name of the folder itself, or "".
func (f *Finder) OfDir(path string) string {
	if !local(path) {
		return ""
	}
	dir := filepath.Clean(path)
	if name := f.repository(dir); name != "" {
		return name
	}
	return f.name(dir)
}

// Key is the form in which two names are compared.
func Key(name string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(name)
	}
	return name
}

// local reports whether a path is a full path on a drive or file system of this computer. A network path is never touched, since
// opening one can send the sign-in data of the person to another computer.
func local(path string) bool {
	separator := func(c byte) bool { return c == '/' || c == '\\' }
	if len(path) > maxPath || strings.ContainsRune(path, 0) || len(path) > 1 && separator(path[0]) && separator(path[1]) {
		return false
	}
	if runtime.GOOS != "windows" {
		return strings.HasPrefix(path, "/")
	}
	return len(path) > 2 && (path[0]|0x20) >= 'a' && (path[0]|0x20) <= 'z' && path[1] == ':' && separator(path[2])
}

// repository walks up from a folder to the closest one with .git.
func (f *Finder) repository(dir string) string {
	if name, known := f.repos[dir]; known {
		return name
	}
	var name string
	if repo, gone := removedWorktree(dir); gone {
		name = f.name(repo)
	} else if info, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
		name = f.name(owner(dir, info))
	} else if parent := filepath.Dir(dir); parent != dir {
		name = f.repository(parent)
	}
	f.repos[dir] = name
	return name
}

// removedWorktree returns the folder that held a linked working tree which no longer exists.
func removedWorktree(dir string) (string, bool) {
	slashed := filepath.ToSlash(dir)
	for _, marker := range worktreeMarkers {
		before, after, found := strings.Cut(slashed, marker)
		if !found {
			continue
		}
		tree, _, _ := strings.Cut(after, "/")
		if _, err := os.Lstat(filepath.FromSlash(before + marker + tree)); os.IsNotExist(err) {
			return filepath.Clean(filepath.FromSlash(before + "/")), true
		}
	}
	return "", false
}

// owner returns the folder of the repository: for a linked working tree the main one, else the folder with .git.
func owner(dir string, info fs.FileInfo) string {
	if !info.Mode().IsRegular() {
		return dir
	}
	file, err := os.Open(filepath.Join(dir, ".git"))
	if err != nil {
		return dir
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxGitFile))
	if err != nil {
		return dir
	}
	first, _, _ := strings.Cut(string(raw), "\n")
	target, found := strings.CutPrefix(strings.TrimSpace(first), "gitdir:")
	if !found {
		return dir
	}
	target = strings.ReplaceAll(strings.TrimSpace(target), `\`, "/")
	at := strings.LastIndex(target, "/.git/worktrees/")
	if at < 0 {
		return dir
	}
	repo := filepath.FromSlash(target[:at])
	if !filepath.IsAbs(repo) && !strings.HasPrefix(target, "/") {
		repo = filepath.Join(dir, repo)
	}
	return repo
}

// name returns the clean name of a folder that may be a project, or "".
func (f *Finder) name(dir string) string {
	name, known := f.names[dir]
	if !known {
		name = f.clean(dir)
		f.names[dir] = name
	}
	return name
}

func (f *Finder) clean(dir string) string {
	if f.excluded(dir) {
		return ""
	}
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, filepath.Base(dir))
	if runes := []rune(name); len(runes) > maxName {
		name = string(runes[:maxName])
	}
	if name == "." || name == ".." {
		return ""
	}
	return name
}

// excluded reports folders whose name is never sent: a root, a home folder, whose name is the name of the user, and temporary ones.
func (f *Finder) excluded(dir string) bool {
	parent := filepath.Dir(dir)
	if parent == dir || holdsHomes(parent) {
		return true
	}
	if f.home != "" && same(dir, f.home) {
		return true
	}
	for {
		for _, temp := range f.temp {
			if same(dir, temp) {
				return true
			}
		}
		if parent = filepath.Dir(dir); parent == dir {
			return false
		}
		dir = parent
	}
}

// holdsHomes reports the folders systems keep home folders in, such as C:\Users, /home or /mnt/c/Users, also for paths written
// on another computer.
func holdsHomes(dir string) bool {
	if base := filepath.Base(dir); !strings.EqualFold(base, "users") && !strings.EqualFold(base, "home") {
		return false
	}
	root := func(d string) bool { return filepath.Dir(d) == d }
	above := filepath.Dir(dir)
	return root(above) || filepath.Base(filepath.Dir(above)) == "mnt" && root(filepath.Dir(filepath.Dir(above)))
}

// same compares two folders by their text and, when both exist on this computer, by the file system.
func same(dir, other string) bool {
	if Key(filepath.Clean(dir)) == Key(filepath.Clean(other)) {
		return true
	}
	if !local(dir) || !local(other) {
		return false
	}
	a, err := os.Stat(dir)
	if err != nil {
		return false
	}
	b, err := os.Stat(other)
	return err == nil && os.SameFile(a, b)
}
