// Package policy implements least-privilege permissions, path guards, Plan/Apply
// approval tokens, and redacted append-only audit logging for skyrim-gateway.
package policy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Se4u01a/SkyrimTools/gateway/internal/winenv"
)

// Level classifies a tool call from least to most privileged.
type Level string

const (
	LevelRead       Level = "read"
	LevelDiagnostic Level = "diagnostic"
	LevelSafeWrite  Level = "safe_write"
	LevelDangerous  Level = "dangerous"
	LevelConfirm    Level = "confirm"
	LevelDenied     Level = "denied"
)

// Valid reports whether l is a recognized permission level.
func (l Level) Valid() bool {
	switch l {
	case LevelRead, LevelDiagnostic, LevelSafeWrite, LevelDangerous, LevelConfirm, LevelDenied:
		return true
	default:
		return false
	}
}

// Mode controls how the gateway enforces permission levels.
type Mode string

const (
	ModeGuarded    Mode = "guarded"    // default: dangerous/confirm require Plan/Apply; denied blocked
	ModeStrict     Mode = "strict"     // safe_write also requires Plan/Apply
	ModeReadOnly   Mode = "readonly"   // only read and diagnostic allowed
	ModePermissive Mode = "permissive" // opt-in: audit and path guards remain active, no Plan/Apply gate
)

// Valid reports whether m is a recognized policy mode.
func (m Mode) Valid() bool {
	switch m {
	case ModeGuarded, ModeStrict, ModeReadOnly, ModePermissive:
		return true
	default:
		return false
	}
}

// Metadata describes a tool's effective permission, side effects, and constraints.
type Metadata struct {
	Level                Level    `json:"permission"`
	Group                string   `json:"group,omitempty"`
	SideEffects          []string `json:"side_effects,omitempty"`
	Constraints          []string `json:"constraints,omitempty"`
	RequiresConfirmation bool     `json:"requires_confirmation"`
}

// Config configures the gateway policy engine.
type Config struct {
	Mode           Mode             `json:"mode,omitempty"`
	LazyTools      bool             `json:"lazy_tools,omitempty"`
	AllowInPlace   bool             `json:"allow_in_place,omitempty"`
	AllowDenied    bool             `json:"allow_denied,omitempty"`
	PlanTTLSeconds int              `json:"plan_ttl_seconds,omitempty"`
	AuditLogPath   string           `json:"audit_log_path,omitempty"`
	ProtectedPaths []string         `json:"protected_paths,omitempty"`
	ToolOverrides  map[string]Level `json:"tool_overrides,omitempty"`

	// Runtime environment paths (populated from winenv.Merged() when omitted).
	GameDir string `json:"-"`
	Mo2Dir  string `json:"-"`
}

// DefaultConfig returns a guarded least-privilege configuration derived from env and cacheDir.
func DefaultConfig(env []string, cacheDir string) Config {
	auditPath := ""
	if cacheDir != "" {
		auditPath = filepath.Join(cacheDir, "audit.jsonl")
	}
	return Config{
		Mode:           ModeGuarded,
		PlanTTLSeconds: 600,
		AuditLogPath:   auditPath,
		GameDir:        winenv.Lookup(env, "SKYRIM_GAME_DIR"),
		Mo2Dir:         winenv.Lookup(env, "SKYRIM_MO2_DIR"),
	}
}

// LoadConfig reads a JSON policy file on top of DefaultConfig(env, cacheDir).
func LoadConfig(path string, env []string, cacheDir string) (Config, error) {
	cfg := DefaultConfig(env, cacheDir)
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// Validate checks mode, TTL, and tool override levels.
func (c *Config) Validate() error {
	if c.Mode == "" {
		c.Mode = ModeGuarded
	}
	if !c.Mode.Valid() {
		return fmt.Errorf("invalid policy mode %q (want guarded|strict|readonly|permissive)", c.Mode)
	}
	if c.PlanTTLSeconds < 0 {
		return fmt.Errorf("plan_ttl_seconds must not be negative")
	}
	if c.PlanTTLSeconds == 0 {
		c.PlanTTLSeconds = 600
	}
	for name, lvl := range c.ToolOverrides {
		if !lvl.Valid() {
			return fmt.Errorf("tool_overrides[%q]: invalid permission level %q", name, lvl)
		}
	}
	return nil
}

// PlanTTL returns the configured plan lifetime.
func (c Config) PlanTTL() time.Duration {
	if c.PlanTTLSeconds > 0 {
		return time.Duration(c.PlanTTLSeconds) * time.Second
	}
	return 10 * time.Minute
}

// DecisionCode is the outcome of evaluating a tool call against the policy.
type DecisionCode string

const (
	Allow                DecisionCode = ""
	ConfirmationRequired DecisionCode = "CONFIRMATION_REQUIRED"
	PolicyDenied         DecisionCode = "POLICY_DENIED"
)

// Decision is returned by Evaluate.
type Decision struct {
	Code    DecisionCode
	Message string
	Remedy  string
}

// Evaluate decides whether a tool call may execute directly, requires Plan/Apply, or is denied.
func (c Config) Evaluate(meta Metadata, hasValidPlan bool) Decision {
	lvl := meta.Level
	if lvl == LevelDenied {
		if !c.AllowDenied {
			return Decision{
				Code:    PolicyDenied,
				Message: "this operation is denied by gateway policy",
				Remedy:  "do not invoke destructive load-order or save-deletion tools unless explicitly enabled in policy.json (allow_denied: true)",
			}
		}
		lvl = LevelConfirm
	}

	switch c.Mode {
	case ModeReadOnly:
		if lvl != LevelRead && lvl != LevelDiagnostic {
			return Decision{
				Code:    PolicyDenied,
				Message: fmt.Sprintf("gateway is in readonly mode; %s operation blocked", lvl),
				Remedy:  "switch policy mode away from readonly only when changes are explicitly intended",
			}
		}
		return Decision{Code: Allow}

	case ModePermissive:
		return Decision{Code: Allow}

	case ModeStrict:
		if (lvl == LevelSafeWrite || lvl == LevelDangerous || lvl == LevelConfirm) && !hasValidPlan {
			return Decision{
				Code:    ConfirmationRequired,
				Message: fmt.Sprintf("strict policy requires Plan/Apply confirmation for %s operation", lvl),
				Remedy:  "call gateway_plan with the same tool and arguments, review the plan with the user, then call gateway_apply with plan_id and confirm=true",
			}
		}
		return Decision{Code: Allow}

	default: // ModeGuarded
		if (lvl == LevelDangerous || lvl == LevelConfirm) && !hasValidPlan {
			return Decision{
				Code:    ConfirmationRequired,
				Message: fmt.Sprintf("%s operation requires explicit Plan/Apply confirmation", lvl),
				Remedy:  "call gateway_plan with the same tool and arguments, present the plan to the user, then call gateway_apply with plan_id and confirm=true",
			}
		}
		return Decision{Code: Allow}
	}
}
