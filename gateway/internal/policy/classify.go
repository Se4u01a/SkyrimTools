package policy

import (
	"encoding/json"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Classify returns effective permission metadata for a tool call.
// facadeName is optional (used for Config.ToolOverrides); rawName is the backend's own tool name.
// When args is non-empty, multi-action tools (especially DevBench) are classified by action/op.
func (c Config) Classify(backendName, facadeName, rawName, group, defaultPerm string, ann *mcp.ToolAnnotations, args json.RawMessage) Metadata {
	var meta Metadata
	switch strings.ToLower(backendName) {
	case "gateway":
		meta = classifyGateway(rawName)
	case "housecarl":
		meta = classifyHousecarl(rawName)
	case "ghidra":
		meta = classifyGhidra(rawName)
	case "ida":
		meta = classifyIDA(rawName)
	case "devbench":
		meta = classifyDevbench(rawName, args)
	case "skylink":
		meta = classifySkyLink(rawName)
	default:
		meta = classifyUnknown(defaultPerm, ann)
	}
	if group != "" {
		meta.Group = group
	} else if meta.Group == "" {
		meta.Group = backendName
	}

	// Explicit overrides take precedence over static rules (by facade name, then raw name).
	if ov, ok := c.ToolOverrides[facadeName]; ok && ov.Valid() {
		meta.Level = ov
	} else if ov, ok := c.ToolOverrides[rawName]; ok && ov.Valid() {
		meta.Level = ov
	}

	meta.RequiresConfirmation = meta.Level == LevelConfirm || meta.Level == LevelDangerous ||
		(c.Mode == ModeStrict && meta.Level == LevelSafeWrite)
	return meta
}

func classifyGateway(name string) Metadata {
	switch name {
	case "gateway_status", "gateway_discover", "gateway_audit":
		return Metadata{Level: LevelDiagnostic, Group: "gateway"}
	case "gateway_knowledge":
		return Metadata{Level: LevelRead, Group: "gateway"}
	case "gateway_enable", "gateway_disable", "gateway_plan":
		return Metadata{Level: LevelDiagnostic, Group: "gateway"}
	case "gateway_restart":
		return Metadata{Level: LevelSafeWrite, Group: "gateway", SideEffects: []string{"process_lifecycle"}}
	case "gateway_call", "gateway_apply":
		return Metadata{Level: LevelDiagnostic, Group: "gateway", Constraints: []string{"delegates_to_target_policy"}}
	default:
		return Metadata{Level: LevelDiagnostic, Group: "gateway"}
	}
}

func classifyHousecarl(raw string) Metadata {
	n := strings.ToLower(raw)
	switch {
	case n == "housecarl_load_order_status" || n == "housecarl_check" || n == "housecarl_skse":
		return Metadata{Level: LevelDiagnostic, Group: "records"}
	case n == "housecarl_records" || n == "housecarl_asset_status" || n == "housecarl_layer" ||
		n == "housecarl_bsa_list" || n == "housecarl_nif_inspect" || n == "housecarl_decompile_script" ||
		n == "housecarl_update_status" || strings.HasPrefix(n, "housecarl_nexus_"):
		return Metadata{Level: LevelRead, Group: "records"}
	case n == "housecarl_remove" || n == "housecarl_merge_plugins" || n == "housecarl_esl_flag" ||
		n == "housecarl_nif_set" || n == "housecarl_bsa_repack":
		return Metadata{
			Level:       LevelDangerous,
			Group:       "records",
			SideEffects: []string{"plugin_or_asset_mutation"},
			Constraints: []string{"never_edit_existing_mod"},
		}
	case n == "housecarl_apply" || n == "housecarl_create" || n == "housecarl_create_plugin" ||
		n == "housecarl_copy" || n == "housecarl_forward" || n == "housecarl_place" ||
		n == "housecarl_write_seq" || n == "housecarl_bsa_extract" || n == "housecarl_compile_script" ||
		n == "housecarl_set_mo2_instance" || n == "housecarl_set_tool_path":
		return Metadata{
			Level:       LevelSafeWrite,
			Group:       "records",
			SideEffects: []string{"mo2_new_mod_or_config"},
			Constraints: []string{"never_edit_existing_mod"},
		}
	default:
		return Metadata{Level: LevelDangerous, Group: "records", SideEffects: []string{"unknown_housecarl_tool"}}
	}
}

func classifyGhidra(raw string) Metadata {
	n := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(n, "list_") || strings.HasPrefix(n, "search_") ||
		n == "decompile_function" || n == "disassemble" || n == "read_bytes" || n == "gen_callgraph":
		return Metadata{Level: LevelRead, Group: "re"}
	case n == "import_binary" || n == "rename_function" || n == "set_comment" ||
		n == "set_function_prototype" || n == "save":
		return Metadata{Level: LevelSafeWrite, Group: "re", SideEffects: []string{"ghidra_project_write"}}
	default:
		return Metadata{Level: LevelDangerous, Group: "re", SideEffects: []string{"unknown_ghidra_tool"}}
	}
}

func classifyIDA(raw string) Metadata {
	n := strings.ToLower(raw)
	switch {
	case n == "idb_list":
		return Metadata{Level: LevelDiagnostic, Group: "re"}
	case n == "py_eval":
		return Metadata{
			Level:       LevelDangerous,
			Group:       "re",
			SideEffects: []string{"arbitrary_idapython_exec"},
			Constraints: []string{"requires_confirmation"},
		}
	case n == "idb_save" || n == "idb_close" || n == "rename" || n == "set_comments" ||
		n == "add_bookmark" || n == "set_type" || n == "infer_types" || n == "declare_type" ||
		n == "declare_stack" || n == "delete_stack":
		return Metadata{Level: LevelSafeWrite, Group: "re", SideEffects: []string{"idb_mutation"}}
	case n == "idb_open" || n == "lookup_funcs" || strings.HasPrefix(n, "list_") ||
		n == "decompile" || n == "disasm" || n == "analyze_funcs" ||
		strings.HasPrefix(n, "xrefs_") || n == "callees" || n == "callgraph" ||
		n == "basic_blocks" || n == "search_structs" || n == "read_struct" ||
		strings.HasPrefix(n, "get_") || strings.HasPrefix(n, "find") ||
		n == "int_convert" || n == "stack_frame":
		return Metadata{Level: LevelRead, Group: "re"}
	default:
		return Metadata{Level: LevelDangerous, Group: "re", SideEffects: []string{"unknown_ida_tool"}}
	}
}

func extractAction(rawArgs json.RawMessage, field string) (string, map[string]any) {
	if len(rawArgs) == 0 || string(rawArgs) == "null" {
		return "", nil
	}
	var m map[string]any
	if json.Unmarshal(rawArgs, &m) != nil {
		return "", nil
	}
	if s, ok := m[field].(string); ok {
		return strings.ToLower(strings.TrimSpace(s)), m
	}
	return "", m
}

func classifyDevbench(raw string, args json.RawMessage) Metadata {
	n := strings.ToLower(raw)
	liveConstraints := []string{"requires_live_game"}
	switch n {
	case "ping", "inspect", "forms", "log", "mcp_bridge_setup", "devbench.selftest":
		return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
	case "memory":
		action, _ := extractAction(args, "action")
		if action == "read" || action == "resolve" {
			return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
		}
		if action == "write" {
			return Metadata{Level: LevelConfirm, Group: "live", SideEffects: []string{"live_memory_write"}, Constraints: liveConstraints}
		}
		return Metadata{Level: LevelConfirm, Group: "live", SideEffects: []string{"live_memory_action"}, Constraints: liveConstraints}
	case "game":
		action, _ := extractAction(args, "action")
		switch action {
		case "list", "gettimescale", "getdifficulty", "getalwaysactive":
			return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
		case "delete":
			return Metadata{Level: LevelDenied, Group: "live", SideEffects: []string{"save_delete"}, Constraints: []string{"irreversible"}}
		case "save", "load", "loadlast":
			return Metadata{Level: LevelConfirm, Group: "live", SideEffects: []string{"save_state_change"}, Constraints: liveConstraints}
		default:
			return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"live_game_state"}, Constraints: liveConstraints}
		}
	case "files":
		action, _ := extractAction(args, "action")
		switch action {
		case "list", "read":
			return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
		case "delete":
			return Metadata{Level: LevelConfirm, Group: "live", SideEffects: []string{"filesystem_delete"}, Constraints: liveConstraints}
		default:
			return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"filesystem_write"}, Constraints: liveConstraints}
		}
	case "gfx":
		op, _ := extractAction(args, "op")
		if op == "get" {
			return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
		}
		return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"scaleform_mutation"}, Constraints: liveConstraints}
	case "papyrus":
		action, _ := extractAction(args, "action")
		if action == "list" || action == "describe" {
			return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
		}
		return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"live_papyrus_exec"}, Constraints: liveConstraints}
	case "console":
		return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"live_console_exec"}, Constraints: liveConstraints}
	case "quit":
		return Metadata{Level: LevelConfirm, Group: "live", SideEffects: []string{"game_shutdown"}, Constraints: liveConstraints}
	case "wait", "sleep":
		_, m := extractAction(args, "action")
		if n == "wait" && m != nil {
			_, hasHours := m["hours"]
			_, hasMS := m["ms"]
			_, hasUntil := m["until"]
			if !hasHours && (hasMS || hasUntil) {
				return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
			}
		}
		return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"game_time_advance"}, Constraints: liveConstraints}
	case "recordings":
		action, _ := extractAction(args, "action")
		if action == "list" || action == "describe" || action == "validate" {
			return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
		}
		if action == "delete" {
			return Metadata{Level: LevelConfirm, Group: "live", SideEffects: []string{"recording_delete"}, Constraints: liveConstraints}
		}
		return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"recording_mutation"}, Constraints: liveConstraints}
	}

	readActions := map[string][]string{
		"menu":     {"list", "describe"},
		"camera":   {"get"},
		"map":      {"get", "locate"},
		"actor":    {"listidles", "status"},
		"probe":    {"list", "read"},
		"notice":   {"list"},
		"scenario": {"list", "status"},
		"input":    {"capabilities", "status", "observe", "reachstatus"},
		"capture":  {"status"},
		"record":   {"status"},
	}
	if allowed, ok := readActions[n]; ok {
		action, _ := extractAction(args, "action")
		for _, a := range allowed {
			if action == a {
				return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
			}
		}
		return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"live_game_state"}, Constraints: liveConstraints}
	}
	return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"live_game_action"}, Constraints: liveConstraints}
}

func classifySkyLink(raw string) Metadata {
	n := strings.ToLower(strings.ReplaceAll(raw, "_", ""))
	liveConstraints := []string{"requires_live_game"}
	switch n {
	case "checkconnection", "getgamesafety":
		return Metadata{Level: LevelDiagnostic, Group: "live", Constraints: liveConstraints}
	case "installplugin", "sortloadorder", "cleanplugins":
		return Metadata{Level: LevelDenied, Group: "live", SideEffects: []string{"load_order_mutation"}, Constraints: []string{"never_call_unasked"}}
	case "savegame", "takesnapshot", "loadsave", "loadmostrecentsave", "killactor":
		return Metadata{Level: LevelConfirm, Group: "live", SideEffects: []string{"save_or_actor_destructive"}, Constraints: liveConstraints}
	case "getcharacterblueprint":
		return Metadata{Level: LevelSafeWrite, Group: "live", SideEffects: []string{"filesystem_write"}, Constraints: liveConstraints}
	}
	for _, prefix := range []string{"get", "list", "read", "search", "scan", "poll"} {
		if strings.HasPrefix(n, prefix) {
			return Metadata{Level: LevelRead, Group: "live", Constraints: liveConstraints}
		}
	}
	return Metadata{Level: LevelDangerous, Group: "live", SideEffects: []string{"live_game_state"}, Constraints: liveConstraints}
}

func classifyUnknown(defaultPerm string, ann *mcp.ToolAnnotations) Metadata {
	if defaultPerm != "" && Level(defaultPerm).Valid() {
		return Metadata{Level: Level(defaultPerm)}
	}
	if ann != nil && ann.ReadOnlyHint && (ann.DestructiveHint == nil || !*ann.DestructiveHint) {
		return Metadata{Level: LevelRead}
	}
	return Metadata{Level: LevelDangerous, SideEffects: []string{"unclassified_tool"}}
}
