# Vanilla Game Mechanics, Record Reference & Bug Catalogue

Reference baseline (sourced from UESP, verified on flat Skyrim SE/AE; VR unchecked) for sorting modlists and
deciding whether two gameplay mods conflict, stack, or overwrite each other.

Adapted from `skyrim-ai-assistant-toolkit` `KNOWLEDGEBASE.md` (c) 2026 WingedGuardian, MIT License.

---

## Combat & Defense Formulas

### Weapon damage
```
displayed = Round[(base + smithing_inc) * (1 + skill/200) * (1 + perks) * (1 + items) * (1 + potion) * (1 + SeekerOfMight)]
```
- **Skill scaling:** +0.5% per point for the player, **+2% for NPCs** (NPCs scale ~4x faster).
- **Perks:** Armsman / Barbarian / Overdraw = `0.2 * rank` (rank 5 = +100%), multiplicative with skill & smithing.
- **Attack speed:** `APS = speed / 0.867` (dagger `1.3`, sword `1.0`, war axe `0.9`, mace `0.8`, greatsword/battleaxe `0.7`, warhammer `0.6`). Dual-wield off-hand takes 50% longer (~+33% DPS); off-hand speed governs dual power attacks.
- **Power attacks:** single `x2`, dual-wield power (3 hits) `x1.5/hit` (`0.5x` stamina/hit), bash `x0.5`, power bash `x1.5`. Stamina cost = `(40 + weight * 2) * mult * (1 - perk)`. Only 1 Stamina is needed.
- **Difficulty multipliers:** Novice (NPC x2 / Player x0.5), Apprentice (x1.5 / x0.75), Adept (x1 / x1), Expert (x0.75 / x1.5), Master (x0.5 / x2), Legendary (x0.25 / x3). Applies to followers and summons.
- **NPC-only `Extra Damage` perks:** multiply NPC damage separately (`x1.12..x6`); enemy overhauls frequently edit these.

### Critical hits
- Crit extra damage = `floor(base * 0.5)` stored per weapon; **bypasses armor**, does **NOT** scale with smithing, skill, weapon perks, sneak, or power attacks.
- Bladesman / Deep Wounds / Critical Shot: 10/15/20% chance (`x1.0`/`x1.25`/`x1.5` crit damage).
- Critical Charge: 100% double crit unless Bladesman/Deep Wounds reduces it to 10/15/20%.

### Armor rating & penetration
```
item_rating = CEILING[(base + quality) * (1 + 0.4 * (skill + skill_eff) / 100)]
              * (1 + CustomFit/WellFitted) * (1 + MatchingSet) * (1 + Juggernaut/AgileDefender)
DR%         = displayed * 0.12 + 3.00 * worn_armor_pieces_incl_shield
```
- Hidden bonus: **+25 rating per armor piece** (clothing/robes give 0).
- **Hard cap: 80% physical DR** (667 total rating = **567 displayed** with 4 pieces, **542 displayed** with shield).
- NPC armor formula uses skill coefficient `1.5` instead of `0.4`.
- **Armor penetration:** `effective = rating * (1 - pen)`. Bone Breaker / Skullcrusher (25/50/75%) and Enhanced Crossbow (50%). Against 75% penetration, 80% DR requires `2,668` total (**`2,268` displayed**).

### Blocking
- Base terms: shield `45 + 0.2 * BASE_armor * (1 + Block * 1.5 / 100)`; weapon `30 + 0.2 * ENEMY_weapon_base * (1 + Block * 1.5 / 100)`. Power attack mult `fBlockPowerAttackMult = 0.66`.
- **Block cap: 85%** -> stacks multiplicatively with 80% armor for **97% total physical mitigation**.
- Shield Wall actual ranks: 10/20/30/40/50% (vanilla UI text is wrong; USSEP fixes text).
- Elemental Protection: 50% fire/frost/shock health reduction while blocking with a shield.

### Magic / elemental resistance & Spell Absorption
- **Magic Resistance:** additive, hard-capped at **85%** for the player (NPCs can reach 100%).
- **Elemental resists (Fire/Frost/Shock):** each capped at **85%** and applied **multiplicatively after** Magic Resistance (`15% * 15% = 2.25%` damage taken = **97.75% total**).
- **Spell Absorption rolls BEFORE Magic Resistance** and completely negates the spell + restores magicka when triggered.

### Spell cost & stagger
- `Cost = base * (1 - (skill/400)^0.65) * perk * (1 - sum_FortifySchool) * dual_cast`. Dual cast is `2.8x` cost for `2.2x` magnitude. Skill 100 gives ~`0.5939` (`-41%`).
- Stagger weapon values: dagger `0`, sword `0.75`, war axe `0.85`, mace `1.0`, greatsword `1.1`, battleaxe `1.15`, warhammer `1.25`.

---

## Crafting & Leveling Formulas

- `XP to next = ImproveMult * (lvl - 1)^1.95 + ImproveOffset`; `XP per use = UseMult * baseXP + UseOffset`.
  - **Alchemy:** `UseMult=0.75`, `ImproveMult=1.6`, `Offset=65`, `baseXP = 1 + gold_value`.
  - **Enchanting:** `UseMult=900`, `ImproveMult=1`, `Offset=170`, `baseXP = 1` flat (independent of value/soul size!).
  - **Smithing:** `UseMult=1`, `ImproveMult=0.25`, `Offset=300`, `baseXP = 25 + 3 * value^0.65`.
- **Enchanting formula split (vanilla vs USKP/USSEP):** vanilla adds Fortify Enchanting potion into *effective skill* (`1 + (s/100)*((s/100)-0.14)/3.4`); USKP multiplies `(1 + FortifyEnchPotion)` separately and blocks Necromage/Fortify-Restoration from feeding enchanting.
- **Alchemy <-> Enchanting loop:** two distinct ecosystems depending on whether USSEP's Fortify Restoration fix is present.
- **Enchantment slot legality** is keyword-driven (`KYWD` + `ENCH`).

---

## Vanilla Record Reference (FormIDs & EditorIDs)

FormIDs below are 6-digit local IDs under `00` (`Skyrim.esm`). Records are **overwritten whole** (no automatic field merge).

- **Multi-rank PERKs are separate records:** e.g. `Armsman00 000babe4`, `Armsman20 00079343`, `Armsman40 00079342`, `Armsman60 00079344`, `Armsman80 00079345`; `Alchemist00 000be127`..`Alchemist80 000c07cd`; `MageArmor30/50/70 000d7999/9a/9b`. Always search by EDID prefix, never a single FormID.
- **Commonly contested PERKs:** `SteelSmithing 000cb40d`, `ArcaneBlacksmith 0005218e`, `DragonArmor 00052190`, `ShieldWall 000bccae`, `Overdraw00 000babed`, `Stealth00 000be126`, `Enchanter00 000bee97`, `MagicResistance 00053128`, `Atronach 000581f7`, `Juggernaut00 000bcd2a`, `AgileDefender00 000be123`, `Necromage 000581e4`, `Recovery 000581f4`, `Respite 000581f9`.
- **Three parallel MGEF channels (do NOT collide):**
  - `Alch*` (potions/poisons): e.g. `AlchDamageHealth 0003eb42`, `AlchRestoreHealth 0003eb15`, `AlchFortify* 0003eb18–0003eb29`.
  - `Ench*` (gear enchants): e.g. `EnchResistFireConstantSelf 00048c8b`, `EnchFortify*ConstantSelf 0007a0f2–0007a106` (`Alchemy 0008b65c`, `ArmorRating 00017120`).
  - Spell / ability (`Ab*`): e.g. `AbResistMagic 00053124`, `FireDamageFFAimed 00012f03`, `RestoreHealthFFSelf 0001cea6`.
  - *Note:* `KWDA` on `Alch*` MGEFs drives Physician/Benefactor/Poisoner perks — check `KWDA` in patches.
- **Contiguous `KYWD` blocks:**
  - Stations: `CraftingSmithingForge 00088105`, `SharpeningWheel 00088108`, `ArmorTable 000adb78`, `Skyforge 000f46ce`, `Smelter 000a5cce`, `TanningRack 0007866a`, `Cookpot 000a5cb3`.
  - Weapons: `WeapTypeSword..Staff 0001e711–0001e716`, `WeapMaterialWood..Daedric 0001e717–0001e71f`, `WeapTypeGreatsword/Battleaxe/Warhammer 0006d931/32/30`, `WeapMaterialSilver 0010aa1a`.
  - Armor: `ArmorHeavy 0006bbd2`, `ArmorLight 0006bbd3`, `ArmorMaterial* 0006bbd4–0006bbe7`, `ArmorCuirass..Jewelry 0006c0ec/ed/ee/ef`, `000965b2`, `0006bbe8/e9`.
  - Vendor/Magic: `VendorItemWeapon/Armor/Jewelry/Arrow 0008f958/59/5a`, `000917e7`, `MagicDisallowEnchanting 000c27bd`.
  - **Whole-list overwrite:** two mods adding different keywords to one record collide on the entire `KWDA` array; union them in a patch.

---

## Vanilla Bug Catalogue & Sorting Heuristics

Categories: **`[Official]`** (already fixed in current SE/AE), **`[USSEP]`** (Unofficial Patch record overrides — load after masters; downstream plugins must forward fixes), **`[Fix-mod]`** (dedicated ESP/SKSE plugin), **`[Overhaul]`** (owns whole record sets; fixes are side effects).

- **Notable `[USSEP]` record fixes:** Notched Pickaxe inert (`2.0.0`), Ancient Knowledge Dwarven tempering (`1.3.1`), Steel Smithing missing Imperial weapons (`2.0.7`), Falmer Helmet + circlet (`1.2`), Fortify Restoration loop (`1.3.0`), Necromage vampire self-boost (`1.2.3`), Grand Healing stamina to undead/automata (`2.0.5`), Sabre cat/fox respawn bug (`2.0.0`).
- **Version-sensitive `[USSEP]` fixes:** `Recovery` perk frozen magnitude (`2.1.3`), `Respite` stamina on Grand/Necromantic Healing (`4.1.5`) — older USSEP copies lack these!
- **Already `[Official]` on SE/AE (ignore redundant fix mods):** Ebony dagger speed (`1.5.24`), Matching Set/Custom Fit (`1.9.26`), Deflect Arrows (`1.5.24`), Marked For Death self-stack (`1.6.629`), Twin Souls vampirism (`1.6.629`), Blessing of Talos 0% display (`1.6.1130`), Ebony/Glass/Honed Draugr value fixes (`1.6.1130`), Mannequin walking (`1.6.629`).
- **Unfixed engine quirks:** Arcane Blacksmith lost after Legendary reset, enchanted-item gold value dropping with higher Enchanting, Circle of Protection + Atronach free magicka, Dragon Aspect blocking enchanting, weapon-hotkey unbinding for duplicates, 3–10 s weapon-switch delay, quicksave CTD after long sessions.
- **Sorting heuristics:**
  1. **USSEP** anchors after official masters; every record override after it decides per-record whether USSEP's fix survives.
  2. Dedicated fix mods (e.g. `Blood on the Ice`) override the same quest record USSEP touches — pick intentionally and check conflicts.
  3. **SKSE-plugin fix mods** (SSE Engine Fixes, Scrambled Bugs, Bug Fixes SSE) have no ESP load-order slot; match them to the exact game version.
  4. Never assume an overhaul's incidental bug fix covers every rank or keyword — check records with `housecarl_check` / `housecarl_records`.
