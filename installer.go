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
	return resolveTool(names...)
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
	exe := resolveTool("python3-config", "python-config")
	if exe != "" {
		args := []string{flag}
		if flag == "--ldflags" {
			args = append(args, "--embed")
		}
		out, err := exec.Command(exe, args...).Output()
		if err == nil && len(strings.Fields(string(out))) > 0 {
			return strings.Fields(string(out))
		}
	}
	if pkg := resolveTool("pkg-config"); pkg != "" {
		pFlag := "--cflags"
		if flag == "--ldflags" {
			pFlag = "--libs"
		}
		out, err := exec.Command(pkg, pFlag, "python3-embed").Output()
		if err != nil {
			out, err = exec.Command(pkg, pFlag, "python3").Output()
		}
		if err == nil {
			return strings.Fields(string(out))
		}
	}
	return nil
}

func buildAll(root string) error {
	augmentProcessPath()

	bedrockDir := filepath.Join(root, "bedrock")
	trailDir := filepath.Join(root, "trail")
	httpDir := filepath.Join(root, "readwire-http")
	buildDir := filepath.Join(root, "build")
	binDir := filepath.Join(root, "bin")
	_ = os.MkdirAll(buildDir, 0o755)
	_ = os.MkdirAll(binDir, 0o755)

	makeBin := resolveTool("mingw32-make", "make")
	gccBin := resolveTool("gcc", "clang")
	arBin := resolveTool("ar")
	if arBin == "" {
		arBin = "ar"
	}
	if makeBin == "" || gccBin == "" {
		return fmt.Errorf("gcc/clang and make are required to compile Readwire (not found in PATH or standard OS install dirs)")
	}
	statusInfo("Using compiler: " + gccBin)
	statusInfo("Using make    : " + makeBin)

	extraInc, extraLD := extraIncludeAndLibFlags()
	makeEnvFlags := []string{"CC=" + gccBin}
	if len(extraInc) > 0 || len(extraLD) > 0 {
		// Pass extra include/lib paths (e.g. Homebrew keg-only libpcap, MSYS2/Npcap SDK)
		makeEnvFlags = append(makeEnvFlags,
			"CFLAGS=-std=c11 -Wall -Wextra -Wpedantic -O2 -Iinclude -Isrc/internal "+strings.Join(extraInc, " "),
			"PCAP_LIBS="+strings.Join(extraLD, " ")+" -lpcap",
		)
	}

	if err := runLive("", makeBin, append([]string{"-C", bedrockDir}, makeEnvFlags...)...); err != nil {
		return err
	}
	if err := runLive("", makeBin, "-C", trailDir, "CC="+gccBin); err != nil {
		return err
	}

	incFlags := []string{
		"-I" + filepath.Join(bedrockDir, "include"),
		"-I" + filepath.Join(trailDir, "include"),
		"-I" + filepath.Join(httpDir, "bedpy", "include"),
		"-I" + filepath.Join(httpDir, "server", "include"),
	}
	incFlags = append(incFlags, extraInc...)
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
		"-o", readwireExe,
	)
	linkArgs = append(linkArgs, extraLD...)
	linkArgs = append(linkArgs, pcapFlag)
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

func missingDeps() []string {
	augmentProcessPath()
	var missing []string
	if resolveTool("git") == "" {
		missing = append(missing, "git")
	}
	if resolveTool("gcc", "clang") == "" {
		missing = append(missing, "gcc")
	}
	if resolveTool("mingw32-make", "make") == "" {
		missing = append(missing, "make")
	}
	if resolveTool("python3-config", "python-config") == "" {
		missing = append(missing, "python3-dev/config")
	}
	if runtime.GOOS == "linux" {
		for _, t := range []string{"bwrap", "iw", "ip"} {
			if resolveTool(t) == "" {
				missing = append(missing, t)
			}
		}
		if !hasSyscallHeader() {
			missing = append(missing, "linux-syscall-headers")
		}
	}
	if !hasPcapHeader() {
		missing = append(missing, "libpcap-headers")
	}
	return missing
}

func installMissingDeps(reader *bufio.Reader, autoYes bool) bool {
	missing := missingDeps()
	if len(missing) == 0 {
		statusOK("All build, header, and runtime dependencies are installed.")
		return true
	}
	statusWarn("Missing dependencies: " + strings.Join(missing, ", "))
	if !autoYes && !promptYesNo(reader, "Install missing dependencies using your system package manager?", true) {
		return false
	}

	if runtime.GOOS == "windows" {
		if winget := resolveTool("winget"); winget != "" {
			if resolveTool("git") == "" {
				_ = runLive("", winget, "install", "--id", "Git.Git", "-e", "--accept-package-agreements", "--accept-source-agreements")
			}
			if resolveTool("gcc", "clang") == "" {
				_ = runLive("", winget, "install", "--id", "MSYS2.MSYS2", "-e", "--accept-package-agreements", "--accept-source-agreements")
			}
		} else if choco := resolveTool("choco"); choco != "" {
			_ = runLive("", choco, "install", "-y", "git", "mingw", "make", "python")
		} else {
			statusWarn("Neither winget nor choco found; install Git, MSYS2 (gcc/make/libpcap), and Npcap manually.")
		}
		// If MSYS2 is installed, install gcc, make, libpcap headers, and python headers inside MSYS2!
		for _, msysBash := range []string{`C:\msys64\usr\bin\bash.exe`, `C:\tools\msys64\usr\bin\bash.exe`} {
			if _, err := os.Stat(msysBash); err == nil {
				statusInfo("Installing MinGW64 C toolchain, libpcap, and Python headers via MSYS2...")
				_ = runLive("", msysBash, "-lc",
					"pacman -Sy --needed --noconfirm mingw-w64-x86_64-gcc mingw-w64-x86_64-make mingw-w64-x86_64-libpcap mingw-w64-x86_64-python git")
				break
			}
		}
		augmentProcessPath()
		if !hasPcapHeader() {
			statusWarn("Npcap/libpcap headers not found. Install Npcap SDK (C:\\npcap-sdk) or MSYS2 mingw-w64-x86_64-libpcap.")
		}
		return len(missingDeps()) == 0
	}

	sudoPrefix := func(cmd []string) (string, []string) {
		if os.Geteuid() == 0 {
			return cmd[0], cmd[1:]
		}
		return "sudo", cmd
	}

	var cmd []string
	switch {
	case resolveTool("pacman") != "":
		cmd = []string{"pacman", "-Sy", "--needed", "--noconfirm", "base-devel", "linux-api-headers", "git", "libpcap", "python", "bubblewrap", "iw", "iproute2"}
	case resolveTool("apt-get") != "":
		p, a := sudoPrefix([]string{"apt-get", "update"})
		_ = runLive("", p, a...)
		cmd = []string{"apt-get", "install", "-y", "build-essential", "linux-libc-dev", "git", "libpcap-dev", "python3-dev", "bubblewrap", "iw", "iproute2"}
	case resolveTool("dnf") != "":
		cmd = []string{"dnf", "install", "-y", "gcc", "make", "kernel-headers", "glibc-devel", "git", "libpcap-devel", "python3-devel", "bubblewrap", "iw", "iproute"}
	case resolveTool("apk") != "":
		cmd = []string{"apk", "add", "build-base", "linux-headers", "git", "libpcap-dev", "python3-dev", "bubblewrap", "iw", "iproute2"}
	case resolveTool("brew") != "":
		cmd = []string{"brew", "install", "git", "libpcap", "python"}
	default:
		statusWarn("Unsupported package manager; install gcc, make, git, libpcap-dev, linux-headers, python3-dev, bwrap, iw, iproute2 manually.")
		return false
	}

	bin, args := sudoPrefix(cmd)
	if err := runLive("", bin, args...); err != nil {
		statusErr("Dependency installation failed: " + err.Error())
		return false
	}
	augmentProcessPath()
	statusOK("Dependencies installed.")
	return true
}

func cmdSetup(root string, forcePath *bool, autoResume bool, reader *bufio.Reader) {
	printBanner("Readwire v1.0 Native Installer", fmt.Sprintf("OS: %s/%s  |  Target: %s", runtime.GOOS, runtime.GOARCH, root))
	const total = 6
	augmentProcessPath()

	st := loadInstallState(root)
	resumeMode := false
	if len(st.Completed) > 0 {
		var doneList []string
		for _, k := range []string{"deps", "repos", "modules", "drivers", "build", "path"} {
			if st.Completed[k] {
				doneList = append(doneList, k)
			}
		}
		if len(doneList) > 0 {
			statusInfo("Previous progress found (completed: " + strings.Join(doneList, ", ") + ").")
			if st.LastError != "" {
				statusWarn("Previous failure: " + st.LastError)
			}
			if autoResume || (reader != nil && promptYesNo(reader, "Resume from where setup left off?", true)) {
				resumeMode = true
			} else {
				st = &installState{Completed: map[string]bool{}}
				saveInstallState(root, st)
			}
		}
	}

	autoAll := forcePath != nil

	stepHeader(1, total, "Checking Environment, Headers & Dependencies")
	if resumeMode && st.Completed["deps"] && len(missingDeps()) == 0 {
		statusOK("Resumed: dependencies already verified.")
	} else {
		for {
			installMissingDeps(reader, autoAll && *forcePath)
			for _, t := range []string{"git", "gcc", "make", "python3-config"} {
				var p string
				switch t {
				case "gcc":
					p = resolveTool("gcc", "clang")
				case "make":
					p = resolveTool("mingw32-make", "make")
				case "python3-config":
					p = resolveTool("python3-config", "python-config")
				default:
					p = resolveTool(t)
				}
				if p != "" {
					statusOK(fmt.Sprintf("Found %-14s -> %s", t, p))
				} else {
					statusWarn("Missing " + t)
				}
			}
			if hasPcapHeader() {
				statusOK("Found libpcap headers")
			} else {
				statusWarn("Missing libpcap headers (pcap/pcap.h)")
			}
			if hasSyscallHeader() {
				statusOK("Found syscall headers")
			} else {
				statusWarn("Missing sys/syscall.h headers")
			}

			if resolveTool("git") != "" && resolveTool("gcc", "clang") != "" && resolveTool("mingw32-make", "make") != "" {
				st.Completed["deps"] = true
				st.LastError = ""
				saveInstallState(root, st)
				break
			}
			if autoAll || reader == nil || !promptYesNo(reader, "Required build tools are still missing. Retry dependency check/install?", false) {
				st.LastError = "missing required build tools"
				saveInstallState(root, st)
				break
			}
		}
	}

	stepHeader(2, total, "Cloning / Updating Bedrock, Trail, and readwire-http")
	if resumeMode && st.Completed["repos"] {
		statusOK("Resumed: repositories already cloned.")
	} else {
		_ = os.MkdirAll(root, 0o755)
		gitBin := resolveTool("git")
		if gitBin == "" {
			gitBin = "git"
		}
		for _, r := range componentRepos {
			dest := filepath.Join(root, r.name)
			for {
				var err error
				if _, statErr := os.Stat(filepath.Join(dest, ".git")); statErr == nil {
					statusInfo("Pulling " + r.name + "...")
					err = runLive(dest, gitBin, "pull", "--ff-only")
				} else {
					_ = os.RemoveAll(dest) // clean partial failed clone before retry
					statusInfo("Cloning " + r.name + " from " + r.url + "...")
					err = runLive("", gitBin, "clone", r.url, dest)
				}
				if err == nil {
					break
				}
				st.LastError = "git sync failed for " + r.name + ": " + err.Error()
				saveInstallState(root, st)
				statusErr(st.LastError)
				if autoAll || reader == nil || !promptYesNo(reader, "Retry "+r.name+" now?", true) {
					return
				}
			}
		}
		st.Completed["repos"] = true
		st.LastError = ""
		saveInstallState(root, st)
	}

	stepHeader(3, total, "Selecting Modular .trs Library & Optional Wiki")
	if resumeMode && st.Completed["modules"] {
		statusOK("Resumed: .trs library and Wiki already staged.")
	} else {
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
		st.Completed["modules"] = true
		st.LastError = ""
		saveInstallState(root, st)
	}

	stepHeader(4, total, "Synchronizing Drivers")
	syncDrivers(root)
	st.Completed["drivers"] = true
	saveInstallState(root, st)

	stepHeader(5, total, "Compiling Native Binaries & Libraries")
	for {
		err := buildAll(root)
		if err == nil {
			st.Completed["build"] = true
			st.LastError = ""
			saveInstallState(root, st)
			break
		}
		st.LastError = "build failed: " + err.Error()
		saveInstallState(root, st)
		statusErr(st.LastError)
		if autoAll || reader == nil || !promptYesNo(reader, "Retry compilation now?", true) {
			return
		}
	}

	stepHeader(6, total, "Configuring $PATH")
	doPath := false
	if forcePath != nil {
		doPath = *forcePath
	} else {
		doPath = promptYesNo(reader, "Add Readwire & detected compiler toolchain to your $PATH?", true)
	}
	if doPath {
		dirs := append([]string{filepath.Join(root, "bin")}, discoveredToolPathDirs()...)
		addToPath(dirs, filepath.Join(root, "bin"))
	}
	clearInstallState(root)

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
