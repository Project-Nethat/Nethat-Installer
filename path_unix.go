//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const (
	pathBegin = "# >>> Readwire PATH >>>"
	pathEnd   = "# <<< Readwire PATH <<<"
)

func addToPath(dirs []string, binDir string) {
	home, err := os.UserHomeDir()
	if err != nil {
		statusWarn("Cannot determine home directory for $PATH update.")
		return
	}
	var clean []string
	for _, d := range dirs {
		if abs, err := filepath.Abs(d); err == nil {
			clean = append(clean, abs)
		}
	}
	exportLine := `export PATH="` + strings.Join(clean, ":") + `:$PATH"`
	block := "\n" + pathBegin + "\n" + exportLine + "\n" + pathEnd + "\n"
	re := regexp.MustCompile(`(?s)\n?` + regexp.QuoteMeta(pathBegin) + `.*?` + regexp.QuoteMeta(pathEnd) + `\n?`)

	for _, name := range []string{".bashrc", ".zshrc", ".profile", ".bash_profile"} {
		p := filepath.Join(home, name)
		_, statErr := os.Stat(p)
		createZsh := (runtime.GOOS == "darwin" && name == ".zshrc")
		if os.IsNotExist(statErr) && name != ".bashrc" && !createZsh {
			continue
		}
		raw, _ := os.ReadFile(p)
		txt := string(raw)
		if strings.Contains(txt, pathBegin) {
			txt = re.ReplaceAllString(txt, block)
		} else {
			txt += block
		}
		if err := os.WriteFile(p, []byte(txt), 0o644); err == nil {
			statusOK("Updated " + p)
		}
	}

	if binDir != "" {
		target := filepath.Join(binDir, "readwire")
		if _, err := os.Stat(target); err == nil {
			link := "/usr/local/bin/readwire"
			_ = os.Remove(link)
			if err := os.Symlink(target, link); err == nil {
				statusOK("Linked " + link + " -> " + target)
			}
		}
	}
	if self, err := os.Executable(); err == nil {
		link := "/usr/local/bin/readwire-installer"
		_ = os.Remove(link)
		if err := os.Symlink(self, link); err == nil {
			statusOK("Linked " + link + " -> " + self)
		}
	}
}

func removeFromPath(_ string) {
	home, err := os.UserHomeDir()
	if err == nil {
		re := regexp.MustCompile(`(?s)\n?` + regexp.QuoteMeta(pathBegin) + `.*?` + regexp.QuoteMeta(pathEnd) + `\n?`)
		for _, name := range []string{".bashrc", ".zshrc", ".profile"} {
			p := filepath.Join(home, name)
			raw, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			txt := string(raw)
			if strings.Contains(txt, pathBegin) {
				cleaned := re.ReplaceAllString(txt, "\n")
				if err := os.WriteFile(p, []byte(cleaned), 0o644); err == nil {
					statusOK("Removed Readwire PATH block from " + p)
				}
			}
		}
	}
	for _, link := range []string{"/usr/local/bin/readwire", "/usr/local/bin/readwire-installer"} {
		if fi, err := os.Lstat(link); err == nil && (fi.Mode()&os.ModeSymlink) != 0 {
			if os.Remove(link) == nil {
				statusOK("Removed symlink " + link)
			}
		}
	}
}
