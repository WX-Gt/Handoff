//go:build !windows

package agentcli

import "os/exec"

func applyCodexProxy(*exec.Cmd)    {}
func systemProxy(...string) string { return "" }
