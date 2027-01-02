package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

var componentRepos = []struct {
	name string
	url  string
}{
	{"bedrock", "https://github.com/readwire/Bedrock.git"},
	{"trail", "https://github.com/readwire/Trail.git"},
	{"readwire-http", "https://github.com/readwire/readwire-http.git"},
}

func defaultInstallDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "Readwire"
	}
	return filepath.Join(home, "Readwire")
}

func lookPath(names ...string) string {
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
}

func hasWikiInstalled(root string) bool {
	_, err := os.Stat(filepath.Join(root, "web", "wiki", "wiki_manifest.json"))
	return err == nil
}

type wikiManifest struct {
	Version    int               `json:"version"`
	Categories []json.RawMessage `json:"categories"`
}

type wikiCategoryMeta struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// stageWebModule copies readwire-http/web into <root>/web, optionally allowing
// the user to choose which Wiki categories to install (or omitting Wiki entirely).
func stageWebModule(root string, installWiki bool, reader *bufio.Reader) {
	httpDir := filepath.Join(root, "readwire-http")
	srcWeb := filepath.Join(httpDir, "web")
	dstWeb := filepath.Join(root, "web")
	if _, err := os.Stat(srcWeb); err != nil {
		return
	}
	_ = os.RemoveAll(dstWeb)
	if err := copyDir(srcWeb, dstWeb); err != nil {
		statusWarn("Failed to stage web UI: " + err.Error())
		return
	}
	dstWiki := filepath.Join(dstWeb, "wiki")
	if !installWiki {
		_ = os.RemoveAll(dstWiki)
		statusInfo("Wiki module omitted per user selection.")
		return
	}

	rawManifest, err := os.ReadFile(filepath.Join(srcWeb, "wiki", "wiki_manifest.json"))
	if err != nil {
		statusOK("Wiki module installed.")
		return
	}
	var man wikiManifest
	if err := json.Unmarshal(rawManifest, &man); err != nil || len(man.Categories) == 0 {
		statusOK("Wiki module installed.")
		return
	}

	if reader != nil {
		fmt.Println("\n  Select Readwire Wiki Categories to install:")
		var metas []wikiCategoryMeta
		for i, rawCat := range man.Categories {
			var m wikiCategoryMeta
			_ = json.Unmarshal(rawCat, &m)
			metas = append(metas, m)
			fmt.Printf("    %2d) %s\n", i+1, m.Title)
		}
		ans := promptLine(reader, "  Enter numbers (e.g. 1,4) or 'all' [all]: ")
		if ans != "" && strings.ToLower(ans) != "all" {
			keepIdx := map[int]bool{}
			for _, tok := range strings.Split(ans, ",") {
				n, convErr := strconv.Atoi(strings.TrimSpace(tok))
				if convErr == nil && n >= 1 && n <= len(metas) {
					keepIdx[n-1] = true
				}
			}
			if len(keepIdx) > 0 {
				var filtered []json.RawMessage
				keepDirs := map[string]bool{}
				for i, rawCat := range man.Categories {
					if keepIdx[i] {
						filtered = append(filtered, rawCat)
						keepDirs[metas[i].ID] = true
					}
				}
				man.Categories = filtered
				outBytes, _ := json.MarshalIndent(man, "", "  ")
				_ = os.WriteFile(filepath.Join(dstWiki, "wiki_manifest.json"), outBytes, 0o644)
				for _, m := range metas {
					if !keepDirs[m.ID] {
						_ = os.RemoveAll(filepath.Join(dstWiki, m.ID))
					}
				}
				var names []string
				for i, m := range metas {
					if keepIdx[i] {
						names = append(names, m.Title)
					}
				}
				statusOK("Installed Wiki categories: " + strings.Join(names, ", "))
				return
			}
		}
	}
	statusOK("Installed all Readwire Wiki categories.")
}

func syncDrivers(root string) {
	httpDir := filepath.Join(root, "readwire-http")
	if _, err := os.Stat(httpDir); os.IsNotExist(err) {
		httpDir = root
	}
	webDrv := filepath.Join(httpDir, "web", "src", "drivers")
	drvWeb := filepath.Join(httpDir, "drivers", "web")
	entries, err := os.ReadDir(webDrv)
	if err != nil {
		return
	}
	_ = os.MkdirAll(drvWeb, 0o755)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".js") {
			if raw, err := os.ReadFile(filepath.Join(webDrv, e.Name())); err == nil {
				_ = os.WriteFile(filepath.Join(drvWeb, e.Name()), raw, 0o644)
			}
		}
	}
	statusOK("Synchronized web/src/drivers <-> drivers/web")
}

func pyCfgFlags(flag string) []string {
	exe := lookPath("python3-config", "python-config")
	if exe == "" {
		return nil
	}
	args := []string{flag}
	if flag == "--ldflags" {
		args = append(args, "--embed")
	}
	out, err := exec.Command(exe, args...).Output()
	if err != nil {
		return nil
	}
	return strings.Fields(string(out))
}

func buildAll(root string) error {
	bedrockDir := filepath.Join(root, "bedrock")
	trailDir := filepath.Join(root, "trail")
	httpDir := filepath.Join(root, "readwire-http")
	buildDir := filepath.Join(root, "build")
	binDir := filepath.Join(root, "bin")
	_ = os.MkdirAll(buildDir, 0o755)
	_ = os.MkdirAll(binDir, 0o755)

	makeBin := lookPath("mingw32-make", "make")
	gccBin := lookPath("gcc", "clang")
	arBin := lookPath("ar")
	if arBin == "" {
		arBin = "ar"
	}
	if makeBin == "" || gccBin == "" {
		return fmt.Errorf("gcc and make are required to compile Readwire")
	}

	if err := runLive("", makeBin, "-C", bedrockDir); err != nil {
		return err
	}
	if err := runLive("", makeBin, "-C", trailDir); err != nil {
		return err
	}

	incFlags := []string{
		"-I" + filepath.Join(bedrockDir, "include"),
		"-I" + filepath.Join(trailDir, "include"),
		"-I" + filepath.Join(httpDir, "bedpy", "include"),
		"-I" + filepath.Join(httpDir, "server", "include"),
	}
	pyInc := pyCfgFlags("--includes")
	pyLD := pyCfgFlags("--ldflags")

	bedpyObj := filepath.Join(buildDir, "bedpy.o")
	bedpyLib := filepath.Join(buildDir, "libbedpy.a")
	args := append([]string{"-std=c11", "-Wall", "-Wextra", "-O2"}, incFlags...)
	args = append(args, pyInc...)
	args = append(args, "-pthread", "-c", filepath.Join(httpDir, "bedpy", "src", "bedpy.c"), "-o", bedpyObj)
	if err := runLive("", gccBin, args...); err != nil {
		return err
	}
	if err := runLive("", arBin, "rcs", bedpyLib, bedpyObj); err != nil {
		return err
	}

	srvFiles, _ := filepath.Glob(filepath.Join(httpDir, "server", "src", "*.c"))
	sort.Strings(srvFiles)
	var srvObjs []string
	for _, src := range srvFiles {
		if filepath.Base(src) == "main.c" {
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(src), ".c")
		obj := filepath.Join(buildDir, "srv_"+stem+".o")
		cArgs := append([]string{"-std=c11", "-Wall", "-Wextra", "-Wpedantic", "-O2"}, incFlags...)
		cArgs = append(cArgs, "-pthread", "-c", src, "-o", obj)
		if err := runLive("", gccBin, cArgs...); err != nil {
			return err
		}
		srvObjs = append(srvObjs, obj)
	}

	srvLib := filepath.Join(buildDir, "libreadwire_server.a")
	if err := runLive("", arBin, append([]string{"rcs", srvLib}, srvObjs...)...); err != nil {
		return err
	}

	exeName := "readwire"
	pcapFlag := "-lpcap"
	if runtime.GOOS == "windows" {
		exeName = "readwire.exe"
		pcapFlag = "-lwpcap"
	}
	readwireExe := filepath.Join(binDir, exeName)

	linkArgs := append([]string{"-std=c11", "-Wall", "-Wextra", "-Wpedantic", "-O2"}, incFlags...)
	linkArgs = append(linkArgs, "-pthread",
		filepath.Join(httpDir, "server", "src", "main.c"),
		srvLib,
		filepath.Join(bedrockDir, "build", "libbedrock.a"),
		filepath.Join(trailDir, "build", "libbedcode.a"),
		bedpyLib,
		"-o", readwireExe, pcapFlag,
	)
	linkArgs = append(linkArgs, pyLD...)
	linkArgs = append(linkArgs, "-lm", "-pthread")
	if err := runLive("", gccBin, linkArgs...); err != nil {
		return err
	}

	scrDst := filepath.Join(root, "scripts")
	if _, err := os.Stat(scrDst); os.IsNotExist(err) {
		scrSrc := filepath.Join(httpDir, "scripts")
		if err := os.Symlink(scrSrc, scrDst); err != nil {
			_ = copyDir(scrSrc, scrDst)
		}
	}
	statusOK("Built " + readwireExe)
	return nil
}

func hasPcapHeader() bool {
	for _, p := range []string{"/usr/include/pcap/pcap.h", "/usr/include/pcap.h", "/usr/local/include/pcap/pcap.h", "/usr/local/include/pcap.h"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func missingDeps() []string {
	var missing []string
	for _, t := range []string{"git", "gcc", "make", "python3-config", "bwrap", "iw", "ip"} {
		if lookPath(t) == "" {
			missing = append(missing, t)
		}
	}
	if runtime.GOOS != "windows" && !hasPcapHeader() {
		missing = append(missing, "libpcap-headers")
	}
	return missing
}

func installMissingDeps(reader *bufio.Reader, autoYes bool) {
	missing := missingDeps()
	if len(missing) == 0 {
		statusOK("All build and runtime dependencies are already installed.")
		return
	}
	statusWarn("Missing dependencies: " + strings.Join(missing, ", "))
	if !autoYes && !promptYesNo(reader, "Install missing dependencies using your system package manager?", true) {
		return
	}

	if runtime.GOOS == "windows" {
		if lookPath("winget") != "" {
			if lookPath("git") == "" {
				_ = runLive("", "winget", "install", "--id", "Git.Git", "-e", "--accept-package-agreements", "--accept-source-agreements")
			}
			if lookPath("gcc") == "" {
				_ = runLive("", "winget", "install", "--id", "MSYS2.MSYS2", "-e", "--accept-package-agreements", "--accept-source-agreements")
			}
		} else if lookPath("choco") != "" {
			_ = runLive("", "choco", "install", "-y", "git", "mingw", "make")
		} else {
			statusWarn("Neither winget nor choco found; install Git, MSYS2 (gcc/make), and Npcap manually.")
		}
		return
	}

	sudoPrefix := func(cmd []string) (string, []string) {
		if os.Geteuid() == 0 {
			return cmd[0], cmd[1:]
		}
		return "sudo", cmd
	}

	var cmd []string
	switch {
	case lookPath("pacman") != "":
		cmd = []string{"pacman", "-S", "--needed", "--noconfirm", "base-devel", "git", "libpcap", "python", "bubblewrap", "iw", "iproute2"}
	case lookPath("apt-get") != "":
		p, a := sudoPrefix([]string{"apt-get", "update"})
		_ = runLive("", p, a...)
		cmd = []string{"apt-get", "install", "-y", "build-essential", "git", "libpcap-dev", "python3-dev", "bubblewrap", "iw", "iproute2"}
	case lookPath("dnf") != "":
		cmd = []string{"dnf", "install", "-y", "gcc", "make", "git", "libpcap-devel", "python3-devel", "bubblewrap", "iw", "iproute"}
	case lookPath("apk") != "":
		cmd = []string{"apk", "add", "build-base", "git", "libpcap-dev", "python3-dev", "bubblewrap", "iw", "iproute2"}
	case lookPath("brew") != "":
		cmd = []string{"brew", "install", "git", "libpcap", "python"}
	default:
		statusWarn("Unsupported package manager; install gcc, make, git, libpcap-dev, python3-dev, bwrap, iw, iproute2 manually.")
		return
	}

	bin, args := sudoPrefix(cmd)
	if err := runLive("", bin, args...); err != nil {
		statusErr("Dependency installation failed: " + err.Error())
		return
	}
	statusOK("Dependencies installed.")
}

func cmdSetup(root string, forcePath *bool, reader *bufio.Reader) {
	printBanner("Readwire v1.0 Native Installer", fmt.Sprintf("OS: %s/%s  |  Target: %s", runtime.GOOS, runtime.GOARCH, root))
	const total = 6

	stepHeader(1, total, "Checking Environment & Dependencies")
	installMissingDeps(reader, forcePath != nil && *forcePath)
	for _, t := range []string{"git", "gcc", "make", "python3-config"} {
		if p := lookPath(t); p != "" {
			statusOK(fmt.Sprintf("Found %-14s -> %s", t, p))
		} else {
			statusWarn("Missing " + t)
		}
	}

	stepHeader(2, total, "Cloning / Updating Bedrock, Trail, and readwire-http")
	_ = os.MkdirAll(root, 0o755)
	for _, r := range componentRepos {
		dest := filepath.Join(root, r.name)
		if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
			statusInfo("Pulling " + r.name + "...")
			_ = runLive(dest, "git", "pull", "--ff-only")
		} else {
			statusInfo("Cloning " + r.name + " from " + r.url + "...")
			if err := runLive("", "git", "clone", r.url, dest); err != nil {
				statusErr("Clone failed for " + r.name + ": " + err.Error())
				return
			}
		}
	}

	stepHeader(3, total, "Selecting Modular .trs Library & Optional Wiki")
	autoAll := forcePath != nil
	selectAndStageTrsLib(root, reader, autoAll)
	installWiki := true
	if !autoAll && reader != nil {
		installWiki = promptYesNo(reader, "  Install the Readwire Wiki encyclopedia module?", true)
	}
	if installWiki && !autoAll {
		stageWebModule(root, true, reader)
	} else {
		stageWebModule(root, installWiki, nil)
	}

	stepHeader(4, total, "Synchronizing Drivers")
	syncDrivers(root)

	stepHeader(5, total, "Compiling Native Binaries & Libraries")
	if err := buildAll(root); err != nil {
		statusErr("Build failed: " + err.Error())
		return
	}

	stepHeader(6, total, "Configuring $PATH")
	doPath := false
	if forcePath != nil {
		doPath = *forcePath
	} else {
		doPath = promptYesNo(reader, "Add Readwire binaries to your $PATH?", true)
	}
	if doPath {
		addToPath([]string{filepath.Join(root, "bin")}, filepath.Join(root, "bin"))
	}

	fmt.Println()
	statusOK("Readwire v1.0 installed cleanly at " + root)
	if runtime.GOOS == "windows" {
		statusInfo("Run: " + filepath.Join(root, "bin", "readwire.exe") + " -H 127.0.0.1 -p 8080")
	} else {
		statusInfo("Run: sudo " + filepath.Join(root, "bin", "readwire") + " -H 127.0.0.1 -p 8080")
	}
}

func cmdSync(root string) {
	printBanner("Readwire v1.0 Remote Sync", "Workspace: "+root)
	hadWiki := hasWikiInstalled(root)
	for _, r := range componentRepos {
		dest := filepath.Join(root, r.name)
		if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
			statusInfo("Pulling " + r.name + "...")
			_ = runLive(dest, "git", "pull", "--ff-only")
		}
	}
	syncDrivers(root)
	stageWebModule(root, hadWiki || !dirExists(filepath.Join(root, "web")), nil)
	if !dirExists(filepath.Join(root, "trs_lib")) {
		selectAndStageTrsLib(root, nil, true)
	}
	if err := buildAll(root); err != nil {
		statusErr("Rebuild failed: " + err.Error())
		return
	}
	statusOK("All components synchronized and rebuilt.")
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func cmdStatus(root string) {
	printBanner("Readwire v1.0 Environment Status", "Workspace: "+root)
	ids, protos := scanTrsIndex(filepath.Join(root, "trs_lib"))
	exe := filepath.Join(root, "bin", "readwire")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	_, exeErr := os.Stat(exe)
	fmt.Printf("  OS/Arch   : %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Printf("  Tools     : git=%v gcc=%v make=%v bwrap=%v iw=%v ip=%v\n",
		lookPath("git") != "", lookPath("gcc", "clang") != "", lookPath("make", "mingw32-make") != "",
		lookPath("bwrap") != "", lookPath("iw") != "", lookPath("ip") != "")
	fmt.Printf("  TrailLib  : %d unique IDs, %d protocols\n", len(ids), len(protos))
	fmt.Printf("  Wiki      : %v\n", hasWikiInstalled(root))
	fmt.Printf("  Binary    : %v (%s)\n", exeErr == nil, exe)
}

func cmdUninstall(root string, reader *bufio.Reader) {
	printBanner("Readwire v1.0 Uninstaller", "Target: "+root)
	removeFromPath(root)
	for _, d := range []string{"build", "bin"} {
		p := filepath.Join(root, d)
		if _, err := os.Stat(p); err == nil {
			_ = os.RemoveAll(p)
			statusOK("Removed " + p)
		}
	}
	if matches, err := filepath.Glob("/tmp/readwire_session_*.pcap"); err == nil {
		for _, m := range matches {
			if err := os.Remove(m); err != nil {
				statusWarn("Root-owned temp file skipped (run: sudo rm -f " + m + ")")
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		cache := filepath.Join(home, ".local", "share", "readwire")
		if _, err := os.Stat(cache); err == nil && promptYesNo(reader, "Remove Alpine Linux rootfs cache (~/.local/share/readwire)?", false) {
			_ = os.RemoveAll(cache)
			statusOK("Removed " + cache)
		}
	}
	if _, err := os.Stat(root); err == nil && promptYesNo(reader, "Delete entire install directory "+root+"?", false) {
		_ = os.RemoveAll(root)
		statusOK("Deleted " + root)
	}
	statusOK("Uninstall complete.")
}
