//go:build !windows

package gitrepo

import "os/exec"

// gitCommand est la commande git du système.
func gitCommand() string { return "git" }

func prepare(*exec.Cmd) {}
