//go:build !windows

package main

func maybeRunGUI(args []string) bool { return false }
