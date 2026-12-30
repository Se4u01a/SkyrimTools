package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMain(m *testing.M) {
	switch os.Getenv("BE_FAKE") {
	case "server":
		os.Exit(runFakeServer())
	case "grandchild":
		time.Sleep(60 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

var fakeInflight atomic.Int32
var fakeMaxInflight atomic.Int32

func runFakeServer() int {
	if os.Getenv("BE_SPAWN_GRANDCHILD") != "" {
		gc := exec.Command(os.Args[0])
		gc.Env = append(os.Environ(), "BE_FAKE=grandchild", "BE_SPAWN_GRANDCHILD=")
		if err := gc.Start(); err == nil {
			if f := os.Getenv("BE_GRANDCHILD_PID_FILE"); f != "" {
				_ = os.WriteFile(f, []byte(strconv.Itoa(gc.Process.Pid)), 0o644)
			}
		}
	}
	if os.Getenv("BE_CRASH_ON_CALL") == "1" {
		s := mcp.NewServer(&mcp.Implementation{Name: "crash", Version: "1"}, nil)
		mcp.AddTool(s, &mcp.Tool{Name: "boom", Description: "crash"},
			func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
				os.Exit(2)
				return nil, nil, nil
			})
		_ = s.Run(context.Background(), &mcp.StdioTransport{})
		return 0
	}

	s := mcp.NewServer(&mcp.Implementation{Name: "be-fake", Version: "1"}, nil)
	type delayIn struct {
		MS int `json:"ms"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "sleep", Description: "sleep and track concurrency"},
		func(ctx context.Context, req *mcp.CallToolRequest, in delayIn) (*mcp.CallToolResult, any, error) {
			cur := fakeInflight.Add(1)
			defer fakeInflight.Add(-1)
			for {
				prev := fakeMaxInflight.Load()
				if cur <= prev || fakeMaxInflight.CompareAndSwap(prev, cur) {
					break
				}
			}
			select {
			case <-time.After(time.Duration(in.MS) * time.Millisecond):
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("max=%d", cur)}}}, nil, nil
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			}
		})
	mcp.AddTool(s, &mcp.Tool{Name: "hang", Description: "block forever"},
		func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			time.Sleep(30 * time.Second)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "late"}}}, nil, nil
		})
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		return 1
	}
	return 0
}

func TestMaxConcurrentOneSerializesCalls(t *testing.T) {
	b := New(Spec{
		Name:          "serial",
		Command:       []string{os.Args[0]},
		StartTimeoutS: 10,
		CallTimeoutS:  10,
		MaxConcurrent: 1,
	}, append(os.Environ(), "BE_FAKE=server"), "t")
	defer b.Close()

	var wg sync.WaitGroup
	var errCount atomic.Int32
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := b.Call(context.Background(), "sleep", json.RawMessage(`{"ms":80}`), nil)
			if err != nil || res.IsError {
				errCount.Add(1)
				return
			}
			if tc, ok := res.Content[0].(*mcp.TextContent); !ok || tc.Text != "max=1" {
				t.Errorf("concurrent overlap observed inside serialized backend: %v", res.Content[0])
			}
		}()
	}
	wg.Wait()
	if errCount.Load() != 0 {
		t.Fatalf("%d calls failed", errCount.Load())
	}
}

func TestCallTimeoutStopsWedgedSerializedBackend(t *testing.T) {
	b := New(Spec{
		Name:          "wedged",
		Command:       []string{os.Args[0]},
		StartTimeoutS: 10,
		CallTimeoutS:  1,
		MaxConcurrent: 1,
	}, append(os.Environ(), "BE_FAKE=server"), "t")
	defer b.Close()

	_, err := b.Call(context.Background(), "hang", nil, nil)
	ge, ok := err.(*Error)
	if !ok || ge.Code != "TIMEOUT" {
		t.Fatalf("expected TIMEOUT error, got %v", err)
	}
	// Backend must have been stopped to clear the wedge, allowing a clean restart.
	if b.Snapshot().State != Stopped {
		t.Fatalf("expected stopped after wedged timeout, got %s", b.Snapshot().State)
	}
	res, err := b.Call(context.Background(), "sleep", json.RawMessage(`{"ms":10}`), nil)
	if err != nil || res.IsError {
		t.Fatalf("recovery call failed: %v %v", err, res)
	}
	if b.Snapshot().Starts != 2 {
		t.Fatalf("expected 2 starts after restart, got %d", b.Snapshot().Starts)
	}
}

func TestCrashLoopCircuitBreakerAndReset(t *testing.T) {
	b := New(Spec{
		Name:          "crasher",
		Command:       []string{os.Args[0]},
		StartTimeoutS: 10,
		CallTimeoutS:  5,
	}, append(os.Environ(), "BE_FAKE=server", "BE_CRASH_ON_CALL=1"), "t")
	defer b.Close()

	for i := 0; i < 3; i++ {
		_, err := b.Call(context.Background(), "boom", nil, nil)
		if err == nil {
			t.Fatalf("iter %d: expected crash error", i)
		}
		// Give watch() a moment to record the exit.
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if !b.Busy() {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	st := b.Snapshot()
	if st.State != Failed || st.CooldownUntil == "" {
		t.Fatalf("expected failed state with cooldown after 3 crashes, got %+v", st)
	}
	// Next call during cooldown fails fast with RetryAfterS > 0.
	_, err := b.Call(context.Background(), "boom", nil, nil)
	if ge, ok := err.(*Error); !ok || ge.Code != "BACKEND_FAILED" || ge.RetryAfterS <= 0 {
		t.Fatalf("expected cooldown BACKEND_FAILED with RetryAfterS, got %v", err)
	}
	b.Reset()
	if b.Snapshot().State != Stopped || b.Snapshot().CooldownUntil != "" {
		t.Fatalf("Reset did not clear cooldown: %+v", b.Snapshot())
	}
}
