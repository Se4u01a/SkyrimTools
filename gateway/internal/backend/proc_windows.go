//go:build windows

package backend

import (
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// prepareCmd keeps a console child (cmd.exe running a launcher) from flashing a window.
func prepareCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

type procTree struct {
	mu     sync.Mutex
	job    windows.Handle
	proc   *exec.Cmd
	killed bool
}

// attachTree assigns cmd to a Job Object with KILL_ON_JOB_CLOSE so stopping the
// backend terminates cmd.exe and every child process (java.exe, housecarl, etc.).
// If job assignment is denied (for example under an older restricted job), it
// falls back gracefully to TerminateProcess on the direct child.
func attachTree(cmd *exec.Cmd) *procTree {
	pt := &procTree{proc: cmd}
	if cmd.Process == nil {
		return pt
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return pt
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(job)
		return pt
	}
	ph, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return pt
	}
	err = windows.AssignProcessToJobObject(job, ph)
	_ = windows.CloseHandle(ph)
	if err != nil {
		_ = windows.CloseHandle(job)
		return pt
	}
	pt.job = job
	return pt
}

func (p *procTree) Kill() {
	p.mu.Lock()
	if p.killed {
		p.mu.Unlock()
		return
	}
	p.killed = true
	job := p.job
	p.job = 0
	proc := p.proc
	p.mu.Unlock()
	if job != 0 {
		_ = windows.CloseHandle(job)
		return
	}
	if proc != nil && proc.Process != nil {
		_ = proc.Process.Kill()
	}
}

func (p *procTree) Close() {
	p.mu.Lock()
	p.killed = true
	job := p.job
	p.job = 0
	p.mu.Unlock()
	if job != 0 {
		_ = windows.CloseHandle(job)
	}
}
