# Pre-reversed `SkyrimSE.exe.i64` Inventory (SE 1.5.97)

What is already reversed inside `%SKYRIM_IDA_DB_DIR%\SkyrimSE.exe.i64` (default `re\ida\SkyrimSE.exe.i64`), so agents can
grab existing names, singletons, vtables, and `RE::` struct layouts immediately instead of re-reversing from scratch.

All numbers, addresses, REL::IDs, xref counts, and struct sizes below were read directly from `SkyrimSE.exe.i64` via
`idalib` (IDA Professional `9.3.260421`) and cross-checked against `REL_ID_Offset_data\offsets-1.5.97.0.txt`.
Usage and session lifecycle: **[ida-pro-mcp.md](ida-pro-mcp.md)**.

## 1. Database Summary

| Property | Value |
|---|---|
| Binary | `SkyrimSE.exe` `1.5.97.0` |
| Image base | `0x140000000` (RVA = `VA - 0x140000000`) |
| Address range | `0x140001000` – `0x143708000` |
| Segments | `.text` (`0x140001000`–`0x141509000`, 22,052,864 B + `0x1435F2000`–`0x1435F4000`, 8,192 B), `.idata` (`0x141509000`–`0x14150A1B8`, 4,536 B), `.rdata` (`0x14150A1B8`–`0x141DB0000`, 9,068,104 B), `.data` (`0x141DB0000`–`0x143498000`, 24,018,944 B), `.pdata` (`0x143498000`–`0x1435EF000`, 1,404,928 B), `.tls` (`0x1435EF000`–`0x1435F2000`), `.gfids` (`0x1435F4000`–`0x1435F5000`), `.bind` (`0x1436DB000`–`0x143708000`) |
| Total functions | **113,697** |
| Named functions | **79,675 (70.1%)** across **7,407** distinct classes/namespaces |
| Unnamed functions | **34,022** (`29,959` `FUN_*` Ghidra-origin, `2,736` `sub_*`, `909` `nullsub_`/`j_nullsub_`, `418` other auto-names) |
| Functions with comments | **4,863** (many carry `Alternative name is '...'` or `BSFixedString` token notes) |
| Non-auto global labels | **70,792** (`7,280` vtables, `17,770` singleton/manager/global names, `45,742` other) |
| Settings in `.data` | **3,511** `gGameSetting_*`, **131** `gINIPref*` |
| Local Types | **43,192** (`39,049` structs incl. **7,436** `RE::*` types, `1,609` unions, `2,407` enums, `127` typedefs) |

## 2. Naming Conventions & Search Traps (Read First)

1. **Functions do NOT use `RE::`.** Only 11 of 79,675 named functions start with `RE::`. Search bare class names:
   `Actor::`, `PlayerCharacter::`, `TESObjectREFR::`, `Main::`, `ExtraDataList::` — not `RE::Actor::`.
2. **Local Types DO use `RE::`.** 7,436 CommonLibSSE types live under `RE::*` (`RE::Actor`, `RE::PlayerCharacter`,
   `RE::BSScript::Internal::VirtualMachine`). Core classes also have bare duplicates (`Actor`, `PlayerCharacter`,
   `Main`, `HitData`, `SkyrimVM`, `BSAnimationGraphManager`).
3. **VA suffix `_140XXXXXX`.** 27,959 functions end with an address suffix (e.g. `Main::Update_1405B2FF0`,
   `PlayerCharacter::IsBlocking_140608AF0`). Search by prefix/substring (`ida_list_funcs`) or address (`ida_lookup_funcs`),
   never assume an unsuffixed exact name.
4. **Double underscore `__` for nested namespaces in function names:**
   `GameFunc__handler` (710), `ConsoleFunc__handler` (434), `GameFunc__native` (385), `papyrus__Actor` (173),
   `papyrus__ObjectReference` (116), `papyrus__Game` (86), `BSScript__Internal__VirtualMachine` (93),
   `CraftingSubMenus__*`, `BSResource__*`.
5. **Ghost shadow labels at `0x1426...` in `.data` (TRAP).** Labels like `0x142680DB0 gMain_142F26BF8` and
   `0x14261FB70 gPlayerCamera_142EC59B8` are import artifacts shifted by `-0x8A5E48`: they have **0 xrefs** and
   **no Address Library ID**. Always use the real `.data` pointers (`0x141EB...`, `0x142EC...`–`0x14302...`) and
   verify xrefs with `ida_xrefs_to` or check the ID via `addrlib.py` / `se2ae.py`.
6. **Non-obvious real singleton names:** `playerMaybe` (`PlayerCharacter*`), `appMain` (`Main*`),
   `?tes@@3PEAVTES@@EA` (`TES*`), `PlayerControls_Singletone` (DB typo), `tManagerInstanceS` (`BSAudioManager*`).
7. **Incomplete forward-declared type:** `RE::SpellItem` is forward-declared (`size = 0xFFFFFFFFFFFFFFFF`) in this DB;
   check sizes before casting.

## 3. Subsystem Coverage Map

| Subsystem | Classes | Named funcs | Top classes (count) |
|---|---:|---:|---|
| Actor / AI / Combat / Movement | 977 | 9,255 | `Actor`(1084), `AIProcess`(723), `PlayerCharacter`(403), `CombatBehaviorTree`(166), `ProcessLists`(161), `CombatBehaviorStack`(114), `Character`(110), `TESPackage`(98), `CombatGroup`(95), `CombatMathUtilities`(84), `MovementControllerNPC`(72), `MovementAgentPathFollowerStandard`(72) |
| Animation / Havok / Physics | 979 | 6,758 | `ahkpWorld`(96), `BSAnimationGraphManager`(86), `IAnimationGraphManagerHolder`(84), `BShkbAnimationGraph`(82), `hkbStateMachine`(77), `hkbBehaviorGraph`(71), `hkpCollisionDispatcher`(70), `bhkRigidBody`(69), `hkaSplineCompressedAnimation`(62), `hkpRigidBody`(59), `hkpShapeContainer`(58), `bhkWorld`(57) |
| Forms / World / Inventory / ExtraData | 333 | 4,507 | `TESObjectREFR`(538), `ExtraDataList`(475), `TESObjectCELL`(331), `TESNPC`(138), `TESForm`(121), `TES`(113), `TESWorldSpace`(111), `TESPackage`(98), `TESQuest`(96), `InventoryChanges`(94), `TESDataHandler`(91), `TESFullName`(61) |
| Papyrus VM / Scripting / Console | 530 | 4,187 | `GameFunc__handler`(710), `ConsoleFunc__handler`(434), `GameFunc__native`(385), `papyrus__Actor`(173), `papyrus__ObjectReference`(116), `BSScript__Internal__VirtualMachine`(93), `papyrus__Game`(86), `Script`(79), `SkyrimVM`(71), `BSScript`(53), `BSScript__NF_util__NativeFunctionBase`(47) |
| Rendering / NetImmerse / Audio | 85 | 1,572 | `ImageSpaceEffect`(143), `NiBoneMatrixSetterI`(136), `NiAVObject`(115), `BSGraphics`(94), `BSAudioManager`(87), `NiStream`(78), `NiNode`(70), `BSShaderProperty`(55), `ShadowSceneNode`(49), `BSShaderAccumulator`(49), `BSLightingShaderProperty`(46), `NiCamera`(39) |
| Magic / Spells / Effects / Projectiles | 46 | 863 | `Projectile`(142), `MagicCaster`(76), `MagicTarget`(69), `MagicItem`(63), `ActiveEffect`(62), `ActorMagicCaster`(59), `Explosion`(40), `SpellItem`(33), `EffectSetting`(28), `EnchantmentItem`(27), `EffectItem`(26), `Hazard`(24) |
| Save / Load / Main Loop / Jobs / Resources | 92 | 843 | `BSResource`(117), `TaskQueueInterface`(105), `BGSSaveLoadManager`(46), `Main`(35), `IOManager`(28), `BSResourceNiBinaryStream`(18), `BSWin32TaskletManager`(18), `BGSSaveLoadGame`(16), `ScrapHeap`(16), `BSWin32SystemUtility`(14) |
| UI / Scaleform / Menus | 58 | 422 | `MenuTopicManager`(34), `IMenu`(26), `CraftingSubMenus__EnchantConstructMenu`(24), `MapMenu`(22), `MenuControls`(20), `InventoryMenu`(17), `CraftingSubMenus__ConstructibleObjectMenu`(16), `BarterMenu`(14), `UISaveLoadManager`(14), `GFxValue`(13), `ContainerMenu`(13), `MagicMenu`(13) |
| Quests / Dialogue / Story | 21 | 292 | `TESQuest`(96), `TESTopicInfo`(31), `BGSRefAlias`(23), `TESTopic`(23), `BGSStoryTeller`(19), `BGSStoryManagerQuestNode`(14), `TESCondition`(13), `BGSStoryManagerNodeBase`(10), `BGSDialogueBranch`(8), `BGSStoryManager`(8), `DialogueItem`(7) |
| Input / Camera / Controls | 13 | 224 | `PlayerCamera`(76), `PlayerControls`(38), `ThirdPersonState`(28), `ControlMap`(18), `FirstPersonState`(17), `TESCamera`(12), `BSInputDevice`(12), `TESCameraState`(9), `PlayerCameraTransitionState`(6), `BSInputDeviceManager`(5) |

Container/template helpers are also heavily named: `BSTArray`(1744), `BSTHashMap`(1249), `j_BSTArray`(485),
`BSScrapArray`(213), `std`(172), `j_BSTHashMap`(158), `BSTScrapHashMap`(123), `BSTEventSource`(107).

Top Local Type prefixes (43,192 total): `RE`(7436), `std`(6126), `Auto`(2854), `Combat`(1206), `REL`(1075),
`BSS`(1020), `Ni`(908), `SKSE`(826), `BSTD`(721), `REX`(655), `fmt`(533), `Concrete`(462), `BSTS`(414), `Extra`(367).

## 4. Verified `.data` Engine Singletons & Global Pointers

All 26 entries below have verified xrefs and SE 1.5.97 Address Library IDs (none are `0x1426...` ghost labels).

| Role | IDA Name | VA | RVA | SE REL::ID | Xrefs |
|---|---|---|---:|---:|---:|
| PlayerCharacter* | `playerMaybe` | `0x142F26EF8` | `+2F26EF8` | `517014` | 2,693 |
| Main* | `appMain` | `0x142F26BF8` | `+2F26BF8` | `516943` | 100 |
| TES* | `?tes@@3PEAVTES@@EA` | `0x142F26B20` | `+2F26B20` | `516923` | 655 |
| TESDataHandler* | `pTESDataHandler` | `0x141EBE428` | `+1EBE428` | `514141` | 498 |
| ProcessLists* | `pProcessLists` | `0x141EBEAD0` | `+1EBEAD0` | `514167` | 434 |
| UI* | `pUI` | `0x141EBEB20` | `+1EBEB20` | `514178` | 295 |
| SkyrimVM* | `pSkyrimVM` | `0x141EC3B78` | `+1EC3B78` | `514315` | 222 |
| BGSSaveLoadManager* | `pSaveLoadManager` | `0x142F26740` | `+2F26740` | `516860` | 177 |
| PlayerCamera* | `pPlayerCamera` | `0x142EC59B8` | `+2EC59B8` | `514642` | 201 |
| PlayerControls* | `PlayerControls_Singletone` | `0x142EC5BD8` | `+2EC5BD8` | `514706` | 122 |
| ControlMap* | `gControlMap` | `0x142EC5BD0` | `+2EC5BD0` | `514705` | 146 |
| MenuControls* | `pMenuControls` | `0x142F003F8` | `+2F003F8` | `515124` | 77 |
| BSInputDeviceManager* | `pBSInputDeviceManager` | `0x142F257A8` | `+2F257A8` | `516574` | 88 |
| BSAudioManager* | `tManagerInstanceS` | `0x142F69C60` | `+2F69C60` | `523572` | 34 |
| ConsoleLog* | `pConsoleLog` | `0x142F000F0` | `+2F000F0` | `515064` | 899 |
| MemoryManager | `gMemoryManager` | `0x141EBD280` | `+1EBD280` | `514110` | 16,374 |
| TaskQueueInterface* | `TaskQueueInterface::pInstance` | `0x142F38978` | `+2F38978` | `517228` | 212 |
| CombatManager | `gCombatManager` | `0x142F4AD88` | `+2F4AD88` | `518706` | 84 |
| ScriptEventSourceHolder | `scriptEventSourceHolder` | `0x141EBF7B0` | `+1EBF7B0` | `514271` | 12 |
| Calendar* | `pCalendar` | `0x141EC0A80` | `+1EC0A80` | `514287` | 208 |
| InterfaceStrings* | `g_interfaceStringsSingleton` | `0x141EC0A78` | `+1EC0A78` | `514286` | 457 |
| UserEvents | `UserEvents_142F25250` | `0x142F25250` | `+2F25250` | `516458` | 219 |
| GameSettingCollection | `gGameSettingCollection` | `0x142EC58B0` | `+2EC58B0` | `514622` | 7,034 |
| INISettingCollection | `gINISettingCollection` | `0x14301D758` | `+301D758` | `524557` | 3,432 |
| BSThreadStagesManager* | `pBSThreadStagesManager` | `0x142F26670` | `+2F26670` | `516849` | 13 |
| ExteriorCell singleton | `gExteriorCellSingleton` | `0x141EC0A48` | `+1EC0A48` | `514280` | 44 |

Additionally, `.data` contains **3,511** named `gGameSetting_*` globals (e.g. `gGameSetting_fLeveledLockMult` at
`0x141DB12C8`, ID `500788`) and **131** `gINIPref*` globals.

## 5. Verified Core Vtables (`.rdata`, 7,280 total)

| Class | VA | RVA | SE REL::ID |
|---|---|---|---:|
| `ActiveEffect` | `0x141636EE0` | `+1636EE0` | `257579` |
| `Actor` | `0x141655640` | `+1655640` | `260538` |
| `ActorMagicCaster` | `0x141637490` | `+1637490` | `257613` |
| `BGSSaveLoadManager` | `0x1416443C0` | `+16443C0` | `258756` |
| `BSAnimationGraphManager` | `0x14173F498` | `+173F498` | `282127` |
| `BSFadeNode` | `0x14184CB50` | `+184CB50` | `302849` |
| `BSScript::Internal::VirtualMachine` | `0x1418477B0` | `+18477B0` | `302434` |
| `BShkbAnimationGraph` | `0x141741A20` | `+1741A20` | `282351` |
| `Character` | `0x14165DA40` | `+165DA40` | `261397` |
| `ContainerMenu` | `0x1416AD8F0` | `+16AD8F0` | `268222` |
| `DialogueMenu` | `0x1416B09B0` | `+16B09B0` | `268589` |
| `FirstPersonState` | `0x1416A9E60` | `+16A9E60` | `267810` |
| `GameSettingCollection` | `0x141520B88` | `+1520B88` | `228486` |
| `HUDMenu` | `0x1416B2868` | `+16B2868` | `268816` |
| `IMenu` | `0x1417B6378` | `+17B6378` | `291232` |
| `INISettingCollection` | `0x1415310C8` | `+15310C8` | `230108` |
| `InventoryMenu` | `0x1416B4600` | `+16B4600` | `269049` |
| `MagicCaster` | `0x141639890` | `+1639890` | `257754` |
| `MagicMenu` | `0x1416B67B0` | `+16B67B0` | `269321` |
| `MagicTarget` | `0x14152BDF8` | `+152BDF8` | `229524` |
| `Main` | `0x14164C650` | `+164C650` | `259551` |
| `MapMenu` | `0x1416C3250` | `+16C3250` | `270809` |
| `MenuControls` | `0x1416B8308` | `+16B8308` | `269528` |
| `MovementControllerNPC` | `0x141669840` | `+1669840` | `262514` |
| `NiAVObject` | `0x141764850` | `+1764850` | `285968` |
| `NiNode` | `0x141764D50` | `+1764D50` | `285992` |
| `PlayerCamera` | `0x1416A9EE0` | `+16A9EE0` | `267812` |
| `PlayerCharacter` | `0x1416635E0` | `+16635E0` | `261916` |
| `PlayerControls` | `0x14166E838` | `+166E838` | `262983` |
| `Projectile` | `0x14167C888` | `+167C888` | `264058` |
| `ShadowSceneNode` | `0x14185BB08` | `+185BB08` | `304361` |
| `SkyrimVM` | `0x1416CDDD0` | `+16CDDD0` | `272008` |
| `SpellItem` | `0x141525720` | `+1525720` | `228888` |
| `TESCameraState` | `0x141548D68` | `+1548D68` | `232861` |
| `TESNPC` | `0x14159FCD0` | `+159FCD0` | `241857` |
| `TESObjectCELL` | `0x141566060` | `+1566060` | `235197` |
| `TESObjectREFR` | `0x141569A80` | `+1569A80` | `235511` |
| `TESPackage` | `0x141616830` | `+1616830` | `254154` |
| `TESQuest` | `0x1415A1E98` | `+15A1E98` | `242060` |
| `TESWorldSpace` | `0x14156E568` | `+156E568` | `235816` |
| `ThirdPersonState` | `0x14162F2A0` | `+162F2A0` | `256647` |
| `ahkpWorld` | `0x1417989A8` | `+17989A8` | `288899` |
| `bhkWorld` | `0x141798A28` | `+1798A28` | `288902` |
| `hkbBehaviorGraph` | `0x1416FADB0` | `+16FADB0` | `275301` |
| `hkbClipGenerator` | `0x14171D7A8` | `+171D7A8` | `278766` |
| `hkbStateMachine` | `0x14171DB80` | `+171DB80` | `278793` |

## 6. Verified Local Types / Structs (`RE::` & bare duplicates)

Sizes read directly from IDA's Local Types library (`43,192` total types, `7,436` under `RE::`).

| Type | Size | Type | Size |
|---|---:|---|---:|
| `RE::TESForm` | `0x20` (32) | `RE::MagicCaster` | `0x48` (72) |
| `RE::TESObjectREFR` | `0x98` (152) | `RE::MagicTarget` | `0x18` (24) |
| `RE::Actor` | `0x2B0` (688) | `RE::ActiveEffect` | `0x90` (144) |
| `RE::Character` | `0x2B0` (688) | `RE::HitData` | `0x90` (144) |
| `RE::PlayerCharacter` | `0xBE0` (3,040) | `RE::BGSAttackData` | `0x50` (80) |
| `RE::AIProcess` | `0x140` (320) | `RE::CombatController` | `0xD8` (216) |
| `RE::TESNPC` | `0x268` (616) | `RE::BSAnimationGraphManager` | `0xB0` (176) |
| `RE::TESObjectCELL` | `0x140` (320) | `RE::BShkbAnimationGraph` | `0x250` (592) |
| `RE::TESWorldSpace` | `0x358` (856) | `RE::hkbBehaviorGraph` | `0x130` (304) |
| `RE::TESDataHandler` | `0xDC0` (3,520) | `RE::hkbCharacter` | `0xA0` (160) |
| `RE::TESQuest` | `0x268` (616) | `RE::hkbClipGenerator` | `0x110` (272) |
| `RE::ExtraDataList` | `0x18` (24) | `RE::bhkWorld` | `0xC600` (50,688) |
| `RE::InventoryChanges` | `0x20` (32) | `RE::NiAVObject` | `0x110` (272) |
| `RE::InventoryEntryData` | `0x18` (24) | `RE::NiNode` | `0x128` (296) |
| `RE::Main` | `0x270` (624) | `RE::BSFadeNode` | `0x158` (344) |
| `RE::UI` | `0x1C8` (456) | `RE::BGSSaveLoadManager` | `0x3D0` (976) |
| `RE::IMenu` | `0x30` (48) | `RE::SkyrimVM` | `0x8978` (35,192) |
| `RE::GFxMovieView` | `0x18` (24) | `RE::BSScript::Internal::VirtualMachine` | `0x9518` (38,168) |
| `RE::PlayerCamera` | `0x168` (360) | `RE::BSAudioManager` | `0x190` (400) |
| `RE::PlayerControls` | `0x1E0` (480) | `RE::Calendar` | `0x40` (64) |
| `RE::ControlMap` | `0x128` (296) | `RE::TaskQueueInterface` | `0x1` (1) |
| `RE::BSInputDeviceManager` | `0xF0` (240) | `RE::MemoryManager` | `0x480` (1,152) |
| `RE::ProcessLists` | `0x1F0` (496) | `RE::ScrapHeap` | `0x90` (144) |

Note: `RE::SpellItem` is an incomplete forward declaration (`size = 0xFFFFFFFFFFFFFFFF`) in this DB.
Matching bare duplicates exist for core structs (`Actor` `0x2B0`, `PlayerCharacter` `0xBE0`, `TESObjectREFR` `0x98`,
`TESForm` `0x20`, `HitData` `0x90`, `Main` `0x270`, `IMenu` `0x30`, `BSAnimationGraphManager` `0xB0`,
`BShkbAnimationGraph` `0x250`, `BGSSaveLoadManager` `0x3D0`, `SkyrimVM` `0x8978`, `PlayerCamera` `0x168`,
`PlayerControls` `0x1E0`).

## 7. Verified Key Entry-Point Functions

### Main Loop
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x1405ACC20` | `+5ACC20` | `35546` | `Main::Main` |
| `0x1405ADAF0` | `+5ADAF0` | `35547` | `??1Main@@UEAA@XZ` |
| `0x1405AE010` | `+5AE010` | `35548` | `Main::StartUp` |
| `0x1405AF560` | `+5AF560` | `35552` | `Main::Shutdown` |
| `0x1405AFF90` | `+5AFF90` | `35553` | `Main::Main_AudioInit` |
| `0x1405B0120` | `+5B0120` | `35554` | `Main::InitTES` |
| `0x1405B1020` | `+5B1020` | `35556` | `Main::Swap` |
| `0x1405B1710` | `+5B1710` | `35559` | `Main::DrawWorld_And_UI` |
| `0x1405B1860` | `+5B1860` | `35560` | `Main::Draw_1405B1860` |
| `0x1405B2FF0` | `+5B2FF0` | `35565` | `Main::Update_1405B2FF0` (comment: `Main::OnIdle`, size `0x764`) |

### PlayerCharacter
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x14028E360` | `+28E360` | `19275` | `PlayerCharacter::GetItemCount` |
| `0x1405D1620` | `+5D1620` | `36259` | `PlayerCharacter::IsInMidair` |
| `0x140608800` | `+608800` | `36924` | `PlayerCharacter::IsSyncSprintState_140608800` |
| `0x140608AF0` | `+608AF0` | `36927` | `PlayerCharacter::IsBlocking_140608AF0` |
| `0x140608D40` | `+608D40` | `36935` | `PlayerCharacter::GetMoveDirectionRelativeToFacing_140608D40` |
| `0x140625FE0` | `+625FE0` | `37625` | `PlayerCharacter::GetAttackData_140625FE0` |
| `0x140627590` | `+627590` | `37642` | `PlayerCharacter::IsBashing_140627590` |
| `0x140631D70` | `+631D70` | `37810` | `PlayerCharacter::IsCasting` |
| `0x140632060` | `+632060` | `37815` | `PlayerCharacter::IsDualCasting_140632060` |
| `0x140692CD0` | `+692CD0` | `39175` | `PlayerCharacter::GetArmorValue_140692CD0` |

### CombatController
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x1404FCA00` | `+4FCA00` | `32467` | `CombatController::CombatController` |
| `0x1404FD1C0` | `+4FD1C0` | `32469` | `CombatController::CheckShouldUpdate` |
| `0x1404FD310` | `+4FD310` | `32470` | `CombatController::Update` |
| `0x1404FD450` | `+4FD450` | `32471` | `CombatController::UpdateLow` |
| `0x1404FD680` | `+4FD680` | `32472` | `CombatController::ChangeProcessLevel` |
| `0x1404FD8F0` | `+4FD8F0` | `32473` | `CombatController::AttackedBy` |
| `0x1404FD9F0` | `+4FD9F0` | `32474` | `CombatController::Disarmed` |
| `0x1404FDA00` | `+4FDA00` | `32475` | `CombatController::FiredProjectile` |
| `0x1404FDA20` | `+4FDA20` | `32476` | `CombatController::PerformedMeleeAttack` |

### Animation / Havok
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x14029D060` | `+29D060` | `19451` | `BSAnimationGraphManager::NotifyGraphDeleting` |
| `0x1404F04C0` | `+4F04C0` | `32137` | `IAnimationGraphManagerHolder::LoadAnimationGraphManager_0` |
| `0x1404F0590` | `+4F0590` | `32138` | `IAnimationGraphManagerHolder::LoadAnimationGraphManager` |
| `0x1404F06D0` | `+4F06D0` | `32140` | `?GetGraphVariable@IAnimationGraphManagerHolder@@QEBA_NAEBVBSFixedString@@AEAVNiPoint3@@@Z` |
| `0x1404F0700` | `+4F0700` | `32142` | `IAnimationGraphManagerHolder::SetGraphVariableInt_1404F0700` |
| `0x1404F0750` | `+4F0750` | `32145` | `?SetGraphVariable@IAnimationGraphManagerHolder@@QEAA_NAEBVBSFixedString@@AEBVNiQuaternion@@@Z` |
| `0x1404F1080` | `+4F1080` | `32154` | `IAnimationGraphManagerHolder::UpdateAnimationGraphManager_0` |
| `0x1404F1140` | `+4F1140` | `32155` | `IAnimationGraphManagerHolder::UpdateAnimationGraphManager` |
| `0x1404F11D0` | `+4F11D0` | `32156` | `IAnimationGraphManagerHolder::InitializeGraphManager` |
| `0x1404F12C0` | `+4F12C0` | `32157` | `IAnimationGraphManagerHolder::NotifyAnimationGraph` |

### Magic / ActiveEffect
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x14053E380` | `+53E380` | `33286` | `ActiveEffect::Dispel` |
| `0x14053E710` | `+53E710` | `33290` | `ActiveEffect::ApplyVisuals_14053E710` |
| `0x14053EED0` | `+53EED0` | `33297` | `ActiveEffect::FinishLoadGame` |
| `0x14053FB60` | `+53FB60` | `33317` | `ActiveEffect::UpdateEffect` |
| `0x140540660` | `+540660` | `33323` | `ActiveEffect::CheckCustomSkillUseConditions` |
| `0x1405412F0` | `+5412F0` | `33344` | `ActiveEffect::Finish` |
| `0x140541690` | `+541690` | `33348` | `ActiveEffect::Start` |
| `0x1405416A0` | `+5416A0` | `33349` | `ActiveEffect::Update` |
| `0x140541B20` | `+541B20` | `33356` | `ActorMagicCaster::StartChargeImpl` |
| `0x140541BF0` | `+541BF0` | `33357` | `ActorMagicCaster::StartReadyImpl` |

### Papyrus VM
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x140922BA0` | `+922BA0` | `53118` | `SkyrimVM::DispatchPostRenderCalls` |
| `0x1409251F0` | `+9251F0` | `53143` | `SkyrimVM::QueueRenderSafeCall` |
| `0x14092B720` | `+92B720` | `53206` | `SkyrimVM::Save` |
| `0x14092B800` | `+92B800` | `53207` | `SkyrimVM::LoadGame` |
| `0x14092C260` | `+92C260` | `53216` | `SkyrimVM::RegisterForAllGameEvents` |
| `0x14092E290` | `+92E290` | `53229` | `SkyrimVM::SaveGameImpl` |
| `0x14092F030` | `+92F030` | `53237` | `SkyrimVM::LoadGameImpl` |
| `0x141256F30` | `+1256F30` | `98044` | `BSScript__Internal__VirtualMachine::Update` |
| `0x1412575B0` | `+12575B0` | `98045` | `BSScript__Internal__VirtualMachine::UpdateTasklets` |
| `0x1412578D0` | `+12578D0` | `98050` | `BSScript__Internal__VirtualMachine::RegisterObjectType` |

### UI / Menus / Input
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x1405A5510` | `+5A5510` | `35383` | `BSInputDeviceManager::RegisterSink` |
| `0x140EBE630` | `+EBE630` | `79945` | `UI::ProcessMessages` |
| `0x140ECD850` | `+ECD850` | `80283` | `IMenu::ProcessMessage` |
| `0x140ECD8A0` | `+ECD8A0` | `80284` | `IMenu::AdvanceMovie` |

### Save / Load & DataHandler
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x140167220` | `+167220` | `13594` | `TESDataHandler::LoadForm` |
| `0x1401672A0` | `+1672A0` | `13595` | `TESDataHandler::GetFormName` |
| `0x140167400` | `+167400` | `13597` | `TESDataHandler::AddFormToDataHandler` |
| `0x140167B40` | `+167B40` | `13601` | `TESDataHandler::UpdateAutoCalcNPCs` |
| `0x14016AFE0` | `+16AFE0` | `13606` | `TESDataHandler::GetFormOfTypeAtIndex` |
| `0x14016E660` | `+16E660` | `13645` | `TESDataHandler::CompileFiles` |
| `0x1401713D0` | `+1713D0` | `13657` | `TESDataHandler::LoadScripts` |
| `0x1401726A0` | `+1726A0` | `13671` | `TESDataHandler::InitAllForms` |
| `0x140588F90` | `+588F90` | `34856` | `BGSSaveLoadManager::LoadMostRecentSaveGame` |
| `0x140589A60` | `+589A60` | `34862` | `BGSSaveLoadManager::UpdateQueuedTasks` |

### Camera & Controls
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x1402E42A0` | `+2E42A0` | `21342` | `PlayerCamera::GetVATSReturnsTo1stPerson` |
| `0x1404FA010` | `+4FA010` | `32384` | `ThirdPersonState::SetCameraHandle` |
| `0x140705250` | `+705250` | `41266` | `PlayerControls::ToggleAllowActivation` |
| `0x140705360` | `+705360` | `41270` | `PlayerControls::GetLerpGraphValue` |
| `0x140705960` | `+705960` | `41273` | `PlayerControls::SetupHeldStatesForForceRelease` |
| `0x140706D90` | `+706D90` | `41290` | `PlayerControls::ProcessRegistrationQueue` |
| `0x140847480` | `+847480` | `49795` | `FirstPersonState::Update` |
| `0x140847AE0` | `+847AE0` | `49796` | `FirstPersonState::GetCurrentRotation_140847AE0` |
| `0x140847C40` | `+847C40` | `49797` | `FirstPersonState::GetCurrentPosition_140847C40` |
| `0x140847ED0` | `+847ED0` | `49801` | `FirstPersonState::GetCameraPitchFromNode` |

### ExtraDataList
| VA | RVA | SE REL::ID | IDA Name |
|---|---|---:|---|
| `0x140107800` | `+107800` | `11440` | `ExtraDataList::RemoveAllCopyableExtra` |
| `0x140107950` | `+107950` | `11441` | `ExtraDataList::RemoveNonPersistentCellData` |
| `0x140107B40` | `+107B40` | `11442` | `ExtraDataList::AddExtraCopy` |
| `0x14010B740` | `+10B740` | `11450` | `ExtraDataList::InitItem` |
| `0x14010CC40` | `+10CC40` | `11452` | `ExtraDataList::HasWorn` |
| `0x14010CDA0` | `+10CDA0` | `11453` | `ExtraDataList::HasExtraOwnership` |
| `0x14010CF00` | `+10CF00` | `11454` | `ExtraDataList::SetAnimationGraphManager` |
| `0x14010D040` | `+10D040` | `11455` | `ExtraDataList::AddScriptedAnimDependentRefr` |
| `0x14010D190` | `+10D190` | `11456` | `ExtraDataList::SetStartingPositionPtr` |
| `0x14010D2C0` | `+10D2C0` | `11457` | `ExtraDataList::SetBipedPtr` |

## 8. Beyond CommonLibSSE-NG: Deeply Annotated Subsystems (384 Manual Comments)

Compared against CommonLibSSE-NG (`1,383` unique SE 1.5.97 `REL::ID`s bound), `SkyrimSE.exe.i64` carries **`77,982`**
named functions with an SE `REL::ID`: `1,054` overlap and **`76,928`** are NOT bound in CommonLibSSE-NG, plus **`384`**
rich non-boilerplate manual comments describing offsets, bitfields, and algorithms.

| Area | What is ready in `SkyrimSE.exe.i64` (beyond CommonLibSSE-NG) |
|---|---|
| **Movement & `ActorMover`** (~80+ heavily commented) | `MovementAgentPathFollowerStandard` (72 funcs, 17 commented, absent from CommonLib); `MovementControllerNPC` (14 commented: `RegisterMovementInterfaces` `0x1406ECFB0` ID `40682`, map at `+0x120 IMovementMessageInterface`, `+0x128 IMovementMotionDrivenControl`, `+0x130 IMovementSelectIdle`); `IMovementMotionDrivenControl::SelectTranslationController` (`0x1406EE020` ID `40692`, mode bytes `+0x1C4..+0x1CB`); `MovementAgentFactoryRegistry::GetSingleton` (`0x1406F2A40` ID `40810`), `MovementArbiterFactoryRegistry::GetSingleton` (`0x1406F2AE0` ID `40811`); translation-controller builders `DirectControl` (`0x1406F5E40` ID `40837`), `MotionDrivenDirectControl` (`0x1406F7F00` ID `40842`), `PlayerControls` (`0x1406F8670` ID `40845`); `MovementHandlerAgentDirectControl` (`0x1406FA6E0` ID `40901`); `ActorMover::SendFacingMovementStatePacket` (`0x1406E8020` ID `40586`); `ProcessLists::QueueMovementJobs` (`0x1406D5080` ID `40296`). |
| **Combat AI, Navmesh Search & Formulas** | Absent from CommonLib: `CombatMathUtilities`(84), `CombatAIFormulas`(57), `AStarSearch`(58), `NavMeshObstacleManager`(43). Expanded + commented: `CombatBehaviorTree`(+156), `CombatBehaviorStack`(+113), `CombatTargetLocationSearch` (9 commented: `Ctor` `0x1407AC9F0` ID `45702`, `RunSearch` `0x1407ACE70` ID `45704`), `CombatNavmeshSearch` (`PrepareTargetLocationRestrictions` `0x1407B0040` ID `45738`, `AppendCandidateRecord` `0x1407B05B0` ID `45744`, `Flank`/`FindTargetLocation`/`Retreat` policies). |
| **Actor / AIProcess Combat Hooks & `GamePlayFormulas`** | Extra named methods over CommonLib: `Actor`(+1,011), `AIProcess`(+711), `TESObjectREFR`(+496), `ExtraDataList`(+466), `PlayerCharacter`(+378). Ready hooks: `Actor::RagdollInstant` (`0x1405CED30` ID `36207`), `Actor::DoDamage` (`0x1405D6300` ID `36345`), `Actor::TakeRagdollFallDamage` (`0x1405D6490` ID `36346`), `Actor::ProcessDamageImpacts` (`0x1405F9D00` ID `36684`), `Actor::BlockHit` (`0x1405F9F80` ID `36698`), `Actor::Recoil` (`0x1405FA080` ID `36699`), `Actor::Stagger` (`0x1405FA1B0` ID `36700`), `Actor::GetDetectionState` (`0x1405FC740` ID `36741`). `GamePlayFormulas` (46 entries): `GetActorSpeed` (`0x1403BFD70` ID `25884`), `GetHavokMovementMult` (`0x1403BFDF0` ID `25885`), `GetActorWalkSpeed` (`0x1403BFE50` ID `25886`), `GetActorRunSpeed` (`0x1403BFEE0` ID `25887`), `CalcBarterCosts` (`0x1403C0150` ID `25892`), `CalculateEnchantmentCost` (`0x1403C01C0` ID `25893`), `GetRepairedCondition` (`0x1403C0200` ID `25894`). |
| **Conditions, Console & Papyrus C++ Bodies** | `GameFunc__handler`(710), `ConsoleFunc__handler`(434), `GameFunc__native`(385), `papyrus__Actor`(173), `papyrus__ObjectReference`(116), `papyrus__Game`(86). |
| **Havok Graphs, `BipedAnim`, FaceGen & `RaceSexMenu`** | `hkbStateMachine` (10 commented: `Activate` `0x140A163A0` ID `58679`, `Update` `0x140A166F0` ID `58680`); `hkbClipGenerator` (5 commented: `activate` `0x140A0BB80` ID `58602`, `update` `0x140A0C270` ID `58603`); `BGSGamebryoSequenceGeneratorHolderSingleton::PlaySequence` (`0x1404EA2D0` ID `32019`); `NiAVObject::GetBGEDBehaviorGraphPath` (`0x1404E71F0` ID `31959`); `BSAnimationGraphManager::ForEachAnimationGraph` graph-variable/sync-clip functors. `BipedAnim::RemoveAllParts` (`0x1401C61A0` ID `15494`, 42 slots under lock), `BipedAnim::AttachWeapon` (`0x1401C85D0` ID `15506`), `NiNode::AttachWeapon` (`0x1401CD350` ID `15569`), `Actor::QueueNiNodeUpdate` (`0x140693110` ID `39181`). `RaceSexMenu` (22 commented: `PostCreate` `0x1408AFF40` ID `51482`, `ProcessMessage` `0x1408B0200` ID `51483`); `TESNPC::SetSkinFromTint` (`0x140360480` ID `24206`), `TESNPC::ForEachHeadPart` (`0x140363CD0` ID `24226`), `TESNPC::BuildTintMaskList` (`0x140368660` ID `24271`), `BSFaceGenUtils::ApplyMasksToRenderTargets` (`0x1403DB420` ID `26454`). |
| **Terrain / LOD, Particles & Procedural Lightning** | `BGSTerrainManager__Update` (`0x1404B2960` ID `31017`); `BGSTerrainNode__ctor` (`0x1404B3CF0` ID `31046`, 10 commented, `sizeof==0x50`, `nodeState +0x40`); `BGSTerrainVisibilityData__LoadTVDT` (`0x1404B8CA0` ID `31163`); `TES__ComputeLoadedCellRect_HighDetailRange` (`0x140153A60` ID `13167`); `InitLODFadeOutMultTable` (`0x14015B240` ID `13267`, `BSFadeNode +0x153` nibble). `NiParticleSystem` (6 commented: `ComputeDistanceFadeAlpha` `0x140C79E80` ID `69718`, `LoadBinary` `0x140D02CF0` ID `72791`); `BSStripPSysData` (5 commented: `LoadBinary` `0x140D242F0` ID `73756`, `Func39` `0x140D24740` ID `73763`); `ProcLightning` (4 commented: `BuildTopology` `0x140D66EA0` ID `75416`, `ComputeVertices` `0x140D671D0` ID `75417`). |

To read a function's manual comment via `ida_py_eval`, check both non-repeatable and repeatable comments:
`ida_funcs.get_func_cmt(ida_funcs.get_func(ea), False) or ida_funcs.get_func_cmt(ida_funcs.get_func(ea), True)`.

## 9. Fast "Grab Before Reversing" Workflow

1. **Open once without re-analyzing:**
   `ida_idb_open({"input_path": "<SKYRIM_IDA_DB_DIR>\\SkyrimSE.exe.i64", "run_auto_analysis": false, "build_caches": false, "init_hexrays": true, "preferred_session_id": "skyrim"})`.
2. **Check if it is already named:**
   - By address: `ida_lookup_funcs({"queries": "0x1405B2FF0", "database": "skyrim"})`.
   - By bare class prefix (never `RE::`): `ida_list_funcs({"queries": "Actor::", "database": "skyrim"})`,
     `"papyrus__Actor"`, `"ConsoleFunc__handler"`.
3. **Reuse existing `RE::*` struct layouts instead of guessing offsets:**
   `ida_search_structs({"filter": "RE::PlayerCharacter", "database": "skyrim"})`, or inspect fields via `ida_py_eval`
   with `ida_typeinf.tinfo_t().get_named_type(ida_typeinf.get_idati(), "RE::Actor")`.
4. **Follow xrefs from verified `.data` singletons or vtables** (skip `0x1426...` ghost labels):
   `ida_xrefs_to({"addrs": "0x142F26EF8", "database": "skyrim"})` (`playerMaybe`).
5. **Translate SE 1.5.97 <-> AE 1.6.318 / 1.6.1170 offline** (no IDA startup):
   `python scripts\re\se2ae.py se-id 35578` or `python scripts\re\se2ae.py off 1.6.1170 645EA0`.
6. **Close cleanly** when read-only work finishes: `ida_idb_close({"database": "skyrim", "save": false})`.
