package pipe

import (
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

var testPipeSeq atomic.Int64

func TestValidateName(t *testing.T) {
	for _, good := range []string{"skyrim-gateway-user", "gw_test.1", "a"} {
		if err := ValidateName(good); err != nil {
			t.Errorf("ValidateName(%q) unexpected error: %v", good, err)
		}
	}
	for _, bad := range []string{"", "../evil", "a/b", `a\b`, "-starts-dash", "has space", "a..b"} {
		if err := ValidateName(bad); err == nil {
			t.Errorf("ValidateName(%q) expected error, got nil", bad)
		}
	}
}

func TestListenDialAndExclusive(t *testing.T) {
	name := fmt.Sprintf("skyrim-gw-pipetest-%d-%d", os.Getpid(), testPipeSeq.Add(1))
	l, err := Listen(name)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer l.Close()

	if _, err := Listen(name); err == nil {
		t.Fatal("expected second Listen on same pipe name to fail")
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := l.Accept()
		if err == nil {
			_, _ = conn.Write([]byte("pong"))
			_ = conn.Close()
		}
	}()

	c, err := Dial(name, 2*time.Second)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	buf := make([]byte, 4)
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := c.Read(buf)
	_ = c.Close()
	<-done
	if err != nil || string(buf[:n]) != "pong" {
		t.Fatalf("roundtrip: n=%d buf=%q err=%v", n, buf[:n], err)
	}
}
