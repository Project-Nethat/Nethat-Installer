//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func addToPath(dirs []string, _ string) {
	var clean []string
	seen := map[string]bool{}
	for _, d := range dirs {
		if abs, err := filepath.Abs(d); err == nil && !seen[abs] {
			seen[abs] = true
			clean = append(clean, abs)
		}
	}
	if len(clean) == 0 {
		return
	}
	var quoted []string
	for _, d := range clean {
		quoted = append(quoted, "'"+strings.ReplaceAll(d, "'", "''")+"'")
	}
	ps := `$cur = [Environment]::GetEnvironmentVariable('Path','User'); ` +
		`$parts = @(); if ($cur) { $parts = $cur -split ';' | Where-Object { $_ -ne '' } }; ` +
		`foreach ($d in @(` + strings.Join(quoted, ",") + `)) { if ($parts -notcontains $d) { $parts += $d } }; ` +
		`[Environment]::SetEnvironmentVariable('Path', ($parts -join ';'), 'User')`
	if err := exec.Command("powershell", "-NoProfile", "-Command", ps).Run(); err != nil {
		statusWarn("Failed to update Windows User PATH: " + err.Error())
	} else {
		statusOK("Updated Windows User PATH: " + strings.Join(clean, "; "))
	}
	// Also update current process PATH immediately.
	curProc := os.Getenv("PATH")
	_ = os.Setenv("PATH", strings.Join(clean, ";")+";"+curProc)
}

func removeFromPath(root string) {
	binDir, _ := filepath.Abs(filepath.Join(root, "bin"))
	ps := `$cur = [Environment]::GetEnvironmentVariable('Path','User'); ` +
		`if ($cur) { $parts = ($cur -split ';') | Where-Object { $_ -ne '' -and $_ -ne '` + binDir + `' }; ` +
		`[Environment]::SetEnvironmentVariable('Path', ($parts -join ';'), 'User') }`
	if err := exec.Command("powershell", "-NoProfile", "-Command", ps).Run(); err == nil {
		statusOK("Cleaned Readwire entries from Windows User PATH.")
	}
}
