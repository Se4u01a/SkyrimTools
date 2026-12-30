# Quest doctor: diagnose a stuck, unstarting, or broken quest

Workflow for finding out why a quest never starts, stalls at a stage, vanishes from the journal, or reports
"completed" without finishing — by comparing what plugins **define** (offline) against what the **running game**
reports (live). Diagnoses first; **never** changes quest state or saves without the user's explicit request.

Adapted from `skyrim-ai-assistant-toolkit` `quest-doctor` (c) 2026 WingedGuardian, MIT License.

---

## Four symptoms, four causes

| Symptom | Usual cause | Settling evidence |
|---|---|---|
| Never starts | start condition or Story Manager event never fired; a required alias failed to fill; missing `.seq` for Start-Game-Enabled dialogue | QUST record conditions, aliases, `Start Game Enabled` / `Run Once` flags, `Data/SEQ/<plugin>.seq`; live `running == 0` |
| Stuck on a stage | trigger for the next stage (dialogue, alias death, trigger box, script) is unreachable or overridden | stage list + fragments; override chain on both the QUST and its trigger record |
| Missing from journal | objectives were not displayed, or journal stopped listing them | live objective states vs completed stages |
| "Completed" but not done | a mod set a completion stage without running its script fragment, or a patch broke the fragment | completed flag vs stage list + override chain |

---

## 1. Identify the quest

Get the FormID or EditorID from the user, `housecarl_records`, or in-game console (`help "<name>" 4` — look at `QUST`
rows). Track the plugin-qualified identity (`XXXXXX:Plugin.esp`) from here on; runtime `FExxxxxx` slots vary by load
order.

## 2. Offline definition (no game needed)

- **Who overrides it:** `housecarl_check` on the quest FormID (or `scripts\esp\espscan.py` for raw subrecords when
  houseCARL is unavailable). An unrelated mod winning the QUST override is the first suspect.
- **Inspect the QUST record:** `housecarl_records` comparing the winner against earlier versions:
  - stages (and which carry Papyrus fragments),
  - objectives and display indices,
  - aliases (fill type, conditions, `Optional` / `Allow Reserved` flags),
  - start conditions, `Start Game Enabled`, `Run Once`.
- **Inspect the next stage's trigger:** find the INFO (dialogue), trigger box, alias script, or SMQN node that calls
  `SetStage`, and run `housecarl_check` on **that** record too.
- Check whether `Data/SEQ/<plugin>.seq` exists for Start-Game-Enabled quests (`housecarl_asset_status`).

## 3. Live runtime state (read-only)

If the game is running with the save loaded (`skyrim-live-game`):

- **SkyLink AI (preferred for aliases & script properties):**
  - `GetQuestInfo` / `GetQuestStages` — running/completed state and stage history.
  - `GetQuestAliases` — who filled each alias (or which required alias is empty!).
  - `ReadQuestVariables` — current values of the quest script's properties.
  - *(Note: SkyLink refuses reads while a menu or message box is open.)*
- **DevBench (works even with a menu open):**
  - `python scripts\live\devbench.py inspect quests`
  - `python scripts\live\devbench.py call papyrus "{\"action\":\"call\",\"script\":\"Quest\",\"function\":\"GetCurrentStageID\",\"self\":{\"form\":\"0x<ref>\"},\"args\":[]}" --write` (`papyrus action=call` is write-gated in `devbench.py` because arbitrary Papyrus calls can mutate VM state; also `IsRunning`, `IsCompleted`, `IsStageDone`).
  - With user permission to use console: `sqv <editorId>` (always with `capture: true`).

## 4. Diagnose, then propose the smallest safe fix

State which row of the table matches and separate **proven** evidence (record/log/live values) from **inferred**
causes. Then propose the minimal fix (applying nothing until the user agrees):

1. **Unreachable stage trigger:** `setstage <quest> <nextStage>` so the stage's fragment executes. **Never** skip
   past a stage whose fragment gives items, starts another quest, or moves an NPC without listing what gets skipped.
2. **Broken override between mods:** build a patch in a **new MO2 mod folder** (never edit another author's mod).
3. **Missing Start-Game-Enabled quest on an existing save:** confirm `SEQ` file exists; `Quest.Start()` only with
   user approval (some SGE quests do not auto-start mid-playthrough).
4. **Forced completion (`completequest`):** last resort only — skips stage fragments; explain exactly what will not run.

Any runtime change modifies the active session and, once saved, the save. Tell the user to keep a backup of both
`.ess` and `.skse`, and finish with "NOT tested in game" for any proposed patch.
