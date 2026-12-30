//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

func spawnDaemon(exe string, args []string) error {
	const (
		detached         = 0x00000008
		newGroup         = 0x00000200
		breakawayFromJob = 0x01000000
		noWindow         = 0x08000000
	)
	try := func(flags uint32) error {
		c := exec.Command(exe, args...)
		c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags, HideWindow: true}
		if err := c.Start(); err != nil {
			return err
		}
		return c.Process.Release()
	}
	// Outlive the client's job object when it allows it, so the daemon is shared by later sessions too.
	if err := try(detached | newGroup | breakawayFromJob | noWindow); err == nil {
		return nil
	}
	return try(detached | newGroup | noWindow)
}
