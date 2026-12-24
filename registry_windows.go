//go:build windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

// Right-click menu via per-user registry (no admin needed).
// Entries appear under "Show more options" on Windows 11,
// same tier as 7-Zip. Structure:
//   HKCU\Software\Classes\*\shell\ZipIt  (MUIVerb, SubCommands)
//   HKCU\Software\Classes\*\shell\ZipIt\shell\compress\command
//   ... extract
// Same for Directory\shell\ZipIt.

var contextRoots = []string{
	`Software\Classes\*\shell\ZipIt`,
	`Software\Classes\Directory\shell\ZipIt`,
}

func installContextMenu() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	for _, root := range contextRoots {
		if err := setKey(root, map[string]string{
			"MUIVerb":     "Zip It",
			"SubCommands": "",
			"Icon":        exe,
		}); err != nil {
			return err
		}
		if err := setKey(root+`\shell\compress`, map[string]string{
			"MUIVerb": "Compress with Zip It...",
		}); err != nil {
			return err
		}
		if err := setKey(root+`\shell\compress\command`, map[string]string{
			"": fmt.Sprintf(`"%s" --compress "%%1"`, exe),
		}); err != nil {
			return err
		}
		if err := setKey(root+`\shell\extract`, map[string]string{
			"MUIVerb": "Extract with Zip It",
		}); err != nil {
			return err
		}
		if err := setKey(root+`\shell\extract\command`, map[string]string{
			"": fmt.Sprintf(`"%s" --extract "%%1"`, exe),
		}); err != nil {
			return err
		}
	}
	return nil
}

func setKey(path string, values map[string]string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, val := range values {
		if err := k.SetStringValue(name, val); err != nil {
			return err
		}
	}
	return nil
}

func removeContextMenu() error {
	for _, root := range contextRoots {
		// Delete deepest first
		for _, sub := range []string{
			`\shell\compress\command`, `\shell\compress`,
			`\shell\extract\command`, `\shell\extract`,
			`\shell`, ``,
		} {
			registry.DeleteKey(registry.CURRENT_USER, root+sub)
		}
	}
	return nil
}
