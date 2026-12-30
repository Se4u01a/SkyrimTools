//go:build !windows

package backend

import (
	"os/exec"
	"sync"
	"syscall"
)

// prepareCmd places the backend in its own process group so Kill terminates grandchildren too.
func prepareCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

type procTree struct {
	mu     sync.Mutex
	pgid   int
	proc   *exec.Cmd
	killed bool
}

func attachTree(cmd *exec.Cmd) *procTree {
	pt := &procTree{proc: cmd}
	if cmd.Process != nil {
		pt.pgid = cmd.Process.Pid
	}
	return pt
}

func (p *procTree) Kill() {
	p.mu.Lock()
	if p.killed {
		p.mu.Unlock()
		return
	}
	p.killed = true
	pgid := p.pgid
	p.pgid = 0
	proc := p.proc
	p.mu.Unlock()
	if pgid > 0 {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		return
	}
	if proc != nil && proc.Process != nil {
		_ = proc.Process.Kill()
	}
}

func (p *procTree) Close() {
	p.Kill()
}
