//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

// runGUI shows the one-window Zip It interface.
// initialFiles: files passed from Explorer / drag-and-drop / right-click.
// mode: "" (auto), "compress", "extract"
func runGUI(initialFiles []string, mode string) {
	var mw *walk.MainWindow
	var fileList *walk.ListBox
	var status *walk.Label
	var nameEdit *walk.LineEdit
	var customEdit *walk.LineEdit
	var formatZip, format7z *walk.RadioButton
	var splitRadios []*walk.RadioButton
	var goBtn *walk.PushButton
	var openFolderBtn *walk.PushButton
	var progress *walk.ProgressBar

	files := append([]string{}, initialFiles...)
	lastOutDir := ""

	splitOptions := []struct {
		label string
		mb    float64 // -1 = custom
	}{
		{"No split", 0},
		{"10 MB", 10},
		{"25 MB — Muse / Discord", 25},
		{"50 MB", 50},
		{"Custom MB:", -1},
	}

	refreshList := func() {
		items := make([]string, len(files))
		for i, f := range files {
			items[i] = filepath.Base(f)
		}
		fileList.SetModel(items)
		if len(files) == 1 {
			base := filepath.Base(files[0])
			stem := strings.TrimSuffix(base, filepath.Ext(base))
			nameEdit.SetText(stem)
		} else if len(files) > 1 && nameEdit.Text() == "" {
			nameEdit.SetText("archive")
		}
		extractMode := len(files) == 1 && isArchive(files[0])
		if mode == "extract" {
			extractMode = true
		}
		if mode == "compress" {
			extractMode = false
		}
		if extractMode {
			goBtn.SetText("Extract")
			status.SetText("Archive ready. Extract creates a folder next to it.")
		} else if len(files) > 0 {
			goBtn.SetText("Compress")
			status.SetText(fmt.Sprintf("%d item(s) ready.", len(files)))
		} else {
			goBtn.SetText("Compress")
			status.SetText("Add files, or right-click files in Explorer and choose Zip It.")
		}
	}

	addFiles := func() {
		dlg := new(walk.FileDialog)
		dlg.Title = "Choose files to compress"
		dlg.Filter = "All files (*.*)|*.*"
		if ok, _ := dlg.ShowOpenMultiple(mw); ok {
			files = append(files, dlg.FilePaths...)
			refreshList()
		}
	}
	addFolder := func() {
		dlg := new(walk.FileDialog)
		dlg.Title = "Choose a folder to compress"
		if ok, _ := dlg.ShowBrowseFolder(mw); ok {
			files = append(files, dlg.FilePath)
			refreshList()
		}
	}

	doGo := func() {
		if len(files) == 0 {
			status.SetText("Add some files first.")
			return
		}
		extractMode := len(files) == 1 && isArchive(files[0])
		if mode == "extract" {
			extractMode = true
		}
		if mode == "compress" {
			extractMode = false
		}
		goBtn.SetEnabled(false)
		openFolderBtn.SetVisible(false)
		progress.SetVisible(true)
		progress.SetRange(0, 0)
		progress.SetValue(0)
		if extractMode {
			status.SetText("Extracting... please wait")
		} else {
			status.SetText("Compressing... please wait")
		}
		go func() {
			var result string
			var err error
			if extractMode {
				err = extractArchive(files[0], "", nil)
				lastOutDir = filepath.Dir(files[0])
				result = "Extracted next to the archive."
			} else {
				format := "zip"
				if format7z.Checked() {
					format = "7z"
				}
				splitMB := 0.0
				for i, r := range splitRadios {
					if r.Checked() {
						if splitOptions[i].mb < 0 {
							v, perr := strconv.ParseFloat(strings.TrimSpace(customEdit.Text()), 64)
							if perr != nil || v <= 0 {
								err = fmt.Errorf("custom split size must be a number of MB, like 25")
							}
							splitMB = v
						} else {
							splitMB = splitOptions[i].mb
						}
					}
				}
				outName := strings.TrimSpace(nameEdit.Text())
				if outName == "" {
					outName = "archive"
				}
				outDir := filepath.Dir(files[0])
				lastOutDir = outDir
				var created []string
				if err == nil {
					created, err = createArchive(files, outDir, outName, format, splitMB, nil)
				}
				if err == nil {
					if len(created) == 1 {
						result = "Done: " + filepath.Base(created[0])
					} else {
						result = fmt.Sprintf("Done: %d parts, %s ... %s", len(created),
							filepath.Base(created[0]), filepath.Base(created[len(created)-1]))
					}
				}
			}
			mw.Synchronize(func() {
				goBtn.SetEnabled(true)
				progress.SetVisible(false)
				if err != nil {
					status.SetText("Error: " + err.Error())
					walk.MsgBox(mw, "Zip It", "Something went wrong:\n\n"+err.Error(), walk.MsgBoxIconError)
				} else {
					status.SetText("\u2713 " + result)
					openFolderBtn.SetVisible(true)
					walk.MsgBox(mw, "Zip It", result, walk.MsgBoxIconInformation)
				}
			})
		}()
	}

	splitRadios = make([]*walk.RadioButton, len(splitOptions))
	splitWidgets := []Widget{}
	for i, opt := range splitOptions {
		splitWidgets = append(splitWidgets, RadioButton{
			Text:     opt.label,
			AssignTo: &splitRadios[i],
		})
	}
	splitWidgets = append(splitWidgets, LineEdit{
		AssignTo: &customEdit,
		Text:     "25",
		MaxSize:  Size{Width: 70, Height: 0},
	})

	err := MainWindow{
		AssignTo: &mw,
		Title:    "Zip It",
		MinSize: Size{Width: 520, Height: 560},
		Layout:  VBox{},
		OnDropFiles: func(dropFiles []string) {
			files = append(files, dropFiles...)
			refreshList()
		},
		Children: []Widget{
			Label{Text: "Files", Font: Font{Bold: true, PointSize: 11}},
			ListBox{
				AssignTo: &fileList,
				MinSize:  Size{Height: 140},
			},
			Composite{
				Layout: HBox{},
				Children: []Widget{
					PushButton{Text: "Add files...", OnClicked: addFiles},
					PushButton{Text: "Add folder...", OnClicked: addFolder},
					PushButton{Text: "Clear", OnClicked: func() {
						files = nil
						refreshList()
					}},
					HSpacer{},
				},
			},
			Label{Text: "Archive name", Font: Font{Bold: true, PointSize: 11}},
			LineEdit{AssignTo: &nameEdit, Text: "archive"},
			Label{Text: "Format", Font: Font{Bold: true, PointSize: 11}},
			Composite{
				Layout: HBox{},
				Children: []Widget{
					RadioButton{Text: "ZIP \u2014 opens everywhere", AssignTo: &formatZip},
					RadioButton{Text: "7z \u2014 smaller", AssignTo: &format7z},
					HSpacer{},
				},
			},
			Label{Text: "Split into parts (for sending)", Font: Font{Bold: true, PointSize: 11}},
			Composite{
				Layout:   Grid{Columns: 3},
				Children: splitWidgets,
			},
			PushButton{
				AssignTo:  &goBtn,
				Text:      "Compress",
				Font:      Font{Bold: true, PointSize: 13},
				MinSize:   Size{Height: 44},
				OnClicked: doGo,
			},
			PushButton{
				AssignTo: &openFolderBtn,
				Text:     "Open folder",
				Visible:  false,
				OnClicked: func() {
					if lastOutDir != "" {
						exec.Command("explorer.exe", lastOutDir).Start()
					}
				},
			},
			Label{AssignTo: &status, Text: "", Font: Font{Bold: true, PointSize: 12}},
			ProgressBar{AssignTo: &progress, Visible: false},
			Composite{
				Layout: HBox{},
				Children: []Widget{
					PushButton{Text: "Add Zip It to right-click menu", OnClicked: func() {
						if err := installContextMenu(); err != nil {
							status.SetText("Error: " + err.Error())
						} else {
							status.SetText("Done. Right-click a file → Show more options → Zip It.")
						}
					}},
					PushButton{Text: "Remove from right-click menu", OnClicked: func() {
						if err := removeContextMenu(); err != nil {
							status.SetText("Error: " + err.Error())
						} else {
							status.SetText("Removed from right-click menu.")
						}
					}},
					HSpacer{},
				},
			},
			Label{Text: "Free & open source. Creates ZIP/7z, extracts ZIP/7z/RAR. Uses parts of 7-Zip (LGPL) — www.7-zip.org"},
		},
	}.Create()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	formatZip.SetChecked(true)
	splitRadios[0].SetChecked(true)
	refreshList()
	mw.Run()
}
