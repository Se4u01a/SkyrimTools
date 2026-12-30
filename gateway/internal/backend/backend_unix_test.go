//go:build !windows

package backend

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestProcessTreeKilledOnStop(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "gc.pid")
	b := New(Spec{
		Name:          "tree",
		Command:       []string{os.Args[0]},
		StartTimeoutS: 10,
		CallTimeoutS:  5,
	}, append(os.Environ(), "BE_FAKE=server", "BE_SPAWN_GRANDCHILD=1", "BE_GRANDCHILD_PID_FILE="+pidFile), "t")
	if _, err := b.Ensure(context.Background()); err != nil {
		t.Fatal(err)
	}
	var pid int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if p, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && p > 0 {
				pid = p
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if pid == 0 {
		b.Close()
		t.Fatal("grandchild pid file not written")
	}
	if pidDead(pid) {
		b.Close()
		t.Fatalf("grandchild pid %d already dead before Close()", pid)
	}
	b.Close()
	// Give kernel a brief moment to terminate/reap the killed process group.
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if pidDead(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("grandchild pid %d survived backend Close()", pid)
}

func pidDead(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return true
	}
	if runtime.GOOS == "linux" {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return true
		}
		if idx := strings.LastIndexByte(string(raw), ')'); idx >= 0 && idx+2 < len(raw) {
			state := raw[idx+2]
			if state == 'Z' || state == 'X' {
				return true
			}
		}
	}
	return false
}
