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
		printBanner("NetHat v1.0 Native TUI Installer & Manager", fmt.Sprintf("OS: %s/%s  |  Dir: %s", runtime.GOOS, runtime.GOARCH, root))
		fmt.Println("  1) Setup / Clone, Build & Configure $PATH")
		fmt.Println("  2) Synchronize with Remote Repos (Bedrock, Bedcode, NetWeb)")
		fmt.Println("  3) Add .bedins Library from Local Folder (unique merge)")
		fmt.Println("  4) Download .bedins Library from URL (unique merge)")
		fmt.Println("  5) Add NetHat to $PATH")
		fmt.Println("  6) Environment Status / Doctor")
		fmt.Println("  7) Uninstall NetHat")
		fmt.Println("  8) Install Missing System Dependencies")
		fmt.Println("  0) Exit")

		choice := promptLine(reader, "\nSelect [0-8]: ")
		switch choice {
		case "1":
			d := promptLine(reader, fmt.Sprintf("Install directory [%s]: ", root))
			if d != "" {
				if abs, err := filepath.Abs(expandHome(d)); err == nil {
					root = abs
				}
			}
			cmdSetup(root, nil, reader)
		case "2":
			cmdSync(root)
		case "3":
			p := promptLine(reader, "Enter path to .bedins folder: ")
			if p != "" {
				mergeBedinsFolder(expandHome(p), root)
			}
		case "4":
			u := promptLine(reader, "Enter Git repo or .zip URL: ")
			if u != "" {
				downloadBedinsLibrary(u, root)
			}
		case "5":
			addToPath([]string{filepath.Join(root, "bin")}, filepath.Join(root, "bin"))
		case "6":
			cmdStatus(root)
		case "7":
			cmdUninstall(root, reader)
		case "8":
			installMissingDeps(reader, false)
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
	dirFlag := flag.String("dir", "", "Target NetHat install/workspace directory")
	pathFlag := flag.Bool("path", false, "Add to $PATH during setup without prompting")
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
		cmdSetup(root, fp, reader)
	case "sync":
		cmdSync(root)
	case "status":
		cmdStatus(root)
	case "path-add":
		addToPath([]string{filepath.Join(root, "bin")}, filepath.Join(root, "bin"))
	case "path-remove":
		removeFromPath(root)
	case "uninstall":
		cmdUninstall(root, reader)
	case "deps":
		installMissingDeps(reader, *pathFlag)
	case "bedins-add":
		if len(args) < 2 {
			statusErr("Usage: nethat-installer bedins-add <folder>")
			os.Exit(1)
		}
		mergeBedinsFolder(expandHome(args[1]), root)
	case "bedins-download":
		if len(args) < 2 {
			statusErr("Usage: nethat-installer bedins-download <url>")
			os.Exit(1)
		}
		downloadBedinsLibrary(args[1], root)
	default:
		fmt.Printf("Unknown command: %s\n", args[0])
		fmt.Println("Commands: setup, sync, status, path-add, path-remove, uninstall, bedins-add, bedins-download")
		os.Exit(1)
	}
}
