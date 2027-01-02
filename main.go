package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func runTUI(root string) {
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Println()
		printBanner("Readwire v1.0 Native TUI Installer & Manager", fmt.Sprintf("OS: %s/%s  |  Dir: %s", runtime.GOOS, runtime.GOARCH, root))
		fmt.Println("  1) Setup / Clone, Build & Configure $PATH (Interactive Modules)")
		fmt.Println("  2) Synchronize with Remote Repos (Bedrock, Trail, readwire-http)")
		fmt.Println("  3) Select .trs Library Categories (WiFi, Ethernet, IP, Link, Bluetooth, Bus)")
		fmt.Println("  4) Toggle Optional Wiki Module (Install / Remove)")
		fmt.Println("  5) Add .trs Library from Local Folder (unique merge)")
		fmt.Println("  6) Download .trs Library from URL (unique merge)")
		fmt.Println("  7) Add Readwire to $PATH")
		fmt.Println("  8) Environment Status / Doctor")
		fmt.Println("  9) Install Missing System Dependencies")
		fmt.Println(" 10) Uninstall Readwire")
		fmt.Println("  0) Exit")

		choice := promptLine(reader, "\nSelect [0-10]: ")
		switch choice {
		case "1":
			d := promptLine(reader, fmt.Sprintf("Install directory [%s]: ", root))
			if d != "" {
				if abs, err := filepath.Abs(expandHome(d)); err == nil {
					root = abs
				}
			}
			cmdSetup(root, nil, false, reader)
		case "2":
			cmdSync(root)
		case "3":
			selectAndStageTrsLib(root, reader, false)
		case "4":
			cur := hasWikiInstalled(root)
			statusInfo(fmt.Sprintf("Wiki module is currently: %v", cur))
			installWiki := promptYesNo(reader, "Install / configure the Readwire Wiki encyclopedia module?", !cur)
			if installWiki {
				stageWebModule(root, true, reader)
			} else {
				stageWebModule(root, false, nil)
			}
		case "5":
			p := promptLine(reader, "Enter path to .trs folder: ")
			if p != "" {
				mergeTrsFolder(expandHome(p), root)
			}
		case "6":
			u := promptLine(reader, "Enter Git repo or .zip URL: ")
			if u != "" {
				downloadTrsLibrary(u, root)
			}
		case "7":
			dirs := append([]string{filepath.Join(root, "bin")}, discoveredToolPathDirs()...)
			addToPath(dirs, filepath.Join(root, "bin"))
		case "8":
			cmdStatus(root)
		case "9":
			installMissingDeps(reader, false)
		case "10":
			cmdUninstall(root, reader)
		case "0":
			return
		default:
			statusWarn("Invalid choice.")
		}
	}
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") || p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

func main() {
	dirFlag := flag.String("dir", "", "Target Readwire install/workspace directory")
	pathFlag := flag.Bool("path", false, "Add to $PATH during setup without prompting")
	resumeFlag := flag.Bool("resume", false, "Resume from last completed setup step without prompting")
	flag.Parse()

	root := defaultInstallDir()
	if *dirFlag != "" {
		if abs, err := filepath.Abs(expandHome(*dirFlag)); err == nil {
			root = abs
		}
	}

	args := flag.Args()
	reader := bufio.NewReader(os.Stdin)
	if len(args) == 0 {
		runTUI(root)
		return
	}

	switch args[0] {
	case "setup":
		var fp *bool
		if *pathFlag {
			t := true
			fp = &t
		}
		cmdSetup(root, fp, *resumeFlag, reader)
	case "sync":
		cmdSync(root)
	case "status":
		cmdStatus(root)
	case "path-add":
		dirs := append([]string{filepath.Join(root, "bin")}, discoveredToolPathDirs()...)
		addToPath(dirs, filepath.Join(root, "bin"))
	case "path-remove":
		removeFromPath(root)
	case "uninstall":
		cmdUninstall(root, reader)
	case "deps":
		installMissingDeps(reader, *pathFlag)
	case "trs-select":
		selectAndStageTrsLib(root, reader, false)
	case "wiki-on":
		stageWebModule(root, true, reader)
	case "wiki-off":
		stageWebModule(root, false, nil)
	case "trs-add":
		if len(args) < 2 {
			statusErr("Usage: readwire-installer trs-add <folder>")
			os.Exit(1)
		}
		mergeTrsFolder(expandHome(args[1]), root)
	case "trs-download":
		if len(args) < 2 {
			statusErr("Usage: readwire-installer trs-download <url>")
			os.Exit(1)
		}
		downloadTrsLibrary(args[1], root)
	default:
		statusErr("Unknown command: " + args[0])
		os.Exit(1)
	}
}
