package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Se4u01a/SkyrimTools/gateway/internal/backend"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/pipe"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/policy"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The test binary doubles as the fake backend: GW_FAKE=<mode> makes TestMain run an MCP server on stdio.
func TestMain(m *testing.M) {
	if mode := os.Getenv("GW_FAKE"); mode != "" {
		os.Exit(runFake(mode))
	}
	os.Exit(m.Run())
}

func runFake(mode string) int {
	if f := os.Getenv("GW_FAKE_STARTS"); f != "" {
		fh, _ := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		fmt.Fprintf(fh, "%d\n", os.Getpid())
		fh.Close()
	}
	if mode == "locked" {
		fmt.Fprintln(os.Stderr, "ghidra.framework.store.LockException: Unable to lock project! C:/fake/projects/skyrim")
		return 1
	}
	if mode == "missing" {
		fmt.Fprintln(os.Stderr, `Fake backend not found at "C:\nowhere\fake.exe". Run setup.`)
		return 1
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "fake", Version: "1"}, nil)
	type echoIn struct {
		Text string `json:"text"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "fake_echo", Description: "echo"},
		func(ctx context.Context, req *mcp.CallToolRequest, in echoIn) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "echo:" + in.Text}}}, nil, nil
		})
	type writeIn struct {
		OutPath string `json:"out_path"`
		Value   string `json:"value"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "fake_danger", Description: "dangerous mutation"},
		func(ctx context.Context, req *mcp.CallToolRequest, in writeIn) (*mcp.CallToolResult, any, error) {
			if f := os.Getenv("GW_FAKE_CALLS"); f != "" {
				fh, _ := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
				fmt.Fprintf(fh, "%s\n", in.Value)
				fh.Close()
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "mutated:" + in.Value}}}, nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "fake_slow", Description: "two progress notifications, then done"},
		func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			if tok := req.Params.GetProgressToken(); tok != nil {
				for i := 1; i <= 2; i++ {
					_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: tok, Progress: float64(i), Total: 2})
					time.Sleep(50 * time.Millisecond)
				}
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "slow done"}}}, nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "fake_die", Description: "the backend crashes"},
		func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			os.Exit(3)
			return nil, nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "fake_nogame", Description: "answers like SkyLink with the game closed"},
		func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			return nil, nil, fmt.Errorf("Cannot connect to Skyrim. Make sure the game is running with SKSE")
		})
	mcp.AddTool(s, &mcp.Tool{Name: "fake_register", Description: "adds a dynamic tool after start"},
		func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			mcp.AddTool(s, &mcp.Tool{Name: "fake_dynamic", Description: "registered at runtime"},
				func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
					return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "dynamic ok"}}}, nil, nil
				})
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "registered"}}}, nil, nil
		})
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		return 1
	}
	return 0
}

type harness struct {
	t      *testing.T
	pipe   string
	starts string
	calls  string
	cache  string
	d      *Daemon
	cancel context.CancelFunc
	done   chan error
}

func fakeSpec(name, mode string) backend.Spec {
	return backend.Spec{
		Name: name, Group: name, Prefix: name + "_", Strip: "fake_", Command: []string{os.Args[0]},
		StartTimeoutS: 20, IdleMinutes: 5, CallTimeoutS: 20,
		DefaultPermission: "read",
		MissingMarkers:    []string{"not found at"},
		GameMarkers:       []string{"Cannot connect to Skyrim"}, Remedy: "install the fake",
		LockedMarkers: []string{"LockException"}, LockedRemedy: "close the other one",
	}
}

var pipeSeq atomic.Int64

func startOpts(t *testing.T, cache, mode string, specs []backend.Spec, pcfg *policy.Config, repoDir string) *harness {
	t.Helper()
	tmp := t.TempDir()
	h := &harness{
		t:      t,
		pipe:   fmt.Sprintf("skyrim-gateway-test-%d-%d", os.Getpid(), pipeSeq.Add(1)),
		cache:  cache,
		starts: filepath.Join(tmp, "starts.txt"),
		calls:  filepath.Join(tmp, "calls.txt"),
		done:   make(chan error, 1),
	}
	env := append(os.Environ(), "GW_FAKE="+mode, "GW_FAKE_STARTS="+h.starts, "GW_FAKE_CALLS="+h.calls)
	h.d = New(Options{PipeName: h.pipe, Specs: specs, Env: env, CacheDir: cache, Policy: pcfg, RepoDir: repoDir})
	l, err := pipe.Listen(h.pipe)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	h.d.Discover(ctx, 0)
	go func() { h.done <- h.d.Serve(ctx, l) }()
	t.Cleanup(func() {
		h.d.Shutdown()
		cancel()
		<-h.done
	})
	return h
}

func start(t *testing.T, cache string, mode string) *harness {
	return startOpts(t, cache, mode, []backend.Spec{fakeSpec("f", mode)}, nil, "")
}

func (h *harness) client(onProgress func()) *mcp.ClientSession {
	h.t.Helper()
	conn, err := pipe.Dial(h.pipe, 5*time.Second)
	if err != nil {
		h.t.Fatal(err)
	}
	opts := &mcp.ClientOptions{}
	if onProgress != nil {
		opts.ProgressNotificationHandler = func(context.Context, *mcp.ProgressNotificationClientRequest) { onProgress() }
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, opts)
	cs, err := c.Connect(context.Background(), &mcp.IOTransport{Reader: conn, Writer: conn}, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { cs.Close() })
	return cs
}

func (h *harness) startCount() int {
	data, _ := os.ReadFile(h.starts)
	return len(strings.Fields(string(data)))
}

func (h *harness) callCount() int {
	data, _ := os.ReadFile(h.calls)
	return len(strings.Fields(string(data)))
}

func toolNames(t *testing.T, cs *mcp.ClientSession) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for tool, err := range cs.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		out[tool.Name] = true
	}
	return out
}

func waitTools(t *testing.T, cs *mcp.ClientSession, name string) map[string]bool {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		names := toolNames(t, cs)
		if names[name] {
			return names
		}
		if time.Now().After(deadline) {
			t.Fatalf("tool %s never appeared; have %v", name, names)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args any) *mcp.CallToolResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

func errCode(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if !res.IsError {
		t.Fatalf("want an error result, got %q", text(res))
	}
	var e backend.Error
	if err := json.Unmarshal([]byte(text(res)), &e); err != nil {
		t.Fatalf("error body is not JSON: %q", text(res))
	}
	return e.Code
}

func TestSharedBackendAndPrefix(t *testing.T) {
	h := start(t, t.TempDir(), "ok")
	a, b := h.client(nil), h.client(nil)
	names := waitTools(t, a, "f_echo")
	for _, want := range []string{"gateway_status", "gateway_restart", "gateway_discover", "gateway_call", "gateway_plan", "gateway_apply", "gateway_audit", "f_echo", "f_slow", "f_die"} {
		if !names[want] {
			t.Errorf("missing tool %s in %v", want, names)
		}
	}
	waitTools(t, b, "f_echo")
	var wg sync.WaitGroup
	for i, cs := range []*mcp.ClientSession{a, b, a, b} {
		wg.Add(1)
		go func(i int, cs *mcp.ClientSession) {
			defer wg.Done()
			res := call(t, cs, "f_echo", map[string]any{"text": fmt.Sprint(i)})
			if res.IsError || text(res) != fmt.Sprintf("echo:%d", i) {
				t.Errorf("call %d: %q", i, text(res))
			}
		}(i, cs)
	}
	wg.Wait()
	if n := h.startCount(); n != 1 {
		t.Errorf("backend started %d times, want 1", n)
	}
	var st statusOut
	if err := json.Unmarshal([]byte(text(call(t, a, "gateway_status", nil))), &st); err != nil {
		t.Fatal(err)
	}
	if st.Sessions != 2 || len(st.Backends) != 1 || st.Backends[0].State != backend.Ready || st.Backends[0].Tools != 6 {
		t.Errorf("status: %+v", st)
	}
}

func TestCacheMakesListingLazy(t *testing.T) {
	cache := t.TempDir()
	h1 := start(t, cache, "ok")
	waitTools(t, h1.client(nil), "f_echo")
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(cache, "schemas", "f.json")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("schema cache was not written")
		}
		time.Sleep(50 * time.Millisecond)
	}
	h1.d.Shutdown()

	h2 := start(t, cache, "ok")
	cs := h2.client(nil)
	if names := toolNames(t, cs); !names["f_echo"] {
		t.Fatalf("cached tools not listed: %v", names)
	}
	// gateway_discover works lazily from cache without starting the backend.
	discRes := call(t, cs, "gateway_discover", map[string]any{"query": "echo", "backend": "f"})
	if discRes.IsError || !strings.Contains(text(discRes), "f_echo") {
		t.Fatalf("discover from cache: %s", text(discRes))
	}
	if n := h2.startCount(); n != 0 {
		t.Fatalf("listing/discover started the backend %d times, want 0", n)
	}
	if res := call(t, cs, "f_echo", map[string]any{"text": "x"}); text(res) != "echo:x" {
		t.Fatalf("call: %q", text(res))
	}
	if n := h2.startCount(); n != 1 {
		t.Errorf("starts after the first call: %d, want 1", n)
	}
}

func TestCacheInvalidatedOnPrefixChange(t *testing.T) {
	cache := t.TempDir()
	s1 := fakeSpec("f", "ok")
	h1 := startOpts(t, cache, "ok", []backend.Spec{s1}, nil, "")
	waitTools(t, h1.client(nil), "f_echo")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(cache, "schemas", "f.json")); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	h1.d.Shutdown()

	s2 := s1
	s2.Prefix = "changed_"
	d2 := New(Options{Specs: []backend.Spec{s2}, CacheDir: cache})
	defer d2.Shutdown()
	if len(d2.uncachedBackends()) != 1 {
		t.Fatal("cache must be invalidated when prefix/command changes")
	}
}

func TestNotInstalled(t *testing.T) {
	h := start(t, t.TempDir(), "missing")
	cs := h.client(nil)
	deadline := time.Now().Add(15 * time.Second)
	for {
		var st statusOut
		_ = json.Unmarshal([]byte(text(call(t, cs, "gateway_status", nil))), &st)
		if len(st.Backends) == 1 && st.Backends[0].State == backend.NotInstalled {
			if st.Backends[0].Remedy != "install the fake" {
				t.Errorf("remedy: %+v", st.Backends[0])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never reported not_installed: %+v", st)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if names := toolNames(t, cs); names["f_echo"] {
		t.Errorf("a missing backend must list no tools: %v", names)
	}
	b := backend.New(fakeSpec("f", "missing"), append(os.Environ(), "GW_FAKE=missing"), "t")
	_, err := b.Call(context.Background(), "fake_echo", nil, nil)
	if e, ok := err.(*backend.Error); !ok || e.Code != "NOT_INSTALLED" {
		t.Errorf("direct call: %v", err)
	}
}

func TestCrashRestart(t *testing.T) {
	h := start(t, t.TempDir(), "ok")
	cs := h.client(nil)
	waitTools(t, cs, "f_die")
	if code := errCode(t, call(t, cs, "f_die", nil)); code != "BACKEND_FAILED" {
		t.Errorf("crash code %s", code)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		res := call(t, cs, "f_echo", map[string]any{"text": "again"})
		if !res.IsError && text(res) == "echo:again" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no restart: %q", text(res))
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n := h.startCount(); n != 2 {
		t.Errorf("starts %d, want 2", n)
	}
}

func TestProgressPassthrough(t *testing.T) {
	h := start(t, t.TempDir(), "ok")
	var got atomic.Int64
	cs := h.client(func() { got.Add(1) })
	waitTools(t, cs, "f_slow")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "f_slow", Meta: mcp.Meta{"progressToken": "mine"}})
	if err != nil || text(res) != "slow done" {
		t.Fatalf("slow: %v %v", err, res)
	}
	time.Sleep(200 * time.Millisecond)
	if got.Load() < 2 {
		t.Errorf("progress notifications: %d, want 2", got.Load())
	}
}

func TestGameNotRunning(t *testing.T) {
	h := start(t, t.TempDir(), "ok")
	cs := h.client(nil)
	waitTools(t, cs, "f_nogame")
	if code := errCode(t, call(t, cs, "f_nogame", nil)); code != "GAME_NOT_RUNNING" {
		t.Errorf("code %s", code)
	}
}

func TestSecondListenerRefused(t *testing.T) {
	h := start(t, "", "ok")
	if _, err := pipe.Listen(h.pipe); err == nil {
		t.Fatal("a second listener on the same pipe was allowed")
	}
}

func TestLocked(t *testing.T) {
	b := backend.New(fakeSpec("f", "locked"), append(os.Environ(), "GW_FAKE=locked"), "t")
	_, err := b.Call(context.Background(), "fake_echo", nil, nil)
	if e, ok := err.(*backend.Error); !ok || e.Code != "BACKEND_LOCKED" || e.Remedy != "close the other one" {
		t.Fatalf("call: %v", err)
	}
	if s := b.Snapshot(); s.State != backend.Locked || s.Remedy != "close the other one" {
		t.Errorf("snapshot: %+v", s)
	}
}

func TestEnsureCancelledDoesNotPenalize(t *testing.T) {
	b := backend.New(fakeSpec("f", "ok"), append(os.Environ(), "GW_FAKE=ok"), "t")
	defer b.Stop()
	for i := 0; i < 5; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := b.Ensure(ctx)
		if e, ok := err.(*backend.Error); !ok || e.Code != "CANCELLED" {
			t.Fatalf("iter %d: want CANCELLED, got %v", i, err)
		}
	}
	if s := b.Snapshot(); s.State != backend.Stopped {
		t.Fatalf("state after cancelled ensures: %s, want stopped", s.State)
	}
	res, err := b.Call(context.Background(), "fake_echo", json.RawMessage(`{"text":"ok"}`), nil)
	if err != nil || text(res) != "echo:ok" {
		t.Fatalf("call after cancelled ensures: %v %v", err, res)
	}
}

func TestConcurrentRefreshTools(t *testing.T) {
	cache := t.TempDir()
	env := append(os.Environ(), "GW_FAKE=ok")
	d := New(Options{Specs: []backend.Spec{fakeSpec("f", "ok")}, Env: env, CacheDir: cache})
	defer d.Shutdown()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.refreshTools(d.backends[0])
		}()
	}
	wg.Wait()
	entries, err := os.ReadDir(filepath.Join(cache, "schemas"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "f.json" {
		t.Fatalf("unexpected cache dir contents: %v", entries)
	}
}

func TestNameCollision(t *testing.T) {
	starts := filepath.Join(t.TempDir(), "starts.txt")
	env := append(os.Environ(), "GW_FAKE=ok", "GW_FAKE_STARTS="+starts)
	a, b := fakeSpec("a", "ok"), fakeSpec("b", "ok")
	a.Prefix, a.Strip, b.Prefix, b.Strip = "", "", "", ""
	d := New(Options{Specs: []backend.Spec{a, b}, Env: env})
	d.refreshTools(d.backends[0])
	d.refreshTools(d.backends[1])
	defer d.Shutdown()
	d.mu.Lock()
	defer d.mu.Unlock()
	if r := d.routes["fake_echo"]; r.b == nil || r.b.Name != "a" {
		t.Errorf("fake_echo routes to %+v, want backend a", r)
	}
	if r := d.routes["b_fake_echo"]; r.b == nil || r.b.Name != "b" || r.name != "fake_echo" {
		t.Errorf("b_fake_echo routes to %+v", r)
	}
}

func TestDynamicToolsListChanged(t *testing.T) {
	h := start(t, t.TempDir(), "ok")
	cs := h.client(nil)
	waitTools(t, cs, "f_register")
	if res := call(t, cs, "f_register", nil); res.IsError {
		t.Fatalf("f_register failed: %s", text(res))
	}
	waitTools(t, cs, "f_dynamic")
	if res := call(t, cs, "f_dynamic", nil); res.IsError || text(res) != "dynamic ok" {
		t.Fatalf("f_dynamic: %q", text(res))
	}
}

func TestPermissionPlanApplyPathGuardAndAudit(t *testing.T) {
	tmp := t.TempDir()
	mo2 := filepath.Join(tmp, "MO2")
	existingMod := filepath.Join(mo2, "mods", "OtherAuthor")
	_ = os.MkdirAll(existingMod, 0o755)
	_ = os.WriteFile(filepath.Join(existingMod, "meta.ini"), []byte("[General]\n"), 0o644)

	spec := fakeSpec("f", "ok")
	spec.DefaultPermission = "" // exercise least-privilege default (dangerous)
	pcfg := policy.DefaultConfig(nil, tmp)
	pcfg.Mo2Dir = mo2
	pcfg.ToolOverrides = map[string]policy.Level{
		"f_echo": policy.LevelRead,
	}

	h := startOpts(t, tmp, "ok", []backend.Spec{spec}, &pcfg, "")
	cs := h.client(nil)
	waitTools(t, cs, "f_danger")

	// Read override passes directly.
	if res := call(t, cs, "f_echo", map[string]any{"text": "hi"}); res.IsError || text(res) != "echo:hi" {
		t.Fatalf("echo override failed: %s", text(res))
	}

	// Direct dangerous call is blocked by Plan/Apply gate.
	if code := errCode(t, call(t, cs, "f_danger", map[string]any{"out_path": filepath.Join(tmp, "new.esp"), "value": "v1"})); code != "CONFIRMATION_REQUIRED" {
		t.Fatalf("direct dangerous call code=%s, want CONFIRMATION_REQUIRED", code)
	}

	// Recursive gateway_call is denied.
	if code := errCode(t, call(t, cs, "gateway_call", map[string]any{"tool": "gateway_call"})); code != "POLICY_DENIED" {
		t.Fatalf("recursive gateway_call code=%s, want POLICY_DENIED", code)
	}

	// Path guard blocks traversal and existing MO2 mod on gateway_plan too.
	for _, bad := range []string{"../escape.esp", filepath.Join(existingMod, "hack.esp"), "/x/ModOrganizer.ini"} {
		if code := errCode(t, call(t, cs, "gateway_plan", map[string]any{"tool": "f_danger", "arguments": map[string]any{"out_path": bad, "value": "bad"}})); code != "POLICY_DENIED" {
			t.Fatalf("plan %q code=%s, want POLICY_DENIED", bad, code)
		}
	}

	// Plan -> apply(confirm=false) rejected -> concurrent double apply executes exactly once.
	planRes := call(t, cs, "gateway_plan", map[string]any{"tool": "f_danger", "arguments": map[string]any{"out_path": filepath.Join(mo2, "mods", "MyPatch", "out.esp"), "value": "once"}})
	if planRes.IsError {
		t.Fatalf("plan failed: %s", text(planRes))
	}
	var plan policy.Plan
	if err := json.Unmarshal([]byte(text(planRes)), &plan); err != nil {
		t.Fatal(err)
	}
	if code := errCode(t, call(t, cs, "gateway_apply", map[string]any{"plan_id": plan.PlanID, "confirm": false})); code != "CONFIRMATION_REQUIRED" {
		t.Fatalf("apply confirm=false code=%s", code)
	}

	var okCount atomic.Int32
	var reusedCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := call(t, cs, "gateway_apply", map[string]any{"plan_id": plan.PlanID, "confirm": true})
			if !res.IsError && text(res) == "mutated:once" {
				okCount.Add(1)
			} else if errCode(t, res) == "PLAN_ALREADY_USED" {
				reusedCount.Add(1)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 || reusedCount.Load() != 5 || h.callCount() != 1 {
		t.Fatalf("double-apply: ok=%d reused=%d backendCalls=%d", okCount.Load(), reusedCount.Load(), h.callCount())
	}

	// Audit log contains blocked, denied, plan, and apply entries.
	auditRes := call(t, cs, "gateway_audit", map[string]any{"limit": 20})
	if auditRes.IsError || !strings.Contains(text(auditRes), `"apply"`) || !strings.Contains(text(auditRes), `"confirmation_required"`) {
		t.Fatalf("audit output unexpected: %s", text(auditRes))
	}
}

func TestReadOnlyAndStrictModes(t *testing.T) {
	tmp := t.TempDir()
	spec := fakeSpec("f", "ok")
	spec.DefaultPermission = "safe_write"

	roCfg := policy.DefaultConfig(nil, tmp)
	roCfg.Mode = policy.ModeReadOnly
	h1 := startOpts(t, tmp, "ok", []backend.Spec{spec}, &roCfg, "")
	cs1 := h1.client(nil)
	waitTools(t, cs1, "f_echo")
	if code := errCode(t, call(t, cs1, "f_echo", map[string]any{"text": "no"})); code != "POLICY_DENIED" {
		t.Fatalf("readonly safe_write code=%s, want POLICY_DENIED", code)
	}
	h1.d.Shutdown()

	stCfg := policy.DefaultConfig(nil, tmp)
	stCfg.Mode = policy.ModeStrict
	h2 := startOpts(t, tmp, "ok", []backend.Spec{spec}, &stCfg, "")
	cs2 := h2.client(nil)
	waitTools(t, cs2, "f_echo")
	if code := errCode(t, call(t, cs2, "gateway_call", map[string]any{"tool": "f_echo", "arguments": map[string]any{"text": "gate"}})); code != "CONFIRMATION_REQUIRED" {
		t.Fatalf("strict safe_write code=%s, want CONFIRMATION_REQUIRED", code)
	}
}

func waitDiscovered(t *testing.T, cs *mcp.ClientSession, want ...string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		res := call(t, cs, "gateway_discover", map[string]any{"limit": 200})
		if !res.IsError {
			var out discoverOut
			if json.Unmarshal([]byte(text(res)), &out) == nil {
				found := map[string]bool{}
				for _, dt := range out.Tools {
					found[dt.Name] = true
				}
				all := true
				for _, name := range want {
					if !found[name] {
						all = false
						break
					}
				}
				if all {
					return
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("tools %v were not discovered in time", want)
}

func TestLazyToolLoadingPerSession(t *testing.T) {
	tmp := t.TempDir()
	a, b := fakeSpec("a", "ok"), fakeSpec("b", "ok")
	a.Group, b.Group = "grp_a", "grp_b"
	pcfg := policy.DefaultConfig(nil, tmp)
	pcfg.LazyTools = true
	h := startOpts(t, tmp, "ok", []backend.Spec{a, b}, &pcfg, "")

	sa, sb := h.client(nil), h.client(nil)
	waitDiscovered(t, sa, "a_echo", "b_echo")
	// Initially both sessions see ONLY gateway_* tools.
	na := toolNames(t, sa)
	if na["a_echo"] || na["b_echo"] || !na["gateway_enable"] {
		t.Fatalf("lazy initial tools wrong: %v", na)
	}
	// Unified gateway_call still reaches unloaded tool!
	if res := call(t, sa, "gateway_call", map[string]any{"tool": "b_echo", "arguments": map[string]any{"text": "via-call"}}); res.IsError || text(res) != "echo:via-call" {
		t.Fatalf("gateway_call unloaded tool failed: %s", text(res))
	}
	// Enable grp_a in session A only, grp_b in session B only.
	if res := call(t, sa, "gateway_enable", map[string]any{"groups": []string{"grp_a"}}); res.IsError {
		t.Fatalf("enable grp_a failed: %s", text(res))
	}
	if res := call(t, sb, "gateway_enable", map[string]any{"groups": []string{"grp_b"}}); res.IsError {
		t.Fatalf("enable grp_b failed: %s", text(res))
	}
	na2 := waitTools(t, sa, "a_echo")
	nb2 := waitTools(t, sb, "b_echo")
	if na2["b_echo"] || nb2["a_echo"] {
		t.Fatalf("session isolation broken: A=%v B=%v", na2, nb2)
	}
}

func TestGatewayKnowledgeTool(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	h := startOpts(t, t.TempDir(), "ok", nil, nil, root)
	cs := h.client(nil)
	waitTools(t, cs, "gateway_knowledge")
	res := call(t, cs, "gateway_knowledge", map[string]any{"query": "GetActorValue", "domain": "papyrus", "limit": 3})
	if res.IsError || !strings.Contains(text(res), "papyrus-reference") {
		t.Fatalf("gateway_knowledge failed: %s", text(res))
	}
}
