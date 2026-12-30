package policy

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

const maxPendingPlans = 256

// Plan represents a frozen, time-limited approval token for a mutating tool call.
type Plan struct {
	PlanID          string          `json:"plan_id"`
	Tool            string          `json:"tool"`
	Backend         string          `json:"backend"`
	RawName         string          `json:"raw_name"`
	Permission      Level           `json:"permission"`
	ArgsSHA256      string          `json:"args_sha256"`
	Arguments       json.RawMessage `json:"arguments"`
	Summary         string          `json:"summary"`
	SideEffects     []string        `json:"side_effects,omitempty"`
	Constraints     []string        `json:"constraints,omitempty"`
	AffectedTargets []string        `json:"affected_targets,omitempty"`
	Warnings        []string        `json:"warnings,omitempty"`
	Reversibility   string          `json:"reversibility"`
	CreatedAt       string          `json:"created_at"`
	ExpiresAt       string          `json:"expires_at"`

	expiresAt time.Time
	used      bool
}

// PlanError carries a structured gateway error code for plan failures.
type PlanError struct {
	Code    string
	Message string
}

func (e *PlanError) Error() string { return e.Code + ": " + e.Message }

// PlanStore manages single-use Plan/Apply tokens safely across concurrent sessions.
type PlanStore struct {
	mu    sync.Mutex
	ttl   time.Duration
	plans map[string]*Plan
	now   func() time.Time
}

// NewPlanStore returns an empty store with the given TTL (defaults to 10 minutes).
func NewPlanStore(ttl time.Duration) *PlanStore {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &PlanStore{
		ttl:   ttl,
		plans: map[string]*Plan{},
		now:   time.Now,
	}
}

// CanonicalJSONSHA256 returns the SHA-256 hex digest of recursively key-sorted JSON.
func CanonicalJSONSHA256(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", fmt.Errorf("invalid arguments JSON: %w", err)
	}
	canon, err := json.Marshal(v) // Go's encoding/json sorts map keys recursively.
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:]), nil
}

// Create freezes tool+arguments into a new single-use plan.
func (s *PlanStore) Create(tool, backendName, rawName string, meta Metadata, args json.RawMessage, summary string, warnings, targets []string) (*Plan, error) {
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	hash, err := CanonicalJSONSHA256(args)
	if err != nil {
		return nil, err
	}
	var randBytes [16]byte
	if _, err := rand.Read(randBytes[:]); err != nil {
		return nil, fmt.Errorf("generate plan id: %w", err)
	}
	planID := "plan_" + hex.EncodeToString(randBytes[:])

	now := s.now()
	exp := now.Add(s.ttl)
	argsCopy := make(json.RawMessage, len(args))
	copy(argsCopy, args)

	reversibility := "check backend documentation; make a backup/checkpoint save before applying"
	switch meta.Level {
	case LevelSafeWrite:
		reversibility = "reversible (creates new mod folder or updates local DB/config)"
	case LevelConfirm:
		reversibility = "high risk (may alter saves, live memory, or terminate the game)"
	}

	p := &Plan{
		PlanID:          planID,
		Tool:            tool,
		Backend:         backendName,
		RawName:         rawName,
		Permission:      meta.Level,
		ArgsSHA256:      hash,
		Arguments:       argsCopy,
		Summary:         summary,
		SideEffects:     append([]string(nil), meta.SideEffects...),
		Constraints:     append([]string(nil), meta.Constraints...),
		AffectedTargets: append([]string(nil), targets...),
		Warnings:        append([]string(nil), warnings...),
		Reversibility:   reversibility,
		CreatedAt:       now.UTC().Format(time.RFC3339),
		ExpiresAt:       exp.UTC().Format(time.RFC3339),
		expiresAt:       exp,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	if len(s.plans) >= maxPendingPlans {
		// Evict oldest unused plan when cap is reached.
		var oldestID string
		var oldestTime time.Time
		for id, cur := range s.plans {
			if oldestID == "" || cur.expiresAt.Before(oldestTime) {
				oldestID = id
				oldestTime = cur.expiresAt
			}
		}
		if oldestID != "" {
			delete(s.plans, oldestID)
		}
	}
	s.plans[planID] = p
	clone := *p
	return &clone, nil
}

// Consume atomically validates and marks planID as used, returning the frozen plan.
func (s *PlanStore) Consume(planID string) (*Plan, error) {
	if planID == "" {
		return nil, &PlanError{Code: "INVALID_PLAN", Message: "plan_id is required"}
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[planID]
	if !ok {
		return nil, &PlanError{Code: "PLAN_NOT_FOUND", Message: fmt.Sprintf("plan %q not found", planID)}
	}
	if p.used {
		return nil, &PlanError{Code: "PLAN_ALREADY_USED", Message: fmt.Sprintf("plan %q has already been applied", planID)}
	}
	if now.After(p.expiresAt) {
		delete(s.plans, planID)
		return nil, &PlanError{Code: "PLAN_EXPIRED", Message: fmt.Sprintf("plan %q expired at %s", planID, p.ExpiresAt)}
	}
	p.used = true
	clone := *p
	return &clone, nil
}

// Verify checks that tool and args still match the stored plan without consuming it.
func (s *PlanStore) Verify(planID, tool string, args json.RawMessage) error {
	hash, err := CanonicalJSONSHA256(args)
	if err != nil {
		return &PlanError{Code: "INVALID_PLAN", Message: err.Error()}
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.plans[planID]
	if !ok {
		return &PlanError{Code: "PLAN_NOT_FOUND", Message: fmt.Sprintf("plan %q not found", planID)}
	}
	if p.used {
		return &PlanError{Code: "PLAN_ALREADY_USED", Message: fmt.Sprintf("plan %q has already been applied", planID)}
	}
	if now.After(p.expiresAt) {
		delete(s.plans, planID)
		return &PlanError{Code: "PLAN_EXPIRED", Message: fmt.Sprintf("plan %q expired at %s", planID, p.ExpiresAt)}
	}
	if p.Tool != tool || p.ArgsSHA256 != hash {
		return &PlanError{Code: "PLAN_MISMATCH", Message: "tool or arguments differ from the approved plan"}
	}
	return nil
}

func (s *PlanStore) pruneLocked(now time.Time) {
	for id, p := range s.plans {
		if now.After(p.expiresAt) {
			delete(s.plans, id)
		}
	}
}
