//go:build !windows

package pipe

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

func socketDir() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("skyrim-gateway-pipes-%d", os.Getuid()))
}

// Path returns the Unix domain socket path for a validated pipe name.
func Path(name string) string {
	return filepath.Join(socketDir(), stripPrefix(name)+".sock")
}

type unixListener struct {
	net.Listener
	path     string
	lockFile *os.File
	once     sync.Once
}

func (l *unixListener) Close() error {
	var err error
	l.once.Do(func() {
		err = l.Listener.Close()
		_ = os.Remove(l.path)
		if l.lockFile != nil {
			_ = l.lockFile.Close()
		}
	})
	return err
}

// Listen creates a user-private Unix domain socket (dir 0700, socket 0600),
// using a sibling flock file so checking exclusivity never connects to an active listener.
func Listen(name string) (net.Listener, error) {
	if err := ValidateName(name); err != nil {
		return nil, err
	}
	dir := socketDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, err
	}
	p := Path(name)
	lockPath := p + ".lock"
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lf.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, fmt.Errorf("pipe %s already in use: %w", p, syscall.EADDRINUSE)
		}
		return nil, err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = lf.Close()
		return nil, err
	}
	l, err := net.Listen("unix", p)
	if err != nil {
		_ = lf.Close()
		return nil, err
	}
	if err := os.Chmod(p, 0o600); err != nil {
		_ = l.Close()
		_ = os.Remove(p)
		_ = lf.Close()
		return nil, err
	}
	return &unixListener{Listener: l, path: p, lockFile: lf}, nil
}

// Dial connects to a running daemon over its Unix domain socket.
func Dial(name string, timeout time.Duration) (net.Conn, error) {
	if err := ValidateName(name); err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", Path(name), timeout)
}
