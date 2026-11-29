//go:build windows

package api

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/xerrors"
)

// createNoWindow は CREATE_NO_WINDOW。画面のアプリから CLI（コンソールのアプリ）を起動したときに黒い窓を出さない
const createNoWindow = 0x08000000

// setAgentProcAttr は、エージェントの CLI をコンソールの窓なしで起動する。
func setAgentProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

// killAgentTree は、エージェントとその子（binder-mcp など）をまとめて止める。
// Windows は親を止めても子が残るので、taskkill の /T でプロセスツリーごと止める。
// コンソールのアプリは閉じる知らせ（WM_CLOSE）を受けないので /F で止める。
func killAgentTree(p *os.Process) error {
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(p.Pid))
	setAgentProcAttr(kill)
	if out, err := kill.CombinedOutput(); err != nil {
		// taskkill が使えなければ、せめて親だけは止める
		if kerr := p.Kill(); kerr != nil {
			return xerrors.Errorf("taskkill error: %v (%s), Kill() error: %w", err, out, kerr)
		}
	}
	return nil
}
