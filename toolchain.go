package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// discoverSearchDirs returns OS-specific toolchain directories that may hold
// gcc, make, git, python3-config, and headers even when not yet in $PATH.
func discoverSearchDirs() []string {
	var dirs []string
	addIfDir := func(p string) {
		if p == "" {
			return
		}
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			dirs = append(dirs, p)
		}
	}

	switch runtime.GOOS {
	case "windows":
		home, _ := os.UserHomeDir()
		localApp := os.Getenv("LOCALAPPDATA")
		pf := os.Getenv("ProgramFiles")
		candidates := []string{
			`C:\msys64\mingw64\bin`,
			`C:\msys64\ucrt64\bin`,
			`C:\msys64\usr\bin`,
			`C:\tools\msys64\mingw64\bin`,
			`C:\tools\msys64\usr\bin`,
			`C:\mingw64\bin`,
			`C:\ProgramData\chocolatey\bin`,
			`C:\Program Files\Git\cmd`,
			`C:\Program Files\Git\bin`,
		}
		if pf != "" {
			candidates = append(candidates, filepath.Join(pf, "Git", "cmd"), filepath.Join(pf, "Git", "bin"))
		}
		if localApp != "" {
			candidates = append(candidates, filepath.Join(localApp, "Programs", "Git", "cmd"))
		}
		if home != "" {
			candidates = append(candidates, filepath.Join(home, "scoop", "shims"))
		}
		for _, c := range candidates {
			addIfDir(c)
		}
	case "darwin":
		for _, c := range []string{
			"/opt/homebrew/bin",
			"/opt/homebrew/sbin",
			"/opt/homebrew/opt/libpcap/bin",
			"/usr/local/bin",
			"/usr/local/opt/libpcap/bin",
			"/Library/Developer/CommandLineTools/usr/bin",
			"/usr/bin",
			"/bin",
		} {
			addIfDir(c)
		}
	default:
		home, _ := os.UserHomeDir()
		for _, c := range []string{
			"/usr/local/sbin",
			"/usr/local/bin",
			"/usr/sbin",
			"/usr/bin",
			"/sbin",
			"/bin",
		} {
			addIfDir(c)
		}
		if home != "" {
			addIfDir(filepath.Join(home, ".local", "bin"))
		}
	}
	return dirs
}

// augmentProcessPath prepends discovered toolchain dirs to the current process PATH
// so freshly installed compilers/tools work immediately without restarting the shell.
func augmentProcessPath() {
	cur := os.Getenv("PATH")
	sep := string(os.PathListSeparator)
	existing := map[string]bool{}
	for _, p := range strings.Split(cur, sep) {
		if p != "" {
			existing[filepath.Clean(p)] = true
		}
	}
	var added []string
	for _, d := range discoverSearchDirs() {
		cd := filepath.Clean(d)
		if !existing[cd] {
			added = append(added, cd)
			existing[cd] = true
		}
	}
	if len(added) > 0 {
		newPath := strings.Join(added, sep)
		if cur != "" {
			newPath += sep + cur
		}
		_ = os.Setenv("PATH", newPath)
	}
}

// resolveTool finds an executable in $PATH or falls back to OS search directories,
// returning the full executable path so it can be invoked directly even without $PATH.
func resolveTool(names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	dirs := discoverSearchDirs()
	for _, d := range dirs {
		for _, n := range names {
			cand := filepath.Join(d, n)
			if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(cand), ".exe") {
				if fi, err := os.Stat(cand + ".exe"); err == nil && !fi.IsDir() {
					return cand + ".exe"
				}
			}
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				return cand
			}
		}
	}
	return ""
}

// discoveredToolPathDirs returns toolchain bin directories that exist on disk
// (used when updating persistent user $PATH).
func discoveredToolPathDirs() []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range discoverSearchDirs() {
		cd := filepath.Clean(d)
		if seen[cd] {
			continue
		}
		// Only persist non-standard dirs (e.g. msys64, homebrew, ~/.local/bin)
		if cd == "/usr/bin" || cd == "/bin" || cd == "/usr/sbin" || cd == "/sbin" {
			continue
		}
		seen[cd] = true
		out = append(out, cd)
	}
	return out
}

// extraIncludeAndLibFlags returns -I and -L flags for keg-only/SDK headers & libs
// (Homebrew libpcap on macOS, MSYS2/Npcap SDK on Windows, /usr/local on Unix).
func extraIncludeAndLibFlags() (inc []string, ld []string) {
	addPair := func(iDir, lDir string) {
		if fi, err := os.Stat(iDir); err == nil && fi.IsDir() {
			inc = append(inc, "-I"+iDir)
		}
		if fi, err := os.Stat(lDir); err == nil && fi.IsDir() {
			ld = append(ld, "-L"+lDir)
		}
	}

	switch runtime.GOOS {
	case "windows":
		addPair(`C:\msys64\mingw64\include`, `C:\msys64\mingw64\lib`)
		addPair(`C:\msys64\ucrt64\include`, `C:\msys64\ucrt64\lib`)
		addPair(`C:\npcap-sdk\Include`, `C:\npcap-sdk\Lib\x64`)
		addPair(`C:\Program Files\Npcap\SDK\Include`, `C:\Program Files\Npcap\SDK\Lib\x64`)
	case "darwin":
		addPair("/opt/homebrew/opt/libpcap/include", "/opt/homebrew/opt/libpcap/lib")
		addPair("/usr/local/opt/libpcap/include", "/usr/local/opt/libpcap/lib")
		addPair("/opt/homebrew/include", "/opt/homebrew/lib")
		addPair("/usr/local/include", "/usr/local/lib")
	default:
		addPair("/usr/local/include", "/usr/local/lib")
	}
	return inc, ld
}

func hasPcapHeader() bool {
	candidates := []string{
		"/usr/include/pcap/pcap.h",
		"/usr/include/pcap.h",
		"/usr/local/include/pcap/pcap.h",
		"/usr/local/include/pcap.h",
		"/opt/homebrew/opt/libpcap/include/pcap/pcap.h",
		"/opt/homebrew/include/pcap/pcap.h",
		"/usr/local/opt/libpcap/include/pcap/pcap.h",
		`C:\msys64\mingw64\include\pcap\pcap.h`,
		`C:\msys64\ucrt64\include\pcap\pcap.h`,
		`C:\npcap-sdk\Include\pcap\pcap.h`,
		`C:\Program Files\Npcap\SDK\Include\pcap\pcap.h`,
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func hasSyscallHeader() bool {
	if runtime.GOOS != "linux" {
		return true
	}
	candidates := []string{
		"/usr/include/sys/syscall.h",
		"/usr/include/syscall.h",
		"/usr/include/x86_64-linux-gnu/sys/syscall.h",
		"/usr/include/aarch64-linux-gnu/sys/syscall.h",
		"/usr/include/arm-linux-gnueabihf/sys/syscall.h",
		"/usr/include/i386-linux-gnu/sys/syscall.h",
		"/usr/include/linux/unistd.h",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}
