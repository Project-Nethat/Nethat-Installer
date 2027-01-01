package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

func useColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func ansi(code, text string) string {
	if !useColor() {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}

func printBanner(title, subtitle string) {
	const w = 68
	border := strings.Repeat("═", w)
	fmt.Println(ansi("36;1", "╔"+border+"╗"))
	fmt.Println(ansi("36;1", "║") + ansi("1;37", fmt.Sprintf("  %-*s", w-2, title)) + ansi("36;1", "║"))
	if subtitle != "" {
		if len(subtitle) > w-4 {
			subtitle = subtitle[:w-5] + "…"
		}
		fmt.Println(ansi("36;1", "║") + ansi("90", fmt.Sprintf("  %-*s", w-2, subtitle)) + ansi("36;1", "║"))
	}
	fmt.Println(ansi("36;1", "╚"+border+"╝"))
}

func stepHeader(idx, total int, label string) {
	const barW = 22
	filled := (idx * barW) / max(total, 1)
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barW-filled)
	pct := (idx * 100) / max(total, 1)
	fmt.Printf("\n%s %s  %s\n",
		ansi("34;1", fmt.Sprintf("[%d/%d]", idx, total)),
		ansi("1", label),
		ansi("36", fmt.Sprintf("[%s] %d%%", bar, pct)),
	)
}

func statusOK(msg string)   { fmt.Printf("  %s %s\n", ansi("32;1", "[OK  ]"), msg) }
func statusInfo(msg string) { fmt.Printf("  %s %s\n", ansi("36;1", "[INFO]"), msg) }
func statusWarn(msg string) { fmt.Printf("  %s %s\n", ansi("33;1", "[WARN]"), msg) }
func statusErr(msg string)  { fmt.Printf("  %s %s\n", ansi("31;1", "[ERR ]"), msg) }

func promptLine(reader *bufio.Reader, prompt string) string {
	fmt.Print(ansi("1;36", prompt))
	line, _ := reader.ReadString('\n')
	return strings.TrimSpace(line)
}

func promptYesNo(reader *bufio.Reader, prompt string, def bool) bool {
	suffix := " [y/N]: "
	if def {
		suffix = " [Y/n]: "
	}
	ans := strings.ToLower(promptLine(reader, prompt+suffix))
	if ans == "" {
		return def
	}
	return ans == "y" || ans == "yes"
}

func runLive(dir string, name string, args ...string) error {
	fmt.Printf("  %s\n", ansi("90", "$ "+name+" "+strings.Join(args, " ")))
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return err
	}
	_ = pw.Close()

	tty := useColor()
	var tail []string
	sc := bufio.NewScanner(pr)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		tail = append(tail, line)
		if len(tail) > 12 {
			tail = tail[1:]
		}
		if tty {
			short := line
			if len(short) > 74 {
				short = short[:73] + "…"
			}
			fmt.Printf("\r    %-80s", ansi("90", short))
		} else {
			fmt.Printf("    %s\n", line)
		}
	}
	_, _ = io.Copy(io.Discard, pr)
	_ = pr.Close()
	if tty {
		fmt.Printf("\r%-86s\r", "")
	}
	if err := cmd.Wait(); err != nil {
		for _, t := range tail {
			fmt.Printf("    %s\n", ansi("31", t))
		}
		return err
	}
	return nil
}
