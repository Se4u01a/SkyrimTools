package policy

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	maxAuditBytes     = 10 * 1024 * 1024
	maxSummaryStrLen  = 512
	defaultAuditLimit = 50
	maxAuditLimit     = 200
)

var sensitiveKey = regexp.MustCompile(`(?i)(password|passwd|secret|credential|authorization|api.?key|access.?token|auth.?token|^token$)`)

// AuditEntry is one JSON line in audit.jsonl.
type AuditEntry struct {
	Timestamp   string `json:"timestamp"`
	SessionID   string `json:"session_id,omitempty"`
	Action      string `json:"action"` // call | plan | apply | blocked | denied
	Tool        string `json:"tool"`
	Backend     string `json:"backend,omitempty"`
	Permission  Level  `json:"permission,omitempty"`
	PlanID      string `json:"plan_id,omitempty"`
	Outcome     string `json:"outcome"` // ok | error | confirmation_required | policy_denied | timeout
	ErrorCode   string `json:"error_code,omitempty"`
	DurationMS  int64  `json:"duration_ms,omitempty"`
	ArgsSummary any    `json:"args_summary,omitempty"`
	Detail      string `json:"detail,omitempty"`
}

// AuditLogger writes redacted append-only JSONL records and supports tail queries.
type AuditLogger struct {
	mu   sync.Mutex
	path string
}

// NewAuditLogger creates an audit logger writing to path ("" disables disk writes).
func NewAuditLogger(path string) *AuditLogger {
	return &AuditLogger{path: path}
}

// Path returns the configured audit log file path.
func (a *AuditLogger) Path() string { return a.path }

// Record appends one sanitized audit entry.
func (a *AuditLogger) Record(e AuditEntry, rawArgs json.RawMessage) {
	if a == nil || a.path == "" {
		return
	}
	if e.Timestamp == "" {
		e.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if len(rawArgs) > 0 && string(rawArgs) != "null" && e.ArgsSummary == nil {
		var decoded any
		if json.Unmarshal(rawArgs, &decoded) == nil {
			e.ArgsSummary = redactValue(decoded, 0)
		} else {
			e.ArgsSummary = truncateStr(string(rawArgs))
		}
	}
	line, err := json.Marshal(e)
	if err != nil {
		return
	}
	line = append(line, '\n')

	a.mu.Lock()
	defer a.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(a.path), 0o700); err != nil {
		return
	}
	if st, err := os.Stat(a.path); err == nil && st.Size() >= maxAuditBytes {
		_ = os.Rename(a.path, a.path+".1")
	}
	f, err := os.OpenFile(a.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(line)
	_ = f.Close()
}

// Tail returns up to limit recent audit entries matching the optional filters.
func (a *AuditLogger) Tail(limit int, toolFilter, backendFilter, outcomeFilter string) ([]AuditEntry, error) {
	if a == nil || a.path == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = defaultAuditLimit
	}
	if limit > maxAuditLimit {
		limit = maxAuditLimit
	}
	a.mu.Lock()
	f, err := os.Open(a.path)
	a.mu.Unlock()
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var matched []AuditEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	tf := strings.ToLower(strings.TrimSpace(toolFilter))
	bf := strings.ToLower(strings.TrimSpace(backendFilter))
	of := strings.ToLower(strings.TrimSpace(outcomeFilter))
	for sc.Scan() {
		var e AuditEntry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if tf != "" && !strings.Contains(strings.ToLower(e.Tool), tf) {
			continue
		}
		if bf != "" && !strings.EqualFold(e.Backend, bf) {
			continue
		}
		if of != "" && !strings.EqualFold(e.Outcome, of) {
			continue
		}
		matched = append(matched, e)
	}
	if len(matched) > limit {
		matched = matched[len(matched)-limit:]
	}
	return matched, nil
}

func redactValue(v any, depth int) any {
	if depth > 8 {
		return "[truncated-depth]"
	}
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if sensitiveKey.MatchString(k) {
				out[k] = "[redacted]"
				continue
			}
			out[k] = redactValue(val, depth+1)
		}
		return out
	case []any:
		limit := len(x)
		truncated := false
		if limit > 32 {
			limit = 32
			truncated = true
		}
		out := make([]any, 0, limit+1)
		for i := 0; i < limit; i++ {
			out = append(out, redactValue(x[i], depth+1))
		}
		if truncated {
			out = append(out, "[truncated-items]")
		}
		return out
	case string:
		return truncateStr(x)
	default:
		return v
	}
}

func truncateStr(s string) string {
	if len(s) <= maxSummaryStrLen {
		return s
	}
	return s[:maxSummaryStrLen] + "...[truncated]"
}
