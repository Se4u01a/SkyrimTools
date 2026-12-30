// Package daemon is the shared facade process: one per user, one MCP server for every connected client session,
// one child process per backend.
package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Se4u01a/SkyrimTools/gateway/internal/backend"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/knowledge"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/pipe"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/policy"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ErrAlreadyRunning means another daemon owns the pipe; the caller just exits.
var ErrAlreadyRunning = errors.New("another skyrim-gateway daemon is already running")

const schemaCacheVersion = 1

var safeCacheName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// Options configure one daemon.
type Options struct {
	PipeName string
	Specs    []backend.Spec
	Env      []string       // backend environment
	CacheDir string         // schema cache and default audit.jsonl dir; "" disables disk writes
	RepoDir  string         // repository root for gateway_knowledge; "" disables it
	Policy   *policy.Config // optional policy override; nil uses policy.DefaultConfig(Env, CacheDir)
	IdleExit time.Duration
	Version  string
	Logger   *log.Logger
}

type route struct {
	b    *backend.Backend
	name string // the backend's own tool name
	tool *mcp.Tool
}

type progressTarget struct {
	ss    *mcp.ServerSession
	token any
}

// Daemon is exported for tests; Run is the normal entry point.
type Daemon struct {
	opts     Options
	server   *mcp.Server
	backends []*backend.Backend
	byName   map[string]*backend.Backend
	log      *log.Logger
	policy   policy.Config
	plans    *policy.PlanStore
	audit    *policy.AuditLogger
	kb       *knowledge.Index

	runCtx    context.Context
	runCancel context.CancelFunc

	mu             sync.Mutex
	rawTools       map[string][]*mcp.Tool          // backend name -> latest backend tool list
	routes         map[string]route                // facade name -> backend tool
	registered     map[string]bool                 // facade names currently registered on d.server
	builtinTools   map[string]*mcp.Tool            // gateway_* tools for discovery
	sessionGroups  map[mcp.Session]map[string]bool // session -> enabled group/backend names (used when LazyTools)
	refreshMu      map[string]*sync.Mutex          // serializes refreshTools per backend
	refreshedStart map[string]int                  // backend name -> Starts count last refreshed
	sessions       int
	lastSeen       time.Time

	discoverReadyOnce sync.Once
	discoverReady     chan struct{}

	progSeq  atomic.Int64
	progress sync.Map // rewritten token -> progressTarget
	quit     chan struct{}
	quitOnce sync.Once
}

// New builds the daemon and registers the cached tools; it starts nothing.
func New(opts Options) *Daemon {
	if opts.Logger == nil {
		opts.Logger = log.New(io.Discard, "", 0)
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}
	pcfg := policy.DefaultConfig(opts.Env, opts.CacheDir)
	if opts.Policy != nil {
		pcfg = *opts.Policy
		if pcfg.GameDir == "" {
			pcfg.GameDir = policy.DefaultConfig(opts.Env, opts.CacheDir).GameDir
		}
		if pcfg.Mo2Dir == "" {
			pcfg.Mo2Dir = policy.DefaultConfig(opts.Env, opts.CacheDir).Mo2Dir
		}
		if pcfg.AuditLogPath == "" && opts.CacheDir != "" {
			pcfg.AuditLogPath = filepath.Join(opts.CacheDir, "audit.jsonl")
		}
		_ = pcfg.Validate()
	}
	runCtx, runCancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	d := &Daemon{
		opts:           opts,
		log:            opts.Logger,
		policy:         pcfg,
		plans:          policy.NewPlanStore(pcfg.PlanTTL()),
		audit:          policy.NewAuditLogger(pcfg.AuditLogPath),
		byName:         map[string]*backend.Backend{},
		runCtx:         runCtx,
		runCancel:      runCancel,
		rawTools:       map[string][]*mcp.Tool{},
		routes:         map[string]route{},
		registered:     map[string]bool{},
		builtinTools:   map[string]*mcp.Tool{},
		sessionGroups:  map[mcp.Session]map[string]bool{},
		refreshMu:      map[string]*sync.Mutex{},
		refreshedStart: map[string]int{},
		lastSeen:       time.Now(),
		discoverReady:  ready,
		quit:           make(chan struct{}),
	}
	if opts.RepoDir != "" {
		d.kb = knowledge.New(opts.RepoDir)
	}
	d.server = mcp.NewServer(&mcp.Implementation{Name: "skyrim-gateway", Version: opts.Version}, &mcp.ServerOptions{
		Instructions: "SkyrimTools orchestrator over five backends: [housecarl] MO2 load order, records, conflicts, " +
			"patches, Papyrus, BSA, NIF, Nexus; [ghidra] and [ida] reverse engineering on SkyrimSE.exe and DLLs; " +
			"[skylink] and [devbench] the RUNNING game (read freely; mutating calls are gated by Plan/Apply). " +
			"Use gateway_status for backend health, gateway_discover to search tools and permissions without starting " +
			"backends, gateway_call for unified invocation, gateway_plan + gateway_apply for dangerous/confirm " +
			"operations, gateway_audit for recent actions, and (with --lazy-tools) gateway_enable / gateway_disable.",
	})
	d.server.AddReceivingMiddleware(d.listToolsMiddleware)
	d.addGatewayTools()
	for _, s := range opts.Specs {
		b := backend.New(s, opts.Env, opts.Version)
		b.OnProgress = d.forwardProgress
		b.OnStarted = d.refreshTools
		b.OnToolsChanged = d.refreshToolsForce
		d.backends = append(d.backends, b)
		d.byName[s.Name] = b
		d.refreshMu[s.Name] = &sync.Mutex{}
		if tools := d.loadCache(b); tools != nil {
			d.rawTools[s.Name] = tools
		}
	}
	d.rebuildRoutes()
	if len(d.uncachedBackends()) == 0 {
		d.markDiscoverReady()
	}
	return d
}

func (d *Daemon) markDiscoverReady() {
	d.discoverReadyOnce.Do(func() {
		close(d.discoverReady)
	})
}

func (d *Daemon) uncachedBackends() []*backend.Backend {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []*backend.Backend
	for _, b := range d.backends {
		if len(d.rawTools[b.Name]) == 0 {
			out = append(out, b)
		}
	}
	return out
}

func (d *Daemon) waitDiscoverReady(ctx context.Context) {
	select {
	case <-d.discoverReady:
	default:
		select {
		case <-d.discoverReady:
		case <-ctx.Done():
		case <-d.runCtx.Done():
		case <-time.After(15 * time.Second):
		}
	}
}

// listToolsMiddleware waits briefly for cold-start discovery on uncached backends,
// applies per-session dynamic group filtering when LazyTools is enabled, and sorts output.
func (d *Daemon) listToolsMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method == "tools/list" {
			d.waitDiscoverReady(ctx)
		}
		res, err := next(ctx, method, req)
		if err != nil || method != "tools/list" {
			return res, err
		}
		ltr, ok := res.(*mcp.ListToolsResult)
		if !ok || ltr == nil {
			return res, err
		}
		sess := req.GetSession()
		filtered := make([]*mcp.Tool, 0, len(ltr.Tools))
		d.mu.Lock()
		for _, t := range ltr.Tools {
			if t == nil {
				continue
			}
			if d.isToolVisibleLocked(sess, t.Name) {
				filtered = append(filtered, t)
			}
		}
		d.mu.Unlock()
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].Name < filtered[j].Name })
		ltr.Tools = filtered
		return ltr, nil
	}
}

func (d *Daemon) isToolVisibleLocked(sess mcp.Session, name string) bool {
	if strings.HasPrefix(name, "gateway_") {
		return true
	}
	if !d.policy.LazyTools {
		return true
	}
	groups := d.sessionGroups[sess]
	if groups == nil {
		return false
	}
	if groups["all"] {
		return true
	}
	r, ok := d.routes[name]
	if !ok {
		return false
	}
	return groups[strings.ToLower(r.b.Name)] || groups[strings.ToLower(r.b.EffectiveGroup())]
}

func (d *Daemon) enabledGroupsList(sess mcp.Session) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.policy.LazyTools {
		return []string{"all"}
	}
	groups := d.sessionGroups[sess]
	if len(groups) == 0 {
		return []string{"gateway"}
	}
	out := make([]string, 0, len(groups)+1)
	out = append(out, "gateway")
	for g, on := range groups {
		if on {
			out = append(out, g)
		}
	}
	sort.Strings(out)
	return out
}

// Server exposes the MCP server (tests connect to it in memory).
func (d *Daemon) Server() *mcp.Server { return d.server }

// Discover lists the tools of every backend that has no cached schema yet.
func (d *Daemon) Discover(ctx context.Context, quick time.Duration) <-chan struct{} {
	if ctx == nil {
		ctx = d.runCtx
	}
	var wg sync.WaitGroup
	uncached := d.uncachedBackends()
	for _, b := range uncached {
		fast := time.Duration(b.StartTimeoutS)*time.Second <= quick
		if fast {
			wg.Add(1)
		}
		go func(b *backend.Backend, fast bool) {
			if fast {
				defer wg.Done()
			}
			dctx, cancel := d.deriveContext(ctx)
			defer cancel()
			if _, err := b.Ensure(dctx); err != nil {
				d.log.Printf("discover %s: %v", b.Name, err)
				return
			}
			d.refreshTools(b)
		}(b, fast)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		d.markDiscoverReady()
		close(done)
	}()
	return done
}

func (d *Daemon) deriveContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(d.runCtx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

func (d *Daemon) refreshTools(b *backend.Backend) {
	d.refreshToolsMode(b, false)
}

func (d *Daemon) refreshToolsForce(b *backend.Backend) {
	d.refreshToolsMode(b, true)
}

func (d *Daemon) refreshToolsMode(b *backend.Backend, force bool) {
	if d.runCtx.Err() != nil {
		return
	}
	rmu := d.refreshMu[b.Name]
	if rmu != nil {
		rmu.Lock()
		defer rmu.Unlock()
	}
	if d.runCtx.Err() != nil {
		return
	}
	starts := b.Snapshot().Starts
	if !force && starts > 0 {
		d.mu.Lock()
		done := d.refreshedStart[b.Name] == starts && len(d.rawTools[b.Name]) > 0
		d.mu.Unlock()
		if done {
			return
		}
	}
	ctx, cancel := context.WithTimeout(d.runCtx, 2*time.Minute)
	defer cancel()
	tools, err := b.ListTools(ctx)
	if err != nil {
		d.log.Printf("tools/list %s: %v", b.Name, err)
		return
	}
	if d.runCtx.Err() != nil {
		return
	}
	d.setTools(b, tools)
	d.saveCache(b, tools)
	if s := b.Snapshot().Starts; s > 0 {
		d.mu.Lock()
		d.refreshedStart[b.Name] = s
		d.mu.Unlock()
	}
}

func (d *Daemon) facadeName(b *backend.Backend, name string) string {
	return b.Prefix + strings.TrimPrefix(name, b.Strip)
}

func (d *Daemon) setTools(b *backend.Backend, tools []*mcp.Tool) {
	d.mu.Lock()
	d.rawTools[b.Name] = tools
	d.mu.Unlock()
	d.rebuildRoutes()
}

func (d *Daemon) rebuildRoutes() {
	d.mu.Lock()
	defer d.mu.Unlock()

	newRoutes := map[string]route{}
	toRegister := make([]*mcp.Tool, 0)
	for _, b := range d.backends {
		for _, t := range d.rawTools[b.Name] {
			if t == nil || t.Name == "" {
				continue
			}
			base := d.facadeName(b, t.Name)
			name := base
			if _, taken := newRoutes[name]; taken {
				candidate := b.Name + "_" + base
				name = candidate
				for n := 2; ; n++ {
					if _, clash := newRoutes[name]; !clash {
						break
					}
					name = fmt.Sprintf("%s_%d", candidate, n)
				}
				d.log.Printf("tool name %s is taken: %s exposes it as %s", t.Name, b.Name, name)
			}
			schema := t.InputSchema
			if schema == nil {
				schema = map[string]any{"type": "object"}
			}
			desc := "[" + b.Name + "] " + t.Description
			exposed := &mcp.Tool{
				Name:         name,
				Title:        t.Title,
				Description:  desc,
				InputSchema:  schema,
				OutputSchema: t.OutputSchema,
				Annotations:  t.Annotations,
			}
			newRoutes[name] = route{b: b, name: t.Name, tool: exposed}
			toRegister = append(toRegister, exposed)
		}
	}

	for _, tool := range toRegister {
		d.server.AddTool(tool, d.forward(tool.Name))
	}
	var gone []string
	for name := range d.registered {
		if _, keep := newRoutes[name]; !keep {
			gone = append(gone, name)
		}
	}
	if len(gone) > 0 {
		d.server.RemoveTools(gone...)
	}
	d.routes = newRoutes
	d.registered = make(map[string]bool, len(newRoutes))
	for name := range newRoutes {
		d.registered[name] = true
	}
}

func (d *Daemon) resolveTarget(toolName, backendName string) (string, route, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if backendName == "" {
		r, ok := d.routes[toolName]
		return toolName, r, ok
	}
	for facade, r := range d.routes {
		if strings.EqualFold(r.b.Name, backendName) && (r.name == toolName || facade == toolName) {
			return facade, r, true
		}
	}
	return "", route{}, false
}

func (d *Daemon) forward(facade string) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return d.invokeTool(ctx, req.Session, facade, "", req.Params.Arguments, req.Params.GetProgressToken(), "", "call")
	}
}

func (d *Daemon) invokeTool(ctx context.Context, sess *mcp.ServerSession, facade, backendName string, rawArgs json.RawMessage, progToken any, planID, action string) (*mcp.CallToolResult, error) {
	resolvedName, r, ok := d.resolveTarget(facade, backendName)
	if !ok {
		d.waitDiscoverReady(ctx)
		resolvedName, r, ok = d.resolveTarget(facade, backendName)
	}
	d.mu.Lock()
	d.lastSeen = time.Now()
	d.mu.Unlock()
	if !ok {
		return errResult(&backend.Error{Code: "UNKNOWN_TOOL", Message: facade + " is not provided by any configured backend"}), nil
	}
	sessionID := ""
	if sess != nil {
		sessionID = sess.ID()
	}

	var ann *mcp.ToolAnnotations
	if r.tool != nil {
		ann = r.tool.Annotations
	}
	meta := d.policy.Classify(r.b.Name, resolvedName, r.name, r.b.EffectiveGroup(), r.b.DefaultPermission, ann, rawArgs)

	// Path and control-file safety check always runs (even in permissive mode).
	guard := d.policy.CheckPaths(r.b.Name, r.name, meta, rawArgs)
	if guard.DeniedReason != "" {
		d.audit.Record(policy.AuditEntry{
			SessionID:  sessionID,
			Action:     "denied",
			Tool:       resolvedName,
			Backend:    r.b.Name,
			Permission: meta.Level,
			PlanID:     planID,
			Outcome:    "policy_denied",
			ErrorCode:  string(policy.PolicyDenied),
			Detail:     guard.DeniedReason,
		}, rawArgs)
		return errResult(&backend.Error{
			Code:    string(policy.PolicyDenied),
			Backend: r.b.Name,
			Message: guard.DeniedReason,
			Remedy:  "use a new MO2 mod folder and avoid traversal or protected MO2 control files",
		}), nil
	}

	decision := d.policy.Evaluate(meta, planID != "")
	if decision.Code != policy.Allow {
		act := "blocked"
		outcome := "confirmation_required"
		if decision.Code == policy.PolicyDenied {
			act = "denied"
			outcome = "policy_denied"
		}
		d.audit.Record(policy.AuditEntry{
			SessionID:  sessionID,
			Action:     act,
			Tool:       resolvedName,
			Backend:    r.b.Name,
			Permission: meta.Level,
			PlanID:     planID,
			Outcome:    outcome,
			ErrorCode:  string(decision.Code),
			Detail:     decision.Message,
		}, rawArgs)
		detail := ""
		if len(meta.SideEffects) > 0 {
			detail = "side_effects=" + strings.Join(meta.SideEffects, ",")
		}
		return errResult(&backend.Error{
			Code:    string(decision.Code),
			Backend: r.b.Name,
			Message: decision.Message,
			Remedy:  decision.Remedy,
			Detail:  detail,
		}), nil
	}

	var callMeta mcp.Meta
	if progToken != nil && sess != nil {
		rewritten := fmt.Sprintf("gw-%d", d.progSeq.Add(1))
		d.progress.Store(rewritten, progressTarget{ss: sess, token: progToken})
		defer d.progress.Delete(rewritten)
		callMeta = mcp.Meta{"progressToken": rewritten}
	}

	start := time.Now()
	res, err := r.b.Call(ctx, r.name, rawArgs, callMeta)
	dur := time.Since(start).Milliseconds()
	if err != nil {
		d.log.Printf("%s: %v", resolvedName, err)
		code := "BACKEND_FAILED"
		outcome := "error"
		var ge *backend.Error
		if errors.As(err, &ge) {
			code = ge.Code
			if ge.Code == "TIMEOUT" {
				outcome = "timeout"
			}
		}
		d.audit.Record(policy.AuditEntry{
			SessionID:  sessionID,
			Action:     action,
			Tool:       resolvedName,
			Backend:    r.b.Name,
			Permission: meta.Level,
			PlanID:     planID,
			Outcome:    outcome,
			ErrorCode:  code,
			DurationMS: dur,
			Detail:     err.Error(),
		}, rawArgs)
		return errResult(err), nil
	}
	outcome := "ok"
	if res.IsError {
		outcome = "error"
	}
	d.audit.Record(policy.AuditEntry{
		SessionID:  sessionID,
		Action:     action,
		Tool:       resolvedName,
		Backend:    r.b.Name,
		Permission: meta.Level,
		PlanID:     planID,
		Outcome:    outcome,
		DurationMS: dur,
	}, rawArgs)
	return res, nil
}

func (d *Daemon) forwardProgress(ctx context.Context, req *mcp.ProgressNotificationClientRequest) {
	key := fmt.Sprint(req.Params.ProgressToken)
	v, ok := d.progress.Load(key)
	if !ok {
		return
	}
	t := v.(progressTarget)
	p := *req.Params
	p.ProgressToken = t.token
	_ = t.ss.NotifyProgress(ctx, &p)
}

func errResult(err error) *mcp.CallToolResult {
	var ge *backend.Error
	if !errors.As(err, &ge) {
		ge = &backend.Error{Code: "INTERNAL", Message: err.Error()}
	}
	body, _ := json.MarshalIndent(ge, "", "  ")
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}}
}

func jsonTextResult(v any) (*mcp.CallToolResult, error) {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return errResult(err), nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(body)}}}, nil
}

// ---------------------------------------------------------------------------------------------------- gateway tools

type statusOut struct {
	Version       string           `json:"version"`
	Pid           int              `json:"pid"`
	Sessions      int              `json:"sessions"`
	PolicyMode    policy.Mode      `json:"policy_mode"`
	LazyTools     bool             `json:"lazy_tools"`
	EnabledGroups []string         `json:"enabled_groups"`
	Backends      []backend.Status `json:"backends"`
}

type restartIn struct {
	Backend string `json:"backend,omitempty" jsonschema:"backend name to restart; empty restarts every backend"`
	Daemon  bool   `json:"daemon,omitempty" jsonschema:"stop the whole daemon; the next client session starts a fresh one"`
}

type discoverIn struct {
	Query         string `json:"query,omitempty" jsonschema:"substring search across tool names and descriptions"`
	Backend       string `json:"backend,omitempty" jsonschema:"filter by backend name (e.g. housecarl, ghidra, ida, skylink, devbench, gateway)"`
	Group         string `json:"group,omitempty" jsonschema:"filter by logical group (gateway, records, re, live)"`
	Permission    string `json:"permission,omitempty" jsonschema:"filter by permission level (read, diagnostic, safe_write, dangerous, confirm, denied)"`
	ReadOnly      bool   `json:"read_only,omitempty" jsonschema:"only return read and diagnostic tools"`
	IncludeSchema bool   `json:"include_schema,omitempty" jsonschema:"include full JSON inputSchema for each tool"`
	Limit         int    `json:"limit,omitempty" jsonschema:"maximum tools to return (default 50, max 200)"`
}

type paramSummary struct {
	Required []string `json:"required,omitempty"`
	Optional []string `json:"optional,omitempty"`
}

type discoveredTool struct {
	Name                 string       `json:"name"`
	Backend              string       `json:"backend"`
	RawName              string       `json:"raw_name"`
	Group                string       `json:"group"`
	Description          string       `json:"description"`
	Permission           policy.Level `json:"permission"`
	RequiresConfirmation bool         `json:"requires_confirmation"`
	SideEffects          []string     `json:"side_effects,omitempty"`
	Constraints          []string     `json:"constraints,omitempty"`
	LoadedInSession      bool         `json:"loaded_in_session"`
	Parameters           paramSummary `json:"parameters,omitempty"`
	InputSchema          any          `json:"input_schema,omitempty"`
}

type discoverOut struct {
	Total   int              `json:"total"`
	Matched int              `json:"matched"`
	Groups  []string         `json:"groups"`
	Tools   []discoveredTool `json:"tools"`
}

type callIn struct {
	Tool      string         `json:"tool" jsonschema:"facade tool name (or backend raw name when backend is specified)"`
	Backend   string         `json:"backend,omitempty" jsonschema:"optional backend name to disambiguate raw tool names"`
	Arguments map[string]any `json:"arguments,omitempty" jsonschema:"tool arguments object"`
}

type planIn struct {
	Tool      string         `json:"tool" jsonschema:"target facade tool name"`
	Backend   string         `json:"backend,omitempty" jsonschema:"optional backend name"`
	Arguments map[string]any `json:"arguments,omitempty" jsonschema:"arguments to freeze into the plan"`
}

type applyIn struct {
	PlanID  string `json:"plan_id" jsonschema:"single-use plan_id returned by gateway_plan"`
	Confirm bool   `json:"confirm" jsonschema:"must be true to execute the frozen plan"`
}

type auditIn struct {
	Limit   int    `json:"limit,omitempty" jsonschema:"max entries to return (default 50, max 200)"`
	Tool    string `json:"tool,omitempty" jsonschema:"substring filter on tool name"`
	Backend string `json:"backend,omitempty" jsonschema:"filter by backend name"`
	Outcome string `json:"outcome,omitempty" jsonschema:"filter by outcome (ok, error, confirmation_required, policy_denied, timeout)"`
}

type groupsIn struct {
	Groups []string `json:"groups" jsonschema:"group or backend names (e.g. records, re, live, housecarl, ida, all)"`
}

type knowledgeIn struct {
	Query  string `json:"query" jsonschema:"symbol, REL::ID, concept, or keywords to search"`
	Domain string `json:"domain,omitempty" jsonschema:"optional domain filter (all, papyrus, mutagen, skse, re, engine, troubleshooting, spid, kid, skypatcher, oar, live, practices)"`
	Skill  string `json:"skill,omitempty" jsonschema:"optional skill folder name filter"`
	Limit  int    `json:"limit,omitempty" jsonschema:"max results (default 10, max 50)"`
}

// Status returns the daemon snapshot.
func (d *Daemon) Status() statusOut {
	return d.statusFor(nil)
}

func (d *Daemon) statusFor(sess mcp.Session) statusOut {
	d.mu.Lock()
	out := statusOut{
		Version:    d.opts.Version,
		Pid:        os.Getpid(),
		Sessions:   d.sessions,
		PolicyMode: d.policy.Mode,
		LazyTools:  d.policy.LazyTools,
	}
	counts := map[string]int{}
	for _, r := range d.routes {
		counts[r.b.Name]++
	}
	d.mu.Unlock()
	if sess != nil {
		out.EnabledGroups = d.enabledGroupsList(sess)
	} else if d.policy.LazyTools {
		out.EnabledGroups = []string{"gateway"}
	} else {
		out.EnabledGroups = []string{"all"}
	}
	for _, b := range d.backends {
		s := b.Snapshot()
		s.Tools = counts[b.Name]
		out.Backends = append(out.Backends, s)
	}
	return out
}

func summarizeParams(schema any) paramSummary {
	var ps paramSummary
	m, ok := schema.(map[string]any)
	if !ok {
		return ps
	}
	reqSet := map[string]bool{}
	if reqList, ok := m["required"].([]any); ok {
		for _, v := range reqList {
			if s, ok := v.(string); ok {
				reqSet[s] = true
			}
		}
	} else if reqList, ok := m["required"].([]string); ok {
		for _, s := range reqList {
			reqSet[s] = true
		}
	}
	if props, ok := m["properties"].(map[string]any); ok {
		for k := range props {
			if reqSet[k] {
				ps.Required = append(ps.Required, k)
			} else {
				ps.Optional = append(ps.Optional, k)
			}
		}
		sort.Strings(ps.Required)
		sort.Strings(ps.Optional)
	}
	return ps
}

func (d *Daemon) addBuiltin(t *mcp.Tool, h mcp.ToolHandler) {
	d.builtinTools[t.Name] = t
	d.server.AddTool(t, h)
}

func (d *Daemon) addGatewayTools() {
	statusTool := &mcp.Tool{
		Name: "gateway_status",
		Description: "Which SkyrimTools backends exist, whether each is installed, running or stopped, how many tools it " +
			"provides, active policy mode, enabled tool groups, and repair commands. Starts nothing.",
	}
	d.builtinTools[statusTool.Name] = statusTool
	mcp.AddTool(d.server, statusTool,
		func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, statusOut, error) {
			return nil, d.statusFor(req.Session), nil
		})

	restartTool := &mcp.Tool{
		Name: "gateway_restart",
		Description: "Stop a backend (or all of them) and clear its failure count/cooldown; it starts again on its next call. " +
			"Use after reinstalling a backend or when one is stuck in BACKEND_FAILED.",
	}
	d.builtinTools[restartTool.Name] = restartTool
	mcp.AddTool(d.server, restartTool,
		func(ctx context.Context, req *mcp.CallToolRequest, in restartIn) (*mcp.CallToolResult, statusOut, error) {
			if in.Daemon {
				go func() { time.Sleep(200 * time.Millisecond); d.Shutdown() }()
				return nil, d.statusFor(req.Session), nil
			}
			found := false
			for _, b := range d.backends {
				if in.Backend == "" || strings.EqualFold(in.Backend, b.Name) {
					b.Reset()
					found = true
				}
			}
			if !found {
				return nil, statusOut{}, fmt.Errorf("no backend named %q", in.Backend)
			}
			return nil, d.statusFor(req.Session), nil
		})

	discoverTool := &mcp.Tool{
		Name: "gateway_discover",
		Description: "Search all known SkyrimTools tools (built-in + cached/loaded backends) with their backend, group, " +
			"permission level, side effects, constraints, and parameter names. Never starts stopped backends.",
	}
	d.builtinTools[discoverTool.Name] = discoverTool
	mcp.AddTool(d.server, discoverTool,
		func(ctx context.Context, req *mcp.CallToolRequest, in discoverIn) (*mcp.CallToolResult, discoverOut, error) {
			d.waitDiscoverReady(ctx)
			return nil, d.discover(req.Session, in), nil
		})

	callTool := &mcp.Tool{
		Name: "gateway_call",
		Description: "Unified invocation of any backend tool by facade name (or backend + raw name), enforcing the same " +
			"permission policy, path guards, and audit logging as direct calls. Works even in --lazy-tools mode.",
	}
	d.builtinTools[callTool.Name] = callTool
	mcp.AddTool(d.server, callTool,
		func(ctx context.Context, req *mcp.CallToolRequest, in callIn) (*mcp.CallToolResult, any, error) {
			if in.Tool == "" {
				return errResult(&backend.Error{Code: "INVALID_ARGS", Message: "tool name is required"}), nil, nil
			}
			if in.Tool == "gateway_call" || in.Tool == "gateway_apply" {
				return errResult(&backend.Error{Code: "POLICY_DENIED", Message: "recursive gateway_call/gateway_apply is not allowed"}), nil, nil
			}
			rawArgs := json.RawMessage("{}")
			if in.Arguments != nil {
				b, err := json.Marshal(in.Arguments)
				if err != nil {
					return errResult(&backend.Error{Code: "INVALID_ARGS", Message: err.Error()}), nil, nil
				}
				rawArgs = b
			}
			res, err := d.invokeTool(ctx, req.Session, in.Tool, in.Backend, rawArgs, req.Params.GetProgressToken(), "", "call")
			return res, nil, err
		})

	planTool := &mcp.Tool{
		Name: "gateway_plan",
		Description: "Create a frozen single-use execution plan for a mutating/dangerous/confirm tool call. " +
			"Validates permissions and path safety, records the plan in audit.jsonl, and returns plan_id for gateway_apply.",
	}
	d.builtinTools[planTool.Name] = planTool
	mcp.AddTool(d.server, planTool,
		func(ctx context.Context, req *mcp.CallToolRequest, in planIn) (*mcp.CallToolResult, any, error) {
			res, err := d.handlePlan(ctx, req.Session, in)
			return res, nil, err
		})

	applyTool := &mcp.Tool{
		Name: "gateway_apply",
		Description: "Execute a previously created single-use plan from gateway_plan with confirm=true. " +
			"Arguments are frozen at plan time and cannot be modified between plan and apply.",
	}
	d.builtinTools[applyTool.Name] = applyTool
	mcp.AddTool(d.server, applyTool,
		func(ctx context.Context, req *mcp.CallToolRequest, in applyIn) (*mcp.CallToolResult, any, error) {
			res, err := d.handleApply(ctx, req.Session, in, req.Params.GetProgressToken())
			return res, nil, err
		})

	auditTool := &mcp.Tool{
		Name:        "gateway_audit",
		Description: "Inspect recent redacted entries from the gateway audit log (audit.jsonl).",
	}
	d.builtinTools[auditTool.Name] = auditTool
	mcp.AddTool(d.server, auditTool,
		func(ctx context.Context, req *mcp.CallToolRequest, in auditIn) (*mcp.CallToolResult, any, error) {
			entries, err := d.audit.Tail(in.Limit, in.Tool, in.Backend, in.Outcome)
			if err != nil {
				return errResult(&backend.Error{Code: "INTERNAL", Message: err.Error()}), nil, nil
			}
			out := map[string]any{"count": len(entries), "path": d.audit.Path(), "entries": entries}
			res, jerr := jsonTextResult(out)
			return res, nil, jerr
		})

	enableTool := &mcp.Tool{
		Name: "gateway_enable",
		Description: "Enable one or more tool groups or backends (records, re, live, housecarl, ghidra, ida, skylink, devbench, all) " +
			"for this session's tools/list (emits notifications/tools/list_changed).",
	}
	d.builtinTools[enableTool.Name] = enableTool
	mcp.AddTool(d.server, enableTool,
		func(ctx context.Context, req *mcp.CallToolRequest, in groupsIn) (*mcp.CallToolResult, any, error) {
			return d.toggleGroups(ctx, req.Session, in.Groups, true)
		})

	disableTool := &mcp.Tool{
		Name: "gateway_disable",
		Description: "Disable one or more tool groups or backends from this session's tools/list " +
			"(gateway_* tools always stay enabled).",
	}
	d.builtinTools[disableTool.Name] = disableTool
	mcp.AddTool(d.server, disableTool,
		func(ctx context.Context, req *mcp.CallToolRequest, in groupsIn) (*mcp.CallToolResult, any, error) {
			return d.toggleGroups(ctx, req.Session, in.Groups, false)
		})

	if d.kb != nil {
		kbTool := &mcp.Tool{
			Name: "gateway_knowledge",
			Description: "Search SkyrimTools' offline knowledge base (all 15 skills, 4 index.jsonl corpora, reference headings, " +
				"and data/se_id_names.tsv) and return ranked compact excerpts with exact file and line ranges.",
		}
		d.builtinTools[kbTool.Name] = kbTool
		mcp.AddTool(d.server, kbTool,
			func(ctx context.Context, req *mcp.CallToolRequest, in knowledgeIn) (*mcp.CallToolResult, any, error) {
				hits, total, err := d.kb.Search(in.Query, in.Domain, in.Skill, in.Limit)
				if err != nil {
					return errResult(&backend.Error{Code: "INTERNAL", Message: err.Error()}), nil, nil
				}
				res, jerr := jsonTextResult(map[string]any{"query": in.Query, "total": total, "shown": len(hits), "hits": hits})
				return res, nil, jerr
			})
	}
}

func (d *Daemon) discover(sess mcp.Session, in discoverIn) discoverOut {
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	q := strings.ToLower(strings.TrimSpace(in.Query))
	bf := strings.ToLower(strings.TrimSpace(in.Backend))
	gf := strings.ToLower(strings.TrimSpace(in.Group))
	pf := strings.ToLower(strings.TrimSpace(in.Permission))

	d.mu.Lock()
	groupSet := map[string]bool{"gateway": true}
	var all []discoveredTool

	for name, t := range d.builtinTools {
		meta := d.policy.Classify("gateway", name, name, "gateway", "", nil, nil)
		all = append(all, discoveredTool{
			Name:                 name,
			Backend:              "gateway",
			RawName:              name,
			Group:                "gateway",
			Description:          t.Description,
			Permission:           meta.Level,
			RequiresConfirmation: meta.RequiresConfirmation,
			SideEffects:          meta.SideEffects,
			Constraints:          meta.Constraints,
			LoadedInSession:      true,
		})
	}
	for name, r := range d.routes {
		grp := r.b.EffectiveGroup()
		groupSet[grp] = true
		var ann *mcp.ToolAnnotations
		var desc string
		var schema any
		if r.tool != nil {
			ann = r.tool.Annotations
			desc = r.tool.Description
			schema = r.tool.InputSchema
		}
		meta := d.policy.Classify(r.b.Name, name, r.name, grp, r.b.DefaultPermission, ann, nil)
		dt := discoveredTool{
			Name:                 name,
			Backend:              r.b.Name,
			RawName:              r.name,
			Group:                grp,
			Description:          desc,
			Permission:           meta.Level,
			RequiresConfirmation: meta.RequiresConfirmation,
			SideEffects:          meta.SideEffects,
			Constraints:          meta.Constraints,
			LoadedInSession:      d.isToolVisibleLocked(sess, name),
			Parameters:           summarizeParams(schema),
		}
		if in.IncludeSchema {
			dt.InputSchema = schema
		}
		all = append(all, dt)
	}
	d.mu.Unlock()

	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	var filtered []discoveredTool
	for _, dt := range all {
		if bf != "" && !strings.EqualFold(dt.Backend, bf) {
			continue
		}
		if gf != "" && !strings.EqualFold(dt.Group, gf) {
			continue
		}
		if pf != "" && !strings.EqualFold(string(dt.Permission), pf) {
			continue
		}
		if in.ReadOnly && dt.Permission != policy.LevelRead && dt.Permission != policy.LevelDiagnostic {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(dt.Name+" "+dt.RawName+" "+dt.Description+" "+dt.Backend+" "+dt.Group), q) {
			continue
		}
		filtered = append(filtered, dt)
	}
	groups := make([]string, 0, len(groupSet))
	for g := range groupSet {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	matched := len(filtered)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return discoverOut{Total: len(all), Matched: matched, Groups: groups, Tools: filtered}
}

func (d *Daemon) handlePlan(ctx context.Context, sess *mcp.ServerSession, in planIn) (*mcp.CallToolResult, error) {
	if in.Tool == "" {
		return errResult(&backend.Error{Code: "INVALID_ARGS", Message: "tool name is required"}), nil
	}
	resolved, r, ok := d.resolveTarget(in.Tool, in.Backend)
	if !ok {
		d.waitDiscoverReady(ctx)
		resolved, r, ok = d.resolveTarget(in.Tool, in.Backend)
	}
	if !ok {
		return errResult(&backend.Error{Code: "UNKNOWN_TOOL", Message: in.Tool + " is not provided by any configured backend"}), nil
	}
	rawArgs := json.RawMessage("{}")
	if in.Arguments != nil {
		b, err := json.Marshal(in.Arguments)
		if err != nil {
			return errResult(&backend.Error{Code: "INVALID_ARGS", Message: err.Error()}), nil
		}
		rawArgs = b
	}
	var ann *mcp.ToolAnnotations
	if r.tool != nil {
		ann = r.tool.Annotations
	}
	meta := d.policy.Classify(r.b.Name, resolved, r.name, r.b.EffectiveGroup(), r.b.DefaultPermission, ann, rawArgs)
	guard := d.policy.CheckPaths(r.b.Name, r.name, meta, rawArgs)
	sessionID := ""
	if sess != nil {
		sessionID = sess.ID()
	}
	if guard.DeniedReason != "" {
		d.audit.Record(policy.AuditEntry{
			SessionID:  sessionID,
			Action:     "denied",
			Tool:       resolved,
			Backend:    r.b.Name,
			Permission: meta.Level,
			Outcome:    "policy_denied",
			ErrorCode:  string(policy.PolicyDenied),
			Detail:     guard.DeniedReason,
		}, rawArgs)
		return errResult(&backend.Error{Code: string(policy.PolicyDenied), Backend: r.b.Name, Message: guard.DeniedReason}), nil
	}
	if meta.Level == policy.LevelDenied && !d.policy.AllowDenied {
		msg := "this operation is denied by gateway policy and cannot be planned"
		d.audit.Record(policy.AuditEntry{
			SessionID:  sessionID,
			Action:     "denied",
			Tool:       resolved,
			Backend:    r.b.Name,
			Permission: meta.Level,
			Outcome:    "policy_denied",
			ErrorCode:  string(policy.PolicyDenied),
			Detail:     msg,
		}, rawArgs)
		return errResult(&backend.Error{Code: string(policy.PolicyDenied), Backend: r.b.Name, Message: msg}), nil
	}
	if d.policy.Mode == policy.ModeReadOnly && meta.Level != policy.LevelRead && meta.Level != policy.LevelDiagnostic {
		msg := fmt.Sprintf("gateway is in readonly mode; cannot plan %s operation", meta.Level)
		return errResult(&backend.Error{Code: string(policy.PolicyDenied), Backend: r.b.Name, Message: msg}), nil
	}
	summary := fmt.Sprintf("Execute %s on backend %s (permission=%s)", resolved, r.b.Name, meta.Level)
	plan, err := d.plans.Create(resolved, r.b.Name, r.name, meta, rawArgs, summary, guard.Warnings, guard.Targets)
	if err != nil {
		return errResult(&backend.Error{Code: "INVALID_PLAN", Message: err.Error()}), nil
	}
	d.audit.Record(policy.AuditEntry{
		SessionID:  sessionID,
		Action:     "plan",
		Tool:       resolved,
		Backend:    r.b.Name,
		Permission: meta.Level,
		PlanID:     plan.PlanID,
		Outcome:    "ok",
		Detail:     summary,
	}, rawArgs)
	return jsonTextResult(plan)
}

func (d *Daemon) handleApply(ctx context.Context, sess *mcp.ServerSession, in applyIn, progToken any) (*mcp.CallToolResult, error) {
	if !in.Confirm {
		return errResult(&backend.Error{
			Code:    string(policy.ConfirmationRequired),
			Message: "gateway_apply requires confirm=true after reviewing the plan with the user",
		}), nil
	}
	plan, err := d.plans.Consume(in.PlanID)
	if err != nil {
		var pe *policy.PlanError
		code := "INVALID_PLAN"
		if errors.As(err, &pe) {
			code = pe.Code
		}
		return errResult(&backend.Error{Code: code, Message: err.Error()}), nil
	}
	return d.invokeTool(ctx, sess, plan.Tool, plan.Backend, plan.Arguments, progToken, plan.PlanID, "apply")
}

func (d *Daemon) toggleGroups(ctx context.Context, sess *mcp.ServerSession, groups []string, enable bool) (*mcp.CallToolResult, any, error) {
	d.mu.Lock()
	cur := d.sessionGroups[sess]
	if cur == nil {
		cur = map[string]bool{}
		d.sessionGroups[sess] = cur
	}
	for _, g := range groups {
		key := strings.ToLower(strings.TrimSpace(g))
		if key == "" || key == "gateway" {
			continue
		}
		if key == "all" {
			if enable {
				cur["all"] = true
			} else {
				clear(cur)
			}
			continue
		}
		if enable {
			cur[key] = true
		} else {
			delete(cur, key)
		}
	}
	visible := len(d.builtinTools)
	for name := range d.routes {
		if d.isToolVisibleLocked(sess, name) {
			visible++
		}
	}
	d.mu.Unlock()
	if sess != nil {
		_ = sess.NotifyToolListChanged(ctx, nil)
	}
	res, err := jsonTextResult(map[string]any{
		"lazy_tools":     d.policy.LazyTools,
		"enabled_groups": d.enabledGroupsList(sess),
		"visible_tools":  visible,
	})
	return res, nil, err
}

// ---------------------------------------------------------------------------------------------------- schema cache

type cacheFile struct {
	SchemaVersion int         `json:"schema_version"`
	CommandHash   string      `json:"command_hash"`
	Backend       string      `json:"backend"`
	Saved         string      `json:"saved"`
	Tools         []*mcp.Tool `json:"tools"`
}

func commandHash(b *backend.Backend) string {
	h := sha256.New()
	raw, _ := json.Marshal(struct {
		Command []string
		Prefix  string
		Strip   string
	}{b.Command, b.Prefix, b.Strip})
	h.Write(raw)
	return hex.EncodeToString(h.Sum(nil))
}

func (d *Daemon) cachePath(name string) (string, bool) {
	if d.opts.CacheDir == "" || !safeCacheName.MatchString(name) {
		return "", false
	}
	return filepath.Join(d.opts.CacheDir, "schemas", name+".json"), true
}

func (d *Daemon) loadCache(b *backend.Backend) []*mcp.Tool {
	p, ok := d.cachePath(b.Name)
	if !ok {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var c cacheFile
	if json.Unmarshal(data, &c) != nil || len(c.Tools) == 0 {
		return nil
	}
	if c.SchemaVersion != schemaCacheVersion || c.CommandHash != commandHash(b) {
		return nil
	}
	return c.Tools
}

func (d *Daemon) saveCache(b *backend.Backend, tools []*mcp.Tool) {
	if len(tools) == 0 {
		return
	}
	p, ok := d.cachePath(b.Name)
	if !ok {
		return
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(cacheFile{
		SchemaVersion: schemaCacheVersion,
		CommandHash:   commandHash(b),
		Backend:       b.Name,
		Saved:         time.Now().Format(time.RFC3339),
		Tools:         tools,
	}, "", " ")
	if err != nil {
		return
	}
	f, err := os.CreateTemp(dir, b.Name+".*.tmp")
	if err != nil {
		return
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
	}
}

// ---------------------------------------------------------------------------------------------------- serving

// Serve accepts client sessions on l until Shutdown or ctx ends.
func (d *Daemon) Serve(ctx context.Context, l net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-ctx.Done():
		case <-d.quit:
		}
		_ = l.Close()
	}()
	go d.idleWatch(ctx)
	for {
		conn, err := l.Accept()
		if err != nil {
			select {
			case <-d.quit:
				return nil
			default:
			}
			if ctx.Err() != nil {
				return nil
			}
			d.log.Printf("accept: %v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go d.serveConn(ctx, conn)
	}
}

func (d *Daemon) serveConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	d.mu.Lock()
	d.sessions++
	d.lastSeen = time.Now()
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.sessions--
		d.lastSeen = time.Now()
		d.mu.Unlock()
	}()
	ss, err := d.server.Connect(ctx, &mcp.IOTransport{Reader: conn, Writer: conn}, nil)
	if err != nil {
		d.log.Printf("session: %v", err)
		return
	}
	defer func() {
		d.mu.Lock()
		delete(d.sessionGroups, ss)
		d.mu.Unlock()
	}()
	_ = ss.Wait()
}

func (d *Daemon) idleWatch(ctx context.Context) {
	if d.opts.IdleExit <= 0 {
		return
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.quit:
			return
		case <-t.C:
		}
		d.mu.Lock()
		idle := d.sessions == 0 && time.Since(d.lastSeen) > d.opts.IdleExit
		d.mu.Unlock()
		for _, b := range d.backends {
			if b.Busy() {
				idle = false
			}
		}
		if idle {
			d.log.Printf("no sessions and no running backends for %s: exiting", d.opts.IdleExit)
			d.Shutdown()
			return
		}
	}
}

// Shutdown cancels background work, permanently stops every backend, and makes Serve return.
func (d *Daemon) Shutdown() {
	d.quitOnce.Do(func() {
		d.runCancel()
		var wg sync.WaitGroup
		for _, b := range d.backends {
			wg.Add(1)
			go func(b *backend.Backend) {
				defer wg.Done()
				b.Close()
			}(b)
		}
		wg.Wait()
		d.markDiscoverReady()
		close(d.quit)
	})
}

// Run listens on the pipe immediately, starts uncached-backend discovery asynchronously,
// and serves until idle exit or Shutdown.
func Run(ctx context.Context, opts Options) error {
	l, err := pipe.Listen(opts.PipeName)
	if err != nil {
		if probe, derr := pipe.Dial(opts.PipeName, time.Second); derr == nil {
			probe.Close()
			return ErrAlreadyRunning
		}
		return fmt.Errorf("listen on %s: %w", pipe.Path(opts.PipeName), err)
	}
	d := New(opts)
	d.log.Printf("skyrim-gateway %s daemon pid %d on %s; policy=%s lazy=%v; backends: %s",
		opts.Version, os.Getpid(), pipe.Path(opts.PipeName), d.policy.Mode, d.policy.LazyTools, names(opts.Specs))
	d.Discover(ctx, 90*time.Second)
	err = d.Serve(ctx, l)
	d.Shutdown()
	return err
}

func names(specs []backend.Spec) string {
	n := make([]string, 0, len(specs))
	for _, s := range specs {
		n = append(n, s.Name)
	}
	sort.Strings(n)
	return strings.Join(n, ", ")
}
