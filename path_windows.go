//go:build windows

package main

import (
	"os/exec"
	"path/filepath"
	"strings"
)

func addToPath(dirs []string, _ string) {
	var clean []string
	for _, d := range dirs {
		if abs, err := filepath.Abs(d); err == nil {
			clean = append(clean, abs)
		}
	}
	ps := `$cur = [Environment]::GetEnvironmentVariable('Path','User'); ` +
		`$parts = @(); if ($cur) { $parts = $cur -split ';' | Where-Object { $_ -ne '' } }; ` +
		`foreach ($d in @('` + strings.Join(clean, "','") + `')) { if ($parts -notcontains $d) { $parts += $d } }; ` +
		`[Environment]::SetEnvironmentVariable('Path', ($parts -join ';'), 'User')`
	if err := exec.Command("powershell", "-NoProfile", "-Command", ps).Run(); err != nil {
		statusWarn("Failed to update Windows User PATH: " + err.Error())
		return
	}
	statusOK("Updated Windows User PATH (reopen terminal to apply).")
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
