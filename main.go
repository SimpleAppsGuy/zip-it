package main

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Zip It desktop v1.0 — zip files, optionally split into parts
// (Samsung/Info-ZIP spanned format, same as the Android app),
// or join split parts back together and extract.
//
// Usage:
//   zipit file1 [file2 ...]        zip (asks split size if interactive)
//   zipit -s 25 file1 ...          split into 25 MB parts (1 MB = 1,000,000 bytes)
//   zipit -s 0 file1 ...           no split
//   zipit -o name file1 ...        output base name (default: first file / "archive")
//   zipit archive.zip              if it's the final part of a split set
//                                  (name.z01... present), join + extract
//   Drag files onto the .exe — same as passing them as arguments.

func main() {
	// GUI entry points (Windows): no args, --compress/--extract from
	// the right-click menu, or plain file paths (drag-and-drop).
	if handled := maybeRunGUI(os.Args[1:]); handled {
		return
	}
	args := os.Args[1:]
	splitMB := -1.0
	outName := ""
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-s", "--split":
			i++
			if i >= len(args) {
				fatal("-s needs a size in MB (0 = no split)")
			}
			v, err := strconv.ParseFloat(args[i], 64)
			if err != nil || v < 0 {
				fatal("bad split size: " + args[i])
			}
			splitMB = v
		case "-o", "--out":
			i++
			if i >= len(args) {
				fatal("-o needs a name")
			}
			outName = args[i]
		case "-h", "--help":
			fmt.Println(usage)
			return
		default:
			files = append(files, args[i])
		}
	}
	if len(files) == 0 {
		fmt.Println(usage)
		pauseIfInteractive()
		return
	}

	// Join mode: single .zip that is the last part of a split set,
	// or a single .z01/.z02... part.
	if len(files) == 1 && isSplitPart(files[0]) {
		if err := joinAndExtract(files[0]); err != nil {
			fatal(err.Error())
		}
		pauseIfInteractive()
		return
	}

	if splitMB < 0 {
		splitMB = askSplit()
	}
	if outName == "" {
		if len(files) == 1 {
			base := filepath.Base(files[0])
			outName = strings.TrimSuffix(base, filepath.Ext(base))
		} else {
			outName = "archive"
		}
	}
	outDir := filepath.Dir(files[0])
	if err := zipFiles(files, outDir, outName, splitMB); err != nil {
		fatal(err.Error())
	}
	pauseIfInteractive()
}

const usage = `Zip It — zip files, split if you want, join split parts back.

  Drag files onto ZipIt.exe, or:
  zipit file1 [file2 ...]     zip them (asks about splitting)
  zipit -s 25 file1 ...       split into 25 MB parts (10 / 25 / 50 / custom)
  zipit -s 0 file1 ...        one zip, no split
  zipit -o name file1 ...     name the archive "name"
  zipit name.zip              join name.z01... + name.zip and extract

Split parts are named name.z01, name.z02, ..., name.zip (final part),
compatible with Samsung My Files, 7-Zip, and the Zip It Android app.`

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "Zip It: "+msg)
	pauseIfInteractive()
	os.Exit(1)
}

func isInteractive() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) != 0
}

func pauseIfInteractive() {
	// When launched by double-click / drag-and-drop on Windows the
	// console closes instantly; keep it open so the result is readable.
	// Heuristic: no args at all, or ZIPIT_PAUSE=1.
	if os.Getenv("ZIPIT_PAUSE") == "1" || len(os.Args) == 1 {
		fmt.Print("\nPress Enter to close...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
}

func askSplit() float64 {
	if !isInteractive() {
		return 0
	}
	fmt.Print("Split into parts? [0=no, 10, 25, 50, or custom MB] (Enter = 0): ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return 0
	}
	v, err := strconv.ParseFloat(line, 64)
	if err != nil || v < 0 {
		fmt.Println("Not a number — no split.")
		return 0
	}
	return v
}

func zipFiles(files []string, outDir, outName string, splitMB float64) error {
	// Validate inputs first.
	type input struct {
		path string
		info os.FileInfo
	}
	var inputs []input
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			return err
		}
		if info.IsDir() {
			// Walk directories, store relative paths.
			err = filepath.Walk(f, func(p string, fi os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				if !fi.IsDir() {
					inputs = append(inputs, input{p, fi})
				}
				return nil
			})
			if err != nil {
				return err
			}
		} else {
			inputs = append(inputs, input{f, info})
		}
	}
	if len(inputs) == 0 {
		return fmt.Errorf("nothing to zip")
	}

	partName := func(i int) string {
		return filepath.Join(outDir, fmt.Sprintf("%s.z%02d", outName, i+1))
	}

	if splitMB == 0 {
		outPath := filepath.Join(outDir, outName+".zip")
		f, err := os.Create(outPath)
		if err != nil {
			return err
		}
		zw := zip.NewWriter(f)
		for _, in := range inputs {
			hdr, err := zip.FileInfoHeader(in.info)
			if err != nil {
				f.Close()
				return err
			}
			hdr.Name = entryName(in.path, files)
			hdr.Method = zip.Deflate
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				f.Close()
				return err
			}
			if err := copyFile(w, in.path); err != nil {
				f.Close()
				return err
			}
			fmt.Println("  added", hdr.Name)
		}
		if err := zw.Close(); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		fmt.Println("Done:", outPath)
		return nil
	}

	partSize := int64(splitMB * 1_000_000)
	if partSize < 1024 {
		return fmt.Errorf("split size too small (min 0.1 MB)")
	}
	var created []string
	w, err := NewSplitZipWriter(partSize, func(i int) (*os.File, error) {
		p := partName(i)
		created = append(created, p)
		return os.Create(p)
	})
	if err != nil {
		return err
	}
	cleanup := func(err error) error {
		for _, p := range created {
			os.Remove(p)
		}
		return err
	}
	for _, in := range inputs {
		f, err := os.Open(in.path)
		if err != nil {
			return cleanup(err)
		}
		name := entryName(in.path, files)
		err = w.AddEntry(name, f, in.info.ModTime(), in.info.Size())
		f.Close()
		if err != nil {
			return cleanup(err)
		}
		fmt.Println("  added", name)
	}
	parts, err := w.Finish()
	if err != nil {
		return cleanup(err)
	}
	// Rename final part .zNN -> .zip
	finalZip := filepath.Join(outDir, outName+".zip")
	if err := os.Rename(created[len(created)-1], finalZip); err != nil {
		return cleanup(err)
	}
	fmt.Printf("Done: %d part(s) — %s ... %s\n", parts, filepath.Base(created[0]), filepath.Base(finalZip))
	return nil
}

func entryName(path string, roots []string) string {
	// If the file came from a directory argument, keep the path
	// relative to that directory's parent so the folder is preserved.
	for _, r := range roots {
		if info, err := os.Stat(r); err == nil && info.IsDir() {
			if rel, err := filepath.Rel(filepath.Dir(r), path); err == nil && !strings.HasPrefix(rel, "..") {
				return filepath.ToSlash(rel)
			}
		}
	}
	return filepath.Base(path)
}

func copyFile(w io.Writer, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

// --- Join mode ---

func isSplitPart(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if len(ext) == 4 && ext[1] == 'z' && ext[2] >= '0' && ext[2] <= '9' {
		return true
	}
	if ext == ".zip" {
		base := strings.TrimSuffix(path, filepath.Ext(path))
		if _, err := os.Stat(base + ".z01"); err == nil {
			return true
		}
	}
	return false
}

func joinAndExtract(anyPart string) error {
	dir := filepath.Dir(anyPart)
	base := filepath.Base(anyPart)
	stem := strings.TrimSuffix(base, filepath.Ext(base))

	// Collect parts in order: .z01, .z02, ..., then .zip
	var parts []string
	for i := 1; ; i++ {
		p := filepath.Join(dir, fmt.Sprintf("%s.z%02d", stem, i))
		if _, err := os.Stat(p); err != nil {
			break
		}
		parts = append(parts, p)
	}
	finalZip := filepath.Join(dir, stem+".zip")
	if _, err := os.Stat(finalZip); err != nil {
		return fmt.Errorf("final part %s.zip not found next to the other parts", stem)
	}
	parts = append(parts, finalZip)
	fmt.Printf("Joining %d parts...\n", len(parts))

	combined := filepath.Join(dir, stem+"-combined.zip")
	out, err := os.Create(combined)
	if err != nil {
		return err
	}
	for _, p := range parts {
		if err := copyFile(out, p); err != nil {
			out.Close()
			os.Remove(combined)
			return err
		}
		fmt.Println("  +", filepath.Base(p))
	}
	if err := out.Close(); err != nil {
		return err
	}

	// Extract combined (strip split signature handling: archive/zip
	// tolerates the leading PK\x07\x08 via its offset search in most
	// cases; if it fails, rewrite without the 4-byte signature).
	// Rewrite disk-relative offsets to logical ones for strict readers.
	var partSize int64
	if len(parts) > 1 {
		if fi, err := os.Stat(parts[0]); err == nil {
			partSize = fi.Size()
		}
	}
	if partSize > 0 {
		if err := fixupCombined(combined, partSize); err != nil {
			return err
		}
	}
	r, err := zip.OpenReader(combined)
	if err != nil {
		return fmt.Errorf("joined file is not a readable zip: %v", err)
	}
	defer r.Close()

	extractDir := filepath.Join(dir, stem+"-extracted")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return err
	}
	names := []string{}
	for _, f := range r.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	for _, f := range r.File {
		dest := filepath.Join(extractDir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(dest, extractDir) {
			return fmt.Errorf("unsafe path in archive: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(dest, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		wf, err := os.Create(dest)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(wf, rc)
		rc.Close()
		wf.Close()
		if err != nil {
			return err
		}
		fmt.Println("  extracted", f.Name)
	}
	fmt.Println("Done:", combined)
	fmt.Println("Extracted to:", extractDir)
	return nil
}

func stripSplitSignature(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) > 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 7 && data[3] == 8 {
		return os.WriteFile(path, data[4:], 0o644)
	}
	return fmt.Errorf("no split signature")
}

// fixupCombined rewrites a concatenated split archive into a plain
// single-disk zip that strict readers (Go archive/zip) accept:
// central-directory local-header offsets become logical offsets,
// disk numbers become 0, EOCD points at the real CD position.
func fixupCombined(path string, partSize int64) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// Find EOCD (last 22 bytes, no comment in our archives; scan anyway)
	eocd := -1
	for i := len(data) - 22; i >= 0 && i >= len(data)-22-65536; i-- {
		if data[i] == 'P' && data[i+1] == 'K' && data[i+2] == 5 && data[i+3] == 6 {
			eocd = i
			break
		}
	}
	if eocd < 0 {
		return fmt.Errorf("no end-of-central-directory found")
	}
	cdSize := int64(binaryLE32(data[eocd+12:]))
	cdLogical := int64(eocd) - cdSize
	if cdLogical < 0 {
		return fmt.Errorf("corrupt central directory size")
	}
	// Patch CD entries
	pos := cdLogical
	for pos+46 <= int64(eocd) {
		if !(data[pos] == 'P' && data[pos+1] == 'K' && data[pos+2] == 1 && data[pos+3] == 2) {
			break
		}
		nameLen := int64(binaryLE16(data[pos+28:]))
		extraLen := int64(binaryLE16(data[pos+30:]))
		commentLen := int64(binaryLE16(data[pos+32:]))
		diskStart := int64(binaryLE16(data[pos+34:]))
		localOff := int64(binaryLE32(data[pos+42:]))
		// zip64 extra may hold the real offset; our archives only use
		// it for >=4GB entries, where localOff field is still the
		// disk-relative offset (not 0xFFFFFFFF) per SplitZipWriter.
		logical := diskStart*partSize + localOff
		putLE32(data[pos+42:], uint32(logical))
		putLE16(data[pos+34:], 0)
		pos += 46 + nameLen + extraLen + commentLen
	}
	// Patch EOCD: this disk 0, CD disk 0, CD offset logical
	putLE16(data[eocd+4:], 0)
	putLE16(data[eocd+6:], 0)
	putLE32(data[eocd+16:], uint32(cdLogical))
	return os.WriteFile(path, data, 0o644)
}

func binaryLE16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }
func binaryLE32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
func putLE16(b []byte, v uint16) { b[0] = byte(v); b[1] = byte(v >> 8) }
func putLE32(b []byte, v uint32) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}
