# skyrim-gateway — спецификация MCP-оркестратора

Статус: **основная архитектура реализована** в [`gateway/`](../../gateway/README.md) (5 бэкендов, Discovery, Unified Invocation, Permission System, Plan/Apply, Audit Log, Process-Tree lifecycle, Unified Knowledge Search); динамическая загрузка групп (`--lazy-tools`) и `strict`-режим доступны как opt-in; контейнерный драйвер, встроенный `setup/doctor/connect` и асинхронные `gateway_job` — в Roadmap.

## 1. Назначение и состав бэкендов

`skyrim-gateway` объединяет пять MCP-бэкендов с разными рантаймами и ограничениями доступа в единый пользовательский daemon:

| Бэкенд | Группа | Префикс | Особенность |
|---|---|---|---|
| `housecarl` | `records` | *(оригинальные имена `housecarl_*`)* | .NET 10; читает живой MO2 load order, пишет патчи в новые моды |
| `ghidra` | `re` | *(оригинальные имена)* | Python venv + JDK 25 + Ghidra 12.2; проект блокируется одним процессом (`max_concurrent: 1`, `call_timeout_s: 300`) |
| `ida` | `re` | `ida_` | Headless `idalib-mcp` (IDA Pro 9+); база `SkyrimSE.exe.i64` (`max_concurrent: 1`, `call_timeout_s: 300`) |
| `skylink` | `live` | *(оригинальные имена)* | .NET 10; pipe `\\.\pipe\SkyrimMCP`, один клиент за раз (`max_concurrent: 1`, `call_timeout_s: 60`) |
| `devbench` | `live` | `devbench_` | `devbench-bridge.exe` вне VFS; off-thread `/api/health`, live `tools/list_changed` (`call_timeout_s: 60`) |

## 2. Реализованная архитектура

```
AI-сессия A ──stdio──► skyrim-gateway (shim) ──┐
AI-сессия B ──stdio──► skyrim-gateway (shim) ──┤  \\.\pipe\skyrim-gateway-<user> (DACL: текущий пользователь)
                                               ▼  (или Unix domain socket 0700/0600 на non-Windows для тестов)
                                     skyrim-gateway daemon
                                       ├─ discovery:  gateway_discover + кэш схем (command_hash)
                                       ├─ dynamic:    --lazy-tools + gateway_enable/disable (per-session)
                                       ├─ router:     единый invokeTool() (прямые вызовы и gateway_call)
                                       ├─ policy:     классы прав, path guards, Plan/Apply, audit.jsonl
                                       ├─ knowledge:  gateway_knowledge (15 скиллов + 4 index.jsonl + TSV)
                                       └─ backends:   process trees (Job Objects / pgid), тайм-ауты, cooldown
```

### Ключевые инварианты

1. **Изоляция и минимальные привилегии:**
   - Named pipe защищён DACL только для текущего пользователя; имя pipe валидируется (`ValidateName`).
   - Имена бэкендов валидируются (`ValidateSpecs`), что исключает path traversal в кэше схем.
   - Уровни разрешений: `read`, `diagnostic`, `safe_write`, `dangerous`, `confirm`, `denied`. Неизвестные инструменты по умолчанию получают `dangerous`.
   - Защита путей (`policy/guard.go`) всегда активна даже в `permissive`: блокирует `..`, `ModOrganizer.ini`, `plugins.txt`, `modlist.txt`, `loadorder.txt`, `<SKYRIM_GAME_DIR>\Data` и существующие моды MO2 с `meta.ini` (если не включено `allow_in_place: true`).
2. **Plan / Apply (`policy/plan.go`):**
   - `gateway_plan` проверяет права и пути, канонизирует JSON-аргументы, считает SHA-256 и сохраняет одноразовый токен `plan_<hex>` (TTL по умолчанию 10 мин, лимит 256 ожидающих планов).
   - `gateway_apply {plan_id, confirm: true}` атомарно помечает план использованным и вызывает бэкенд с **замороженными** аргументами из плана. Конкурентный двойной вызов гарантирует ровно одно исполнение (`PLAN_ALREADY_USED` для остальных).
3. **Аудит (`policy/audit.go`):**
   - Append-only `%SKYRIM_TOOLS_HOME%\gateway\audit.jsonl` (права `0600`, ротация 10 МиБ).
   - Автоматическая редакция секретных ключей (`password`, `token`, `secret`, `api_key`, ...) и усечение строк > 512 символов.
   - Просмотр с фильтрацией: `gateway_audit`.
4. **Управление жизненным циклом (`backend/`):**
   - Windows Job Objects (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) / Unix process groups гарантируют уничтожение всего дерева дочерних процессов при остановке.
   - `Close()` / `Shutdown()` отменяют `runCtx` и `startCancel`, исключая зомби-процессы после остановки.
   - `MaxConcurrent: 1` сериализует обращения к `ghidra`, `ida` и `skylink`.
   - При срабатывании `call_timeout_s` на сериализованном бэкенде (или после 2 подряд таймаутов) бэкенд останавливается для чистого перезапуска.
   - 3 неожиданных падения в окне 60 с переводят бэкенд в `failed` с экспоненциальным cooldown (60–300 с, `retry_after_s`); `gateway_restart` сбрасывает счётчик.
5. **Кэш схем и детерминизм (`daemon/`):**
   - Атомарная запись (`os.CreateTemp` + `os.Rename`) в `%SKYRIM_TOOLS_HOME%\gateway\schemas\<backend>.json`.
   - Проверка `schema_version` и `command_hash` (SHA-256 от команды, префикса и `strip`).
   - Коллизии имён перестраиваются детерминированно в порядке `Specs` (`<backend>_<name>`, `_2`, ...).
   - Холодный старт не блокирует `Accept()` и `initialize`: ожидание быстрых бэкендов происходит только внутри `tools/list` middleware (ограничено 15 с).

## 3. Коды ошибок

| Код | Когда возвращается |
|---|---|
| `NOT_INSTALLED` | лаунчер сообщил об отсутствии бинарника или рантайма |
| `BACKEND_LOCKED` | проект/база заняты другим процессом (например, `LockException` Ghidra) |
| `BACKEND_FAILED` | ошибка старта, падение или cooldown после 3 сбоев (`retry_after_s`) |
| `BACKEND_START_TIMEOUT` | превышен `start_timeout_s` на handshake |
| `TIMEOUT` | превышен `call_timeout_s` |
| `GAME_NOT_RUNNING` | `skylink` / `devbench`: игра закрыта или мод выключен |
| `CANCELLED` | вызов/старт отменён или daemon завершается |
| `UNKNOWN_TOOL` | инструмент не найден ни в одном бэкенде |
| `CONFIRMATION_REQUIRED` | операция требует `gateway_plan` -> `gateway_apply {confirm: true}` |
| `POLICY_DENIED` | операция запрещена режимом (`readonly`), статической политикой (`denied`) или path guard |
| `INVALID_ARGS` | некорректные аргументы `gateway_call` / `gateway_plan` |
| `INVALID_PLAN` / `PLAN_NOT_FOUND` / `PLAN_EXPIRED` / `PLAN_ALREADY_USED` / `PLAN_MISMATCH` | ошибки токена Plan/Apply |

## 4. Конфигурация `policy.json` (опционально)

По умолчанию читается `%SKYRIM_TOOLS_HOME%\gateway\policy.json` (либо путь из `--policy FILE`):

```json
{
  "mode": "guarded",
  "lazy_tools": false,
  "allow_in_place": false,
  "allow_denied": false,
  "plan_ttl_seconds": 600,
  "protected_paths": [],
  "tool_overrides": {}
}
```

## 5. Статус этапов

| Этап | Статус | Что входит |
|---|---|---|
| P0. Надёжность и безопасность | **Реализовано** | 5 бэкендов, cross-platform IPC/spawn, Job Objects / pgid, `call_timeout_s`, `max_concurrent`, crash-loop cooldown, `command_hash` кэша, ротация логов, `go test -race` |
| P1. Архитектура оркестратора | **Реализовано** | `gateway_discover`, `gateway_call`, `policy.Classify` (все 5 бэкендов + action-aware DevBench) |
| P2. Контроль операций | **Реализовано** | `policy/guard.go`, `gateway_plan` / `gateway_apply` (single-use, SHA-256), `audit.jsonl` + `gateway_audit` |
| P3. AI-инфраструктура | **Реализовано (opt-in для lazy)** | `--lazy-tools` + `gateway_enable`/`gateway_disable`, `gateway_knowledge` + `scripts/agents/knowledge_search.py` |
| P4. Roadmap | **План** | Контейнерный драйвер Ghidra, асинхронные `gateway_job` для долгих анализов, встроенные Go-команды `setup`/`doctor`/`connect`, унифицированный `skills/index.jsonl` с межскилловыми алиасами |

## 6. Закрытые вопросы из предыдущей редакции

- **Имена фасада:** сохранены оригинальные имена `housecarl_*` / `decompile_function` / SkyLink (для совместимости со скиллами), префиксы `devbench_` и `ida_`, встроенные `gateway_*` через подчёркивание.
- **Где живёт фасад:** в этом репозитории (`gateway/`), прекомпилируемый релизный exe публикуется CI.
- **DevBench:** интегрирован как пятый бэкенд (`devbench_`, через `devbench-bridge.exe`).
- **Python:** остаётся для оффлайн-утилит в `scripts/` и vendored CodeHair; `gateway_knowledge` реализован на чистом Go.
