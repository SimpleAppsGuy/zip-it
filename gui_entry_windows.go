//go:build windows

package main

import "strings"

func maybeRunGUI(args []string) bool {
	// CLI flags keep CLI behavior
	for _, a := range args {
		if a == "-s" || a == "--split" || a == "-o" || a == "--out" || a == "-h" || a == "--help" {
			return false
		}
	}
	mode := ""
	var files []string
	for _, a := range args {
		switch a {
		case "--compress":
			mode = "compress"
		case "--extract":
			mode = "extract"
		case "--install-context":
			installContextMenu()
			return true
		case "--remove-context":
			removeContextMenu()
			return true
		default:
			if !strings.HasPrefix(a, "-") {
				files = append(files, a)
			}
		}
	}
	runGUI(files, mode)
	return true
}
