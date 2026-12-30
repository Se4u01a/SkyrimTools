package backend

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// treeCommandTransport runs a child process over stdio and shuts down its entire
// process tree (Job Object on Windows, process group on Unix) when closed.
type treeCommandTransport struct {
	cmd               *exec.Cmd
	terminateDuration time.Duration
	onTree            func(*procTree)
}

func (t *treeCommandTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	stdout, err := t.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stdin, err := t.cmd.StdinPipe()
	if err != nil {
		_ = stdout.Close()
		return nil, err
	}
	prepareCmd(t.cmd)
	if err := t.cmd.Start(); err != nil {
		_ = stdout.Close()
		_ = stdin.Close()
		return nil, err
	}
	tree := attachTree(t.cmd)
	if t.onTree != nil {
		t.onTree(tree)
	}
	td := t.terminateDuration
	if td <= 0 {
		td = 3 * time.Second
	}
	waitCh := make(chan error, 1)
	go func() {
		err := t.cmd.Wait()
		tree.Close()
		waitCh <- err
	}()
	tw := &treeWriteCloser{
		stdin:             stdin,
		tree:              tree,
		waitCh:            waitCh,
		terminateDuration: td,
	}
	return (&mcp.IOTransport{Reader: io.NopCloser(stdout), Writer: tw}).Connect(ctx)
}

type treeWriteCloser struct {
	stdin             io.WriteCloser
	tree              *procTree
	waitCh            <-chan error
	terminateDuration time.Duration
	closeOnce         sync.Once
	closeErr          error
}

func (w *treeWriteCloser) Write(p []byte) (int, error) {
	return w.stdin.Write(p)
}

func (w *treeWriteCloser) Close() error {
	w.closeOnce.Do(func() {
		_ = w.stdin.Close()
		select {
		case err := <-w.waitCh:
			w.closeErr = err
			return
		case <-time.After(w.terminateDuration):
		}
		w.tree.Kill()
		select {
		case err := <-w.waitCh:
			w.closeErr = err
		case <-time.After(2 * time.Second):
			w.closeErr = fmt.Errorf("unresponsive subprocess tree")
		}
	})
	return w.closeErr
}
