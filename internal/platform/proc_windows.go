//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/kukv/hashigo/internal/i18n"
	"golang.org/x/sys/windows"
)

// Child は Job Object に入れて動かしている子プロセス。
// Job Object はスロットごとに1つ作るので、1スロットだけを止められる。
type Child struct {
	Process *os.Process
	job     windows.Handle
}

// StartChild は cmd を新しいプロセスグループで起動し、KILL_ON_JOB_CLOSE の Job Object に入れる。
// hashigo が異常終了してハンドルが閉じても、子（ssh.exe が起動する ProxyJump の ssh.exe も含む）は残らない。
func StartChild(cmd *exec.Cmd) (*Child, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	job, err := newKillOnCloseJob()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("platform.job_create_failed"), err)
	}
	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	if err := assignToJob(job, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = windows.CloseHandle(job)
		return nil, fmt.Errorf("%s: %w", i18n.T("platform.job_assign_failed"), err)
	}
	return &Child{Process: cmd.Process, job: job}, nil
}

func newKillOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil { //nolint:gosec // Windows API が構造体へのポインタを要求するため
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func assignToJob(job windows.Handle, pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid)) //nolint:gosec // pid は OS が返す 32 ビット以内の値なので切り詰めは起きない
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	return windows.AssignProcessToJobObject(job, h)
}

// Terminate は Job Object ごと終了させる。Windows には SIGTERM に当たるものが無い。
func (c *Child) Terminate() error { return windows.TerminateJobObject(c.job, 1) }

// Kill は Job Object ごと終了させる。
func (c *Child) Kill() error { return windows.TerminateJobObject(c.job, 1) }

// Close は Job Object のハンドルを閉じる。プロセスが終わったあとに呼ぶ。
func (c *Child) Close() { _ = windows.CloseHandle(c.job) }

// StartDetached は cmd を、見えないコンソールを持つ新しいプロセスグループで起動する。
// 元の端末を閉じても止まらず、子の ssh.exe もウィンドウを開かない。
func StartDetached(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | syscall.CREATE_NEW_PROCESS_GROUP}
	return cmd.Start()
}

// StopProcess は pid のプロセスを終了させる。Windows には SIGTERM に当たるものが無い。
// 子の ssh.exe は KILL_ON_JOB_CLOSE の Job Object に入っているので一緒に終わる。状態ファイルは呼び出し側が消す。
func StopProcess(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	defer func() { _ = p.Release() }()
	return p.Kill()
}
