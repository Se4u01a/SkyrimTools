package policy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClassifyAllBackends(t *testing.T) {
	cfg := DefaultConfig(nil, "")
	cases := []struct {
		backend string
		raw     string
		args    string
		want    Level
	}{
		{"housecarl", "housecarl_records", "{}", LevelRead},
		{"housecarl", "housecarl_check", "{}", LevelDiagnostic},
		{"housecarl", "housecarl_apply", "{}", LevelSafeWrite},
		{"housecarl", "housecarl_merge_plugins", "{}", LevelDangerous},
		{"housecarl", "housecarl_future_unknown", "{}", LevelDangerous},
		{"ghidra", "decompile_function", "{}", LevelRead},
		{"ghidra", "rename_function", "{}", LevelSafeWrite},
		{"ida", "decompile", "{}", LevelRead},
		{"ida", "idb_list", "{}", LevelDiagnostic},
		{"ida", "rename", "{}", LevelSafeWrite},
		{"ida", "py_eval", "{}", LevelDangerous},
		{"devbench", "inspect", `{"kind":"state"}`, LevelRead},
		{"devbench", "memory", `{"action":"read","addr":"0x1"}`, LevelRead},
		{"devbench", "memory", `{"action":"write","addr":"0x1"}`, LevelConfirm},
		{"devbench", "papyrus", `{"action":"describe"}`, LevelRead},
		{"devbench", "papyrus", `{"action":"call"}`, LevelDangerous},
		{"devbench", "game", `{"action":"save"}`, LevelConfirm},
		{"devbench", "game", `{"action":"delete"}`, LevelDenied},
		{"devbench", "capture", `{"action":"status"}`, LevelRead},
		{"devbench", "record", `{"action":"status"}`, LevelRead},
		{"devbench", "wait", `{"ms":100}`, LevelRead},
		{"devbench", "wait", `{"hours":1}`, LevelDangerous},
		{"devbench", "console", `{"command":"tgm"}`, LevelDangerous},
		{"skylink", "CheckConnection", "{}", LevelDiagnostic},
		{"skylink", "GetPlayerInfo", "{}", LevelRead},
		{"skylink", "GetCharacterBlueprint", "{}", LevelSafeWrite},
		{"skylink", "ExecuteConsoleCommand", "{}", LevelDangerous},
		{"skylink", "SaveGame", "{}", LevelConfirm},
		{"skylink", "install_plugin", "{}", LevelDenied},
		{"unknown", "mystery_tool", "{}", LevelDangerous},
	}
	for _, tc := range cases {
		meta := cfg.Classify(tc.backend, tc.raw, tc.raw, "", "", nil, json.RawMessage(tc.args))
		if meta.Level != tc.want {
			t.Errorf("%s/%s (%s): got %s, want %s", tc.backend, tc.raw, tc.args, meta.Level, tc.want)
		}
	}
}

func TestEvaluateModes(t *testing.T) {
	cfg := DefaultConfig(nil, "")
	if d := cfg.Evaluate(Metadata{Level: LevelRead}, false); d.Code != Allow {
		t.Fatalf("guarded read: %+v", d)
	}
	if d := cfg.Evaluate(Metadata{Level: LevelSafeWrite}, false); d.Code != Allow {
		t.Fatalf("guarded safe_write: %+v", d)
	}
	if d := cfg.Evaluate(Metadata{Level: LevelDangerous}, false); d.Code != ConfirmationRequired {
		t.Fatalf("guarded dangerous without plan: %+v", d)
	}
	if d := cfg.Evaluate(Metadata{Level: LevelDangerous}, true); d.Code != Allow {
		t.Fatalf("guarded dangerous with plan: %+v", d)
	}
	if d := cfg.Evaluate(Metadata{Level: LevelDenied}, true); d.Code != PolicyDenied {
		t.Fatalf("guarded denied: %+v", d)
	}

	cfg.Mode = ModeStrict
	if d := cfg.Evaluate(Metadata{Level: LevelSafeWrite}, false); d.Code != ConfirmationRequired {
		t.Fatalf("strict safe_write without plan: %+v", d)
	}
	cfg.Mode = ModeReadOnly
	if d := cfg.Evaluate(Metadata{Level: LevelSafeWrite}, true); d.Code != PolicyDenied {
		t.Fatalf("readonly safe_write: %+v", d)
	}
}

func TestCheckPaths(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	dataDir := filepath.Join(gameDir, "Data")
	mo2Dir := filepath.Join(tmp, "MO2")
	existingMod := filepath.Join(mo2Dir, "mods", "AuthorMod")
	newMod := filepath.Join(mo2Dir, "mods", "MyNewPatch")
	_ = os.MkdirAll(dataDir, 0o755)
	_ = os.MkdirAll(existingMod, 0o755)
	_ = os.WriteFile(filepath.Join(existingMod, "meta.ini"), []byte("[General]\n"), 0o644)
	_ = os.MkdirAll(newMod, 0o755)

	cfg := DefaultConfig(nil, "")
	cfg.GameDir = gameDir
	cfg.Mo2Dir = mo2Dir
	writeMeta := Metadata{Level: LevelSafeWrite}

	for _, bad := range []string{
		`{"out_path": "../escape.esp"}`,
		`{"path": "C:/MO2/ModOrganizer.ini"}`,
		`{"path": "C:/MO2/profiles/Default/plugins.txt"}`,
		`{"out_path": ` + mustJSON(filepath.Join(dataDir, "Patch.esp")) + `}`,
		`{"out_path": ` + mustJSON(filepath.Join(existingMod, "Patch.esp")) + `}`,
	} {
		gr := cfg.CheckPaths("housecarl", "housecarl_apply", writeMeta, json.RawMessage(bad))
		if gr.DeniedReason == "" {
			t.Errorf("expected denial for %s", bad)
		}
	}

	if gr := cfg.CheckPaths("housecarl", "housecarl_apply", writeMeta, json.RawMessage(`{"out_path": `+mustJSON(filepath.Join(newMod, "Patch.esp"))+`}`)); gr.DeniedReason != "" {
		t.Errorf("unexpected denial for new mod: %s", gr.DeniedReason)
	}
	if gr := cfg.CheckPaths("ida", "idb_open", Metadata{Level: LevelRead}, json.RawMessage(`{"input_path":"SkyrimSE.exe.i64","run_auto_analysis":true}`)); len(gr.Warnings) == 0 {
		t.Errorf("expected warning for ida_idb_open run_auto_analysis=true on .i64")
	}
	if gr := cfg.CheckPaths("devbench", "console", Metadata{Level: LevelDangerous}, json.RawMessage(`{"command":"tgm"}`)); len(gr.Warnings) == 0 {
		t.Errorf("expected warning for devbench console without capture=true")
	}
}

func TestPlanStoreSingleUseAndExpiry(t *testing.T) {
	now := time.Now()
	ps := NewPlanStore(5 * time.Second)
	ps.now = func() time.Time { return now }

	p, err := ps.Create("devbench_console", "devbench", "console", Metadata{Level: LevelDangerous},
		json.RawMessage(`{"b":2,"a":1}`), "test", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Canonical hash ignores key order.
	if err := ps.Verify(p.PlanID, "devbench_console", json.RawMessage(`{"a":1,"b":2}`)); err != nil {
		t.Fatalf("verify canonical args: %v", err)
	}
	if err := ps.Verify(p.PlanID, "devbench_console", json.RawMessage(`{"a":9,"b":2}`)); err == nil {
		t.Fatal("tampered arguments must fail Verify")
	}

	// Concurrent double-consume: exactly one succeeds.
	var okCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := ps.Consume(p.PlanID); err == nil {
				okCount.Add(1)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 {
		t.Fatalf("consumed %d times, want 1", okCount.Load())
	}

	// Expiry check.
	p2, err := ps.Create("devbench_console", "devbench", "console", Metadata{Level: LevelDangerous},
		json.RawMessage(`{}`), "expire", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Second)
	if _, err := ps.Consume(p2.PlanID); err == nil || !strings.Contains(err.Error(), "PLAN_EXPIRED") {
		t.Fatalf("expected PLAN_EXPIRED, got %v", err)
	}
}

func TestAuditLoggerRedactsTruncatesAndTails(t *testing.T) {
	p := filepath.Join(t.TempDir(), "audit.jsonl")
	al := NewAuditLogger(p)
	big := strings.Repeat("x", 800)
	al.Record(AuditEntry{Action: "call", Tool: "foo", Backend: "b", Outcome: "ok"},
		json.RawMessage(`{"api_key":"secret123","password":"pw","body":`+mustJSON(big)+`}`))
	al.Record(AuditEntry{Action: "blocked", Tool: "bar", Backend: "b", Outcome: "confirmation_required"}, nil)

	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret123") || strings.Contains(string(raw), `"pw"`) {
		t.Fatalf("audit leaked secret: %s", string(raw))
	}
	if !strings.Contains(string(raw), "[redacted]") || !strings.Contains(string(raw), "...[truncated]") {
		t.Fatalf("audit missing redaction or truncation: %s", string(raw))
	}
	entries, err := al.Tail(10, "foo", "b", "ok")
	if err != nil || len(entries) != 1 || entries[0].Tool != "foo" {
		t.Fatalf("tail filter: %v %+v", err, entries)
	}
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
