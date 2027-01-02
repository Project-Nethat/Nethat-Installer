package main

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	protoRe = regexp.MustCompile(`(?m)^\s*protocol\s+([A-Za-z0-9_]+)\s*\{`)
	idRe    = regexp.MustCompile(`(?m)^\s*id\s+(\d+)\b`)
)

func scanTrsIndex(libDir string) (map[int]bool, map[string]bool) {
	ids := make(map[int]bool)
	protos := make(map[string]bool)
	_ = filepath.WalkDir(libDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".trs") {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		txt := string(raw)
		for _, m := range idRe.FindAllStringSubmatch(txt, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil {
				ids[n] = true
			}
		}
		for _, m := range protoRe.FindAllStringSubmatch(txt, -1) {
			protos[m[1]] = true
		}
		return nil
	})
	return ids, protos
}

func listTrsCategories(srcLib string) []string {
	entries, err := os.ReadDir(srcLib)
	if err != nil {
		return nil
	}
	var cats []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			cats = append(cats, e.Name())
		}
	}
	sort.Strings(cats)
	return cats
}

// selectAndStageTrsLib lets users install all or a chosen subset of trs_lib categories.
func selectAndStageTrsLib(root string, reader *bufio.Reader, autoAll bool) {
	srcLib := filepath.Join(root, "trail", "trs_lib")
	dstLib := filepath.Join(root, "trs_lib")
	cats := listTrsCategories(srcLib)
	if len(cats) == 0 {
		statusWarn("No trs_lib categories found in " + srcLib)
		return
	}

	selected := cats
	if !autoAll && reader != nil {
		fmt.Println("\n  Select Trail (.trs) Library Categories to install:")
		for i, c := range cats {
			ids, protos := scanTrsIndex(filepath.Join(srcLib, c))
			fmt.Printf("    %2d) %-14s (%d protocols, %d IDs)\n", i+1, c, len(protos), len(ids))
		}
		ans := promptLine(reader, "  Enter numbers (e.g. 1,3) or 'all' [all]: ")
		if ans != "" && strings.ToLower(ans) != "all" {
			var chosen []string
			seen := map[string]bool{}
			for _, tok := range strings.Split(ans, ",") {
				idx, err := strconv.Atoi(strings.TrimSpace(tok))
				if err == nil && idx >= 1 && idx <= len(cats) {
					c := cats[idx-1]
					if !seen[c] {
						seen[c] = true
						chosen = append(chosen, c)
					}
				}
			}
			if len(chosen) > 0 {
				selected = chosen
			} else {
				statusWarn("No valid category numbers entered; installing all.")
			}
		}
	}

	_ = os.RemoveAll(dstLib)
	_ = os.MkdirAll(dstLib, 0o755)
	if readme, err := os.ReadFile(filepath.Join(srcLib, "README.md")); err == nil {
		_ = os.WriteFile(filepath.Join(dstLib, "README.md"), readme, 0o644)
	}
	for _, c := range selected {
		if err := copyDir(filepath.Join(srcLib, c), filepath.Join(dstLib, c)); err != nil {
			statusWarn("Failed to copy " + c + ": " + err.Error())
		}
	}
	statusOK(fmt.Sprintf("Staged trs_lib modules: %s", strings.Join(selected, ", ")))
}

func mergeTrsFolder(srcDir, root string) {
	fi, err := os.Stat(srcDir)
	if err != nil || !fi.IsDir() {
		statusErr("Folder not found: " + srcDir)
		return
	}

	dstMain := filepath.Join(root, "trs_lib")
	dstTrail := filepath.Join(root, "trail", "trs_lib")
	_ = os.MkdirAll(dstMain, 0o755)

	existingIDs, existingProtos := scanTrsIndex(dstMain)
	var files []string
	_ = filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".trs") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)

	added, skipped, invalid := 0, 0, 0
	for _, srcFile := range files {
		rel, _ := filepath.Rel(srcDir, srcFile)
		raw, rerr := os.ReadFile(srcFile)
		if rerr != nil {
			invalid++
			continue
		}
		txt := string(raw)
		pMatches := protoRe.FindAllStringSubmatch(txt, -1)
		if len(pMatches) == 0 {
			statusWarn("SKIP " + rel + " (no protocol block)")
			invalid++
			continue
		}

		var fileIDs []int
		var fileProtos []string
		dup := false
		for _, m := range idRe.FindAllStringSubmatch(txt, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil {
				fileIDs = append(fileIDs, n)
				if existingIDs[n] {
					statusInfo(fmt.Sprintf("DUP  %s (id=%d already exists)", rel, n))
					dup = true
				}
			}
		}
		for _, m := range pMatches {
			fileProtos = append(fileProtos, m[1])
			if existingProtos[m[1]] && !dup {
				statusInfo(fmt.Sprintf("DUP  %s (protocol=%s already exists)", rel, m[1]))
				dup = true
			}
		}
		if dup {
			skipped++
			continue
		}

		targetMain := filepath.Join(dstMain, rel)
		if _, err := os.Stat(targetMain); err == nil {
			skipped++
			continue
		}
		_ = os.MkdirAll(filepath.Dir(targetMain), 0o755)
		if err := os.WriteFile(targetMain, raw, 0o644); err != nil {
			invalid++
			continue
		}
		if _, err := os.Stat(filepath.Join(root, "trail")); err == nil {
			targetTR := filepath.Join(dstTrail, rel)
			_ = os.MkdirAll(filepath.Dir(targetTR), 0o755)
			_ = os.WriteFile(targetTR, raw, 0o644)
		}

		for _, n := range fileIDs {
			existingIDs[n] = true
		}
		for _, p := range fileProtos {
			existingProtos[p] = true
		}
		statusOK(fmt.Sprintf("ADD  %s (ids=%v, protos=%v)", rel, fileIDs, fileProtos))
		added++
	}
	fmt.Printf("\n  Summary: %d added, %d duplicate(s) skipped, %d invalid.\n", added, skipped, invalid)
}

func downloadTrsLibrary(urlStr, root string) {
	tmp, err := os.MkdirTemp("", "readwire_trs_*")
	if err != nil {
		statusErr(err.Error())
		return
	}
	defer os.RemoveAll(tmp)

	if strings.HasSuffix(urlStr, ".git") || (strings.Contains(urlStr, "github.com") && !strings.HasSuffix(urlStr, ".zip")) {
		repoDir := filepath.Join(tmp, "repo")
		if err := runLive("", "git", "clone", "--depth", "1", urlStr, repoDir); err != nil {
			statusErr("git clone failed: " + err.Error())
			return
		}
		src := repoDir
		if fi, err := os.Stat(filepath.Join(repoDir, "trs_lib")); err == nil && fi.IsDir() {
			src = filepath.Join(repoDir, "trs_lib")
		}
		mergeTrsFolder(src, root)
		return
	}

	statusInfo("Downloading " + urlStr + "...")
	resp, err := http.Get(urlStr)
	if err != nil {
		statusErr("Download failed: " + err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		statusErr("HTTP error: " + resp.Status)
		return
	}

	zipPath := filepath.Join(tmp, "lib.zip")
	out, err := os.Create(zipPath)
	if err != nil {
		statusErr(err.Error())
		return
	}
	_, _ = io.Copy(out, resp.Body)
	_ = out.Close()

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		statusErr("Invalid zip: " + err.Error())
		return
	}
	defer zr.Close()

	extractDir := filepath.Join(tmp, "unzipped")
	for _, f := range zr.File {
		target := filepath.Join(extractDir, f.Name)
		if !strings.HasPrefix(target, filepath.Clean(extractDir)+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		rc, err := f.Open()
		if err != nil {
			continue
		}
		dst, err := os.Create(target)
		if err == nil {
			_, _ = io.Copy(dst, rc)
			_ = dst.Close()
		}
		_ = rc.Close()
	}
	mergeTrsFolder(extractDir, root)
}
