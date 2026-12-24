//go:build windows

package main

import (
	_ "embed"
	"os/exec"
	"syscall"
)

//go:embed assets/7z.exe
var sevenZipExeData []byte

//go:embed assets/7z.dll
var sevenZipDllData []byte

var sevenZipFiles = map[string][]byte{
	"7z.exe": sevenZipExeData,
	"7z.dll": sevenZipDllData,
}

const sevenZipExe = "7z.exe"

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
