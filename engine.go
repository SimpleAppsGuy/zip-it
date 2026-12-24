package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ensureSevenZip extracts the embedded 7-Zip engine to a cache dir
// (once, verified by size+hash marker) and returns its path.
// 7-Zip is LGPL; see assets/7ZIP-LICENSE.txt and README credits.
func ensureSevenZip() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	dir := filepath.Join(cache, "ZipIt", "7zip-26.06")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for name, data := range sevenZipFiles {
		p := filepath.Join(dir, name)
		sum := fmt.Sprintf("%x", sha256.Sum256(data))
		marker := p + ".sha256"
		if b, err := os.ReadFile(marker); err == nil && string(b) == sum {
			if _, err := os.Stat(p); err == nil {
				continue
			}
		}
		tmp := p + ".tmp"
		if err := os.WriteFile(tmp, data, 0o755); err != nil {
			return "", err
		}
		if err := os.Rename(tmp, p); err != nil {
			return "", err
		}
		os.WriteFile(marker, []byte(sum), 0o644)
	}
	return filepath.Join(dir, sevenZipExe), nil
}

func runSevenZip(args ...string) (string, error) {
	exe, err := ensureSevenZip()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(exe, args...)
	hideConsole(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s", strings.TrimSpace(lastLines(string(out), 6)))
	}
	return string(out), nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// createArchive makes a zip or 7z archive, optionally split.
// format: "zip" or "7z". splitMB 0 = no split.
// ZIP splitting uses our own spanned writer (Samsung-compatible);
// 7z splitting uses 7-Zip volumes (.7z.001, .7z.002, ...).
// Returns list of created files.
func createArchive(files []string, outDir, outName, format string, splitMB float64, progress func(string)) ([]string, error) {
	if format == "zip" {
		if err := zipFiles(files, outDir, outName, splitMB); err != nil {
			return nil, err
		}
		if splitMB == 0 {
			return []string{filepath.Join(outDir, outName+".zip")}, nil
		}
		// collect parts
		var parts []string
		for i := 1; ; i++ {
			p := filepath.Join(outDir, fmt.Sprintf("%s.z%02d", outName, i))
			if _, err := os.Stat(p); err != nil {
				break
			}
			parts = append(parts, p)
		}
		parts = append(parts, filepath.Join(outDir, outName+".zip"))
		return parts, nil
	}
	// 7z via engine
	archive := filepath.Join(outDir, outName+".7z")
	args := []string{"a", "-t7z", "-mx=5", "-y"}
	if splitMB > 0 {
		bytes := int64(splitMB * 1_000_000)
		args = append(args, fmt.Sprintf("-v%db", bytes))
	}
	args = append(args, archive)
	args = append(args, files...)
	if progress != nil {
		progress("Compressing to 7z...")
	}
	if _, err := runSevenZip(args...); err != nil {
		return nil, err
	}
	if splitMB == 0 {
		return []string{archive}, nil
	}
	var parts []string
	for i := 1; ; i++ {
		p := fmt.Sprintf("%s.%03d", archive, i)
		if _, err := os.Stat(p); err != nil {
			break
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("7z volume creation produced no parts")
	}
	return parts, nil
}

// extractArchive extracts zip/7z/rar (incl. split sets: pass any part,
// 7-Zip finds the rest for .7z.001/.part1.rar style; our spanned zip
// sets go through joinAndExtract).
func extractArchive(path, destDir string, progress func(string)) error {
	if isSplitPart(path) && strings.HasSuffix(strings.ToLower(path), ".zip") || isZPart(path) {
		// Spanned ZIP from Zip It / Samsung
		return joinAndExtract(path)
	}
	if destDir == "" {
		base := filepath.Base(path)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		// strip .001 / .part1 style suffixes for folder name
		stem = strings.TrimSuffix(stem, ".7z")
		stem = strings.TrimSuffix(stem, ".rar")
		destDir = filepath.Join(filepath.Dir(path), stem+"-extracted")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	if progress != nil {
		progress("Extracting...")
	}
	_, err := runSevenZip("x", "-y", "-o"+destDir, path)
	return err
}

func isZPart(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return len(ext) == 4 && ext[1] == 'z' && ext[2] >= '0' && ext[2] <= '9'
}

func isArchive(path string) bool {
	lower := strings.ToLower(path)
	for _, suf := range []string{".zip", ".7z", ".rar", ".7z.001", ".part1.rar", ".part01.rar"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return isZPart(path)
}
