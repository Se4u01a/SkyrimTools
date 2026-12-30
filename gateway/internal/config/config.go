// Package config resolves the repo, the install folder and the backend table.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/Se4u01a/SkyrimTools/gateway/internal/backend"
	"github.com/Se4u01a/SkyrimTools/gateway/internal/winenv"
)

var validBackendName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// RepoRoot is SKYRIM_TOOLS_REPO, else the first parent of the executable that holds .claude-plugin/plugin.json.
func RepoRoot(env []string) (string, error) {
	if r := winenv.Lookup(env, "SKYRIM_TOOLS_REPO"); r != "" && isRepo(r) {
		return r, nil
	}
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		for i := 0; i < 6; i++ {
			if isRepo(dir) {
				return dir, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", fmt.Errorf("SkyrimTools repo not found: set SKYRIM_TOOLS_REPO (setup.cmd does) or run the exe from inside the repo")
}

func isRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json"))
	return err == nil
}

// Home is SKYRIM_TOOLS_HOME, else %LOCALAPPDATA%\SkyrimTools.
func Home(env []string) string {
	if h := winenv.Lookup(env, "SKYRIM_TOOLS_HOME"); h != "" {
		return h
	}
	return filepath.Join(winenv.Lookup(env, "LOCALAPPDATA"), "SkyrimTools")
}

// ValidateSpecs checks backend names (preventing cache path traversal and duplicates),
// commands, and timeout/concurrency bounds.
func ValidateSpecs(specs []backend.Spec) error {
	seen := map[string]bool{}
	for i, s := range specs {
		if !validBackendName.MatchString(s.Name) {
			return fmt.Errorf("backend[%d]: invalid name %q (must match %s)", i, s.Name, validBackendName.String())
		}
		if seen[s.Name] {
			return fmt.Errorf("backend[%d]: duplicate name %q", i, s.Name)
		}
		seen[s.Name] = true
		if len(s.Command) == 0 || s.Command[0] == "" {
			return fmt.Errorf("backend %q: command must not be empty", s.Name)
		}
		if s.IdleMinutes < 0 {
			return fmt.Errorf("backend %q: idle_minutes must not be negative", s.Name)
		}
		if s.StartTimeoutS < 0 {
			return fmt.Errorf("backend %q: start_timeout_s must not be negative", s.Name)
		}
		if s.CallTimeoutS < 0 {
			return fmt.Errorf("backend %q: call_timeout_s must not be negative", s.Name)
		}
		if s.MaxConcurrent < 0 {
			return fmt.Errorf("backend %q: max_concurrent must not be negative", s.Name)
		}
	}
	return nil
}

// DefaultSpecs wraps the repo's .cmd launchers, which already resolve every path and fallback.
// houseCARL, Ghidra and SkyLink keep their own tool names; DevBench uses devbench_ and IDA uses ida_.
// Names that collide across backends are disambiguated deterministically by the daemon.
func DefaultSpecs(repo string) []backend.Spec {
	launcher := func(rel ...string) []string {
		return []string{"cmd.exe", "/c", filepath.Join(append([]string{repo, "scripts"}, rel...)...)}
	}
	return []backend.Spec{
		{Name: "housecarl", Group: "records", Command: launcher("run_housecarl.cmd"),
			IdleMinutes: 30, StartTimeoutS: 90, CallTimeoutS: 120, MaxConcurrent: 0,
			MissingMarkers: []string{"houseCARL not found"},
			Remedy:         "setup.cmd",
			Description:    "MO2 load order: records, conflicts, patches, Papyrus, BSA, NIF, SKSE, Nexus"},
		{Name: "ghidra", Group: "re", Command: launcher("re", "run_ghidra_mcp.cmd"),
			IdleMinutes: 60, StartTimeoutS: 300, CallTimeoutS: 300, MaxConcurrent: 1,
			MissingMarkers: []string{"Ghidra workspace is incomplete"},
			LockedMarkers:  []string{"LockException", "Unable to lock project"},
			LockedRemedy: "another pyghidra-mcp has the Ghidra project open (usually a direct pyghidra-mcp entry " +
				"in the same client): keep only one of them, then call gateway_restart",
			Remedy:      "setup.cmd -Ghidra",
			Description: "headless Ghidra: decompile, disassemble, xrefs of SkyrimSE.exe and DLLs"},
		{Name: "skylink", Group: "live", Command: launcher("run_skylink.cmd"),
			IdleMinutes: 30, StartTimeoutS: 60, CallTimeoutS: 60, MaxConcurrent: 1,
			MissingMarkers: []string{"SkyLink AI not found"},
			GameMarkers:    []string{"Cannot connect to Skyrim"},
			Remedy:         "setup.cmd -SkyLink, enable the 'SkyLink AI' mod in MO2, start the game through SKSE",
			Description:    "SkyLink AI: the RUNNING game (read freely; change only when the user asks)"},
		{Name: "devbench", Group: "live", Prefix: "devbench_", Command: launcher("run_devbench.cmd"),
			IdleMinutes: 30, StartTimeoutS: 30, CallTimeoutS: 60, MaxConcurrent: 0,
			MissingMarkers: []string{"DevBench not found", "Could not find a devbench install"},
			GameMarkers:    []string{"game not running", "devbench not reachable"},
			Remedy:         "setup.cmd -DevBench, enable the 'DevBench' mod in MO2, start the game through SKSE once",
			Description:    "DevBench: the RUNNING game (engine inspect, console, Papyrus, Scaleform, memory, profiling; read freely, change only when asked)"},
		{Name: "ida", Group: "re", Prefix: "ida_", Command: launcher("re", "run_ida_mcp.cmd"),
			IdleMinutes: 60, StartTimeoutS: 90, CallTimeoutS: 300, MaxConcurrent: 1,
			MissingMarkers: []string{"IDA Pro MCP not found", "idalib is not activated"},
			Remedy:         "setup.cmd -Ida (requires licensed IDA Pro 9+ with idalib)",
			Description:    "headless IDA Pro (idalib-mcp): decompile, disassemble, xrefs, types, sigs on SkyrimSE.exe.i64 and DLLs"},
	}
}

// LoadSpecs reads and validates a JSON array of backend specs (tests and custom setups).
func LoadSpecs(path string) ([]backend.Spec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var specs []backend.Spec
	if err := json.Unmarshal(data, &specs); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := ValidateSpecs(specs); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return specs, nil
}
