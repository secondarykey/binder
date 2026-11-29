//go:build !windows

package api

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/xerrors"
)

// setAgentProcAttr は、エージェントの CLI を自分のプロセスグループで起動する（止めるときに子までまとめて止めるため）。
func setAgentProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killAgentTree は、エージェントのプロセスグループ（子の binder-mcp を含む）に SIGTERM を送る。
func killAgentTree(p *os.Process) error {
	if err := syscall.Kill(-p.Pid, syscall.SIGTERM); err != nil {
		if kerr := p.Kill(); kerr != nil {
			return xerrors.Errorf("syscall.Kill() error: %v, Kill() error: %w", err, kerr)
		}
	}
	return nil
}
