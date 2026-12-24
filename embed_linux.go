//go:build linux

package main

import (
	_ "embed"
	"os/exec"
)

//go:embed assets/7zz
var sevenZipExeData []byte

var sevenZipFiles = map[string][]byte{
	"7zz": sevenZipExeData,
}

const sevenZipExe = "7zz"

func hideConsole(cmd *exec.Cmd) {}
