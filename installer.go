package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

var componentRepos = []struct {
	name string
	url  string
}{
	{"bedrock", "https://github.com/Project-Nethat/Bedrock.git"},
	{"bedcode", "https://github.com/Project-Nethat/Bedcode.git"},
	{"netweb", "https://github.com/Project-Nethat/NetWeb.git"},
}

func defaultInstallDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "NetHat"
	}
	return filepath.Join(home, "NetHat")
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

func syncDrivers(root string) {
	netwebDir := filepath.Join(root, "netweb")
	if _, err := os.Stat(netwebDir); os.IsNotExist(err) {
		netwebDir = root
	}
	webDrv := filepath.Join(netwebDir, "web", "src", "drivers")
	drvWeb := filepath.Join(netwebDir, "drivers", "web")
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
	bedcodeDir := filepath.Join(root, "bedcode")
	netwebDir := filepath.Join(root, "netweb")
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
		return fmt.Errorf("gcc and make are required to compile NetHat")
	}

	if err := runLive("", makeBin, "-C", bedrockDir); err != nil {
		return err
	}
	if err := runLive("", makeBin, "-C", bedcodeDir); err != nil {
		return err
	}

	incFlags := []string{
		"-I" + filepath.Join(bedrockDir, "include"),
		"-I" + filepath.Join(bedcodeDir, "include"),
		"-I" + filepath.Join(netwebDir, "bedpy", "include"),
		"-I" + filepath.Join(netwebDir, "server", "include"),
	}
	pyInc := pyCfgFlags("--includes")
	pyLD := pyCfgFlags("--ldflags")

	bedpyObj := filepath.Join(buildDir, "bedpy.o")
	bedpyLib := filepath.Join(buildDir, "libbedpy.a")
	args := append([]string{"-std=c11", "-Wall", "-Wextra", "-O2"}, incFlags...)
	args = append(args, pyInc...)
	args = append(args, "-pthread", "-c", filepath.Join(netwebDir, "bedpy", "src", "bedpy.c"), "-o", bedpyObj)
	if err := runLive("", gccBin, args...); err != nil {
		return err
	}
	if err := runLive("", arBin, "rcs", bedpyLib, bedpyObj); err != nil {
		return err
	}

	srvFiles, _ := filepath.Glob(filepath.Join(netwebDir, "server", "src", "*.c"))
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

	srvLib := filepath.Join(buildDir, "libnethat_server.a")
	if err := runLive("", arBin, append([]string{"rcs", srvLib}, srvObjs...)...); err != nil {
		return err
	}

	exeName := "nethat"
	pcapFlag := "-lpcap"
	if runtime.GOOS == "windows" {
		exeName = "nethat.exe"
		pcapFlag = "-lwpcap"
	}
	nethatExe := filepath.Join(binDir, exeName)

	linkArgs := append([]string{"-std=c11", "-Wall", "-Wextra", "-Wpedantic", "-O2"}, incFlags...)
	linkArgs = append(linkArgs, "-pthread",
		filepath.Join(netwebDir, "server", "src", "main.c"),
		srvLib,
		filepath.Join(bedrockDir, "build", "libbedrock.a"),
		filepath.Join(bedcodeDir, "build", "libbedcode.a"),
		bedpyLib,
		"-o", nethatExe, pcapFlag,
	)
	linkArgs = append(linkArgs, pyLD...)
	linkArgs = append(linkArgs, "-lm", "-pthread")
	if err := runLive("", gccBin, linkArgs...); err != nil {
		return err
	}

	for _, pair := range [][2]string{
		{"web", filepath.Join(netwebDir, "web")},
		{"bedins_lib", filepath.Join(bedcodeDir, "bedins_lib")},
		{"scripts", filepath.Join(netwebDir, "scripts")},
	} {
		dst := filepath.Join(root, pair[0])
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			if err := os.Symlink(pair[1], dst); err != nil {
				_ = copyDir(pair[1], dst)
			}
		}
	}
	statusOK("Built " + nethatExe)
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
	printBanner("NetHat v1.0 Native Installer", fmt.Sprintf("OS: %s/%s  |  Target: %s", runtime.GOOS, runtime.GOARCH, root))
	const total = 5

	stepHeader(1, total, "Checking Environment & Dependencies")
	installMissingDeps(reader, forcePath != nil && *forcePath)
	for _, t := range []string{"git", "gcc", "make", "python3-config"} {
		if p := lookPath(t); p != "" {
			statusOK(fmt.Sprintf("Found %-14s -> %s", t, p))
		} else {
			statusWarn("Missing " + t)
		}
	}

	stepHeader(2, total, "Cloning / Updating Bedrock, Bedcode, and NetWeb")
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

	stepHeader(3, total, "Synchronizing Drivers")
	syncDrivers(root)

	stepHeader(4, total, "Compiling Native Binaries & Libraries")
	if err := buildAll(root); err != nil {
		statusErr("Build failed: " + err.Error())
		return
	}

	stepHeader(5, total, "Configuring $PATH")
	doPath := false
	if forcePath != nil {
		doPath = *forcePath
	} else {
		doPath = promptYesNo(reader, "Add NetHat binaries to your $PATH?", true)
	}
	if doPath {
		addToPath([]string{filepath.Join(root, "bin")}, filepath.Join(root, "bin"))
	}

	fmt.Println()
	statusOK("NetHat v1.0 installed cleanly at " + root)
	if runtime.GOOS == "windows" {
		statusInfo("Run: " + filepath.Join(root, "bin", "nethat.exe") + " -H 127.0.0.1 -p 8080")
	} else {
		statusInfo("Run: sudo " + filepath.Join(root, "bin", "nethat") + " -H 127.0.0.1 -p 8080")
	}
}

func cmdSync(root string) {
	printBanner("NetHat v1.0 Remote Sync", "Workspace: "+root)
	for _, r := range componentRepos {
		dest := filepath.Join(root, r.name)
		if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
			statusInfo("Pulling " + r.name + "...")
			_ = runLive(dest, "git", "pull", "--ff-only")
		}
	}
	syncDrivers(root)
	if err := buildAll(root); err != nil {
		statusErr("Rebuild failed: " + err.Error())
		return
	}
	statusOK("All components synchronized and rebuilt.")
}

func cmdStatus(root string) {
	printBanner("NetHat v1.0 Environment Status", "Workspace: "+root)
	ids, protos := scanBedinsIndex(filepath.Join(root, "bedins_lib"))
	exe := filepath.Join(root, "bin", "nethat")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	_, exeErr := os.Stat(exe)
	fmt.Printf("  OS/Arch   : %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Printf("  Tools     : git=%v gcc=%v make=%v bwrap=%v iw=%v ip=%v\n",
		lookPath("git") != "", lookPath("gcc", "clang") != "", lookPath("make", "mingw32-make") != "",
		lookPath("bwrap") != "", lookPath("iw") != "", lookPath("ip") != "")
	fmt.Printf("  BedinsLib : %d unique IDs, %d protocols\n", len(ids), len(protos))
	fmt.Printf("  Binary    : %v (%s)\n", exeErr == nil, exe)
}

func cmdUninstall(root string, reader *bufio.Reader) {
	printBanner("NetHat v1.0 Uninstaller", "Target: "+root)
	removeFromPath(root)
	for _, d := range []string{"build", "bin"} {
		p := filepath.Join(root, d)
		if _, err := os.Stat(p); err == nil {
			_ = os.RemoveAll(p)
			statusOK("Removed " + p)
		}
	}
	if matches, err := filepath.Glob("/tmp/nethat_session_*.pcap"); err == nil {
		for _, m := range matches {
			if err := os.Remove(m); err != nil {
				statusWarn("Root-owned temp file skipped (run: sudo rm -f " + m + ")")
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		cache := filepath.Join(home, ".local", "share", "nethat")
		if _, err := os.Stat(cache); err == nil && promptYesNo(reader, "Remove Alpine Linux rootfs cache (~/.local/share/nethat)?", false) {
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
