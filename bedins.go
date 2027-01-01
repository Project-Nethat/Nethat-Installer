package main

import (
	"archive/zip"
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

func scanBedinsIndex(libDir string) (map[int]bool, map[string]bool) {
	ids := make(map[int]bool)
	protos := make(map[string]bool)
	_ = filepath.WalkDir(libDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".bedins") {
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

func mergeBedinsFolder(srcDir, root string) {
	fi, err := os.Stat(srcDir)
	if err != nil || !fi.IsDir() {
		statusErr("Folder not found: " + srcDir)
		return
	}

	dstMain := filepath.Join(root, "bedins_lib")
	dstBedcode := filepath.Join(root, "bedcode", "bedins_lib")
	_ = os.MkdirAll(dstMain, 0o755)

	existingIDs, existingProtos := scanBedinsIndex(dstMain)
	var files []string
	_ = filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".bedins") {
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
		if _, err := os.Stat(filepath.Join(root, "bedcode")); err == nil {
			targetBC := filepath.Join(dstBedcode, rel)
			_ = os.MkdirAll(filepath.Dir(targetBC), 0o755)
			_ = os.WriteFile(targetBC, raw, 0o644)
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

func downloadBedinsLibrary(urlStr, root string) {
	tmp, err := os.MkdirTemp("", "nethat_bedins_*")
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
		if fi, err := os.Stat(filepath.Join(repoDir, "bedins_lib")); err == nil && fi.IsDir() {
			src = filepath.Join(repoDir, "bedins_lib")
		}
		mergeBedinsFolder(src, root)
		return
	}

	statusInfo("Downloading " + urlStr + "...")
	resp, err := http.Get(urlStr)
	if err != nil {
		statusErr("Download failed: " + err.Error())
		return
	}
	defer resp.Body.Close()

	archPath := filepath.Join(tmp, "archive.zip")
	out, err := os.Create(archPath)
	if err != nil {
		statusErr(err.Error())
		return
	}
	_, _ = io.Copy(out, resp.Body)
	_ = out.Close()

	zr, err := zip.OpenReader(archPath)
	if err != nil {
		statusErr("Failed to open zip archive: " + err.Error())
		return
	}
	defer zr.Close()

	extDir := filepath.Join(tmp, "extracted")
	_ = os.MkdirAll(extDir, 0o755)
	for _, f := range zr.File {
		dst := filepath.Join(extDir, filepath.Clean(f.Name))
		if !strings.HasPrefix(dst, extDir+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(dst, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		rc, err := f.Open()
		if err != nil {
			continue
		}
		w, err := os.Create(dst)
		if err == nil {
			_, _ = io.Copy(w, rc)
			_ = w.Close()
		}
		_ = rc.Close()
	}
	mergeBedinsFolder(extDir, root)
}
