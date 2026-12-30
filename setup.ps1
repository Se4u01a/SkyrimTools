<#
.SYNOPSIS
    Установщик SkyrimTools: плагин Claude Code со скиллами и MCP-серверами для моддинга Skyrim SE.

.DESCRIPTION
    Что делает, по шагам (перед началом показывает план и ждёт Enter):
      1. .NET Runtime 10 (x64) — нужен houseCARL; ставится через winget, если его нет.
      skyrim-gateway — готовый EXE Windows x64 из релиза SkyrimTools, с проверкой SHA-256 и версии.
      2. houseCARL — MCP-сервер для load order / записей / Papyrus / Nexus. Скачивается релиз с GitHub
         (SHA-256 сверяется), в папку установки кладётся только сервер (скиллы уже есть в этом репо).
      2b. Компилятор Papyrus (.psc -> .pex) с открытым кодом, ~1 МБ, SHA-256 сверяется; -NoPapyrus — не ставить.
      2c. По желанию (-SkyLink): SkyLink AI — MCP-мост к запущенной игре. Сервер кладётся в папку установки,
          SKSE-плагин — в НОВУЮ папку мода MO2 "SkyLink AI" (включить её в MO2 нужно самому).
      2d. По желанию (-DevBench): DevBench (alandtse) — локальный MCP/REST-мост к запущенной игре (инспекция,
          консоль, Papyrus, Scaleform, память, профилирование). devbench-bridge.exe кладётся в папку установки
          (вне VFS MO2), SKSE-плагин и записи — в НОВУЮ папку мода MO2 "DevBench" (включить её в MO2 самому).
      3. По желанию (-Ghidra): рабочая папка для реверса — JDK 25, Ghidra 12.2, Python venv с pyghidra-mcp,
         типы CommonLibSSE (.gdt, Skyrim RE Toolkit), копия SkyrimSE.exe для анализа. Около 2 ГБ на диске.
      3b. По желанию (-Ida): headless IDA Pro MCP (idalib-mcp) в %LOCALAPPDATA%\SkyrimTools\ida-mcp\venv
          и активация idalib (требуется лицензионная IDA Pro 9+ с idalib).
      4. Пользовательские переменные окружения SKYRIM_* (их читают лаунчеры, скрипты и скиллы).
      5. Регистрация плагина в %USERPROFILE%\.claude\settings.json (до правки делается .bak).
    Повторный запуск безопасен: уже установленное пропускается, это же и обновление.

.PARAMETER Mo2Dir
    Папка экземпляра Mod Organizer 2, та, где лежит ModOrganizer.ini. Без параметра скрипт спросит.

.PARAMETER Ghidra
    Поставить набор для реверса (Ghidra + JDK + pyghidra-mcp). -NoGhidra — не ставить и не спрашивать.

.PARAMETER InstallDir
    Куда ставить тяжёлые части. По умолчанию %LOCALAPPDATA%\SkyrimTools. Если указан явно, ранее
    заданные свои пути (HOUSECARL_EXE, SKYRIM_RE_DIR) игнорируются и всё ставится сюда.

.PARAMETER HousecarlVersion
    Тег релиза houseCARL (по умолчанию v2.2.3) или latest.

.PARAMETER HousecarlFromSource
    Собрать houseCARL из исходников того же тега с фиксом относительного gamePath (нужен .NET SDK 10, ставится
    через winget). Включается сам, если в ModOrganizer.ini относительный gamePath (портативные сборки, gamePath=..\).

.PARAMETER NoPapyrus
    Не ставить компилятор Papyrus (scripts\papyrus\papyrusc.py тогда ищет PapyrusCompiler.exe из Creation Kit).

.PARAMETER SkyLink
    Поставить SkyLink AI (github.com/jarvann/SkryimMCM): чтение и изменение состояния ЗАПУЩЕННОЙ игры через
    SKSE-плагин и именованный канал. Без этого ключа не ставится и не спрашивается.

.PARAMETER DevBench
    Поставить DevBench (github.com/alandtse/devbench): локальный MCP/REST-мост к ЗАПУЩЕННОЙ игре и
    stdio-прокси devbench-bridge.exe. Без этого ключа не ставится и не спрашивается.

.PARAMETER DevBenchVersion
    Тег релиза DevBench (по умолчанию v1.43.0) или latest.

.PARAMETER Ida
    Настроить headless IDA Pro MCP (idalib-mcp, github.com/mrexodia/ida-pro-mcp) и активировать idalib.
    Требуется установленная лицензионная IDA Pro 9+.

.PARAMETER IdaDir
    Папка установки IDA Pro 9+ (содержит idalib.dll и idalib\python\py-activate-idalib.py).

.PARAMETER IdaDbDir
    Папка с заревершенной базой IDA (SkyrimSE.exe.i64 и REL_ID_Offset_data). По умолчанию <RE>\ida.

.PARAMETER Yes
    Не задавать вопросов: брать значения по умолчанию и не ждать подтверждения.

.PARAMETER FilesOnly
    Только скачать и разложить файлы: не трогать переменные окружения и settings.json (для проверки).

.PARAMETER Uninstall
    Убрать регистрацию плагина и переменные SKYRIM_*; папку установки удалить после вопроса.

.EXAMPLE
    .\setup.cmd
    .\setup.cmd -Mo2Dir "D:\Games\MyList\MO2" -Ghidra
    .\setup.cmd -Uninstall
#>
[CmdletBinding()]
param(
    [string]$Mo2Dir,
    [switch]$Ghidra,
    [switch]$NoGhidra,
    [string]$InstallDir,
    [string]$HousecarlVersion = 'v2.2.3',
    [switch]$HousecarlFromSource,
    [switch]$Yes,
    [switch]$FilesOnly,
    [switch]$NoPapyrus,
    [switch]$SkyLink,
    [switch]$DevBench,
    [string]$DevBenchVersion = 'v1.43.0',
    [switch]$Ida,
    [string]$IdaDir,
    [string]$IdaDbDir,
    [switch]$Uninstall
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$Repo = $PSScriptRoot
$MarketplaceName = 'skyrim-tools'
$PluginId = 'skyrim-tools@skyrim-tools'
$ClaudeDir = Join-Path $env:USERPROFILE '.claude'
$SettingsPath = Join-Path $ClaudeDir 'settings.json'
$EnvNames = 'SKYRIM_TOOLS_REPO', 'SKYRIM_TOOLS_HOME', 'SKYRIM_MO2_DIR', 'SKYRIM_GAME_DIR', 'SKYRIM_RE_DIR', 'SKYRIM_IDA_DIR', 'SKYRIM_IDA_DB_DIR'

# Проверенные версии: Ghidra 12.2 требует Java 25; pyghidra-mcp 0.3.0 проверен с ней.
$Pins = @{
    GhidraUrl = 'https://github.com/NationalSecurityAgency/ghidra/releases/download/Ghidra_12.2_build/ghidra_12.2_PUBLIC_20261016.zip'
    GhidraSha = '2c2cd776db3c1f6a097ba418922378ac3649cadd5e844a6f5f088ae628a7be67'
    JdkDir    = 'jdk-25.0.5.1+2'
    JdkUrl    = 'https://github.com/adoptium/temurin25-binaries/releases/download/jdk-25.0.5.1%2B2/OpenJDK25U-jdk_x64_windows_hotspot_25.0.5.1_2.zip'
    JdkSha    = '849d380ab0a64d9098e7d3a2de28beb73841c3b255c8284f019ccd8748c5eb5b'
    # Компилятор Papyrus с открытым кодом (MIT), github.com/russo-2025/papyrus-compiler; SHA-256 из digest релиза.
    PapyrusTag = '2026.03.15'
    PapyrusUrl = 'https://github.com/russo-2025/papyrus-compiler/releases/download/2026.03.15/papyrus-compiler-windows.zip'
    PapyrusSha = '67b44c77d00a5cda986bec6af5c228a56abe6ec1fadcb4cfea5c858e6941140e'
    # SkyLink AI (MIT для MCP, GPL-3.0-or-later для SKSE DLL), SHA-256 из digest релиза.
    SkyLinkTag = 'v1.7.0'
    SkyLinkUrl = 'https://github.com/jarvann/SkryimMCM/releases/download/v1.7.0/SkyLinkAI-v1.7.0.zip'
    SkyLinkSha = '46c0c773c53328b73bb694a51e58bc19ecf0bb9e6d1dfd9eb88c52d829cf718f'
    # Skyrim RE Toolkit GDT (MIT), github.com/ByteBard97/skyrim-re-toolkit, типы CommonLibSSE для Ghidra.
    GdtBaseUrl = 'https://github.com/ByteBard97/skyrim-re-toolkit/releases/download/gdt-2026-08-29'
    GdtSeFile  = 'CommonLibSSE_SE_b93280e.gdt'
    GdtSeSha   = 'a91554bd821c558389d1f2dd66d4359d0d3a7a04d2518d10c74d1c0161571c7c'
    GdtAeFile  = 'CommonLibSSE_AE_b93280e.gdt'
    GdtAeSha   = 'a2aaf7c92fffeccc323da7fb70938d474a9d3fdacab8046ce6f5bd9932ba16af'
    # houseCARL v2.2.3 SHA-256 (pinned in CI selftest.yml too).
    HousecarlV223Sha = '9ccf4c68843c0c025ff930911247438ea849eef5e33e34bda9dc2b7f2c0ad9a6'
    # ida-pro-mcp (MIT), github.com/mrexodia/ida-pro-mcp (idalib-mcp headless supervisor).
    IdaMcpTag    = 'v2.0.0'
    IdaMcpCommit = '127f4da7aaad8a5eceee98b28a82f7387d22cb4f'
}
$SkyLinkModName = 'SkyLink AI'
$SkyLinkMarker = 'SkyrimTools-installed.txt'
$DevBenchModName = 'DevBench'
$DevBenchMarker = 'SkyrimTools-installed.txt'

# ---------------------------------------------------------------- вывод и вопросы

function Say([string]$Text) { Write-Host $Text }
function Step([string]$Text) { Write-Host ''; Write-Host "== $Text" -ForegroundColor Cyan }
function Ok([string]$Text) { Write-Host "   OK  $Text" -ForegroundColor Green }
function Warn([string]$Text) { Write-Host "   !!  $Text" -ForegroundColor Yellow; $script:Warnings += $Text }
function Cleanup-Temp {
    if ($script:Temp -and (Test-Path -LiteralPath $script:Temp)) {
        Remove-Item -LiteralPath $script:Temp -Recurse -Force -ErrorAction SilentlyContinue
    }
}
function Fail([string]$Text) { Cleanup-Temp; Write-Host ''; Write-Host "ОШИБКА: $Text" -ForegroundColor Red; exit 1 }
$script:Warnings = @()

function Ask([string]$Question, [string]$Default) {
    if ($Yes) { return $Default }
    $hint = if ($Default) { " [$Default]" } else { '' }
    $answer = Read-Host "$Question$hint"
    if ([string]::IsNullOrWhiteSpace($answer)) { return $Default }
    return $answer.Trim().Trim('"').Trim("'")
}

function AskYesNo([string]$Question, [bool]$Default) {
    if ($Yes) { return $Default }
    $hint = if ($Default) { '[Д/н]' } else { '[д/Н]' }
    while ($true) {
        $answer = (Read-Host "$Question $hint").Trim().ToLower()
        if ($answer -eq '') { return $Default }
        if ($answer -in 'y', 'yes', 'д', 'да') { return $true }
        if ($answer -in 'n', 'no', 'н', 'нет') { return $false }
    }
}

# Внешние программы: в PowerShell 5.1 вывод в stderr при ErrorActionPreference=Stop превращается в исключение.
function Invoke-Native([scriptblock]$Block) {
    $old = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try { & $Block } finally { $ErrorActionPreference = $old }
}

function Get-UserEnv([string]$Name) { [Environment]::GetEnvironmentVariable($Name, 'User') }

function Set-UserEnv([string]$Name, [string]$Value) {
    if ((Get-UserEnv $Name) -ne $Value) { [Environment]::SetEnvironmentVariable($Name, $Value, 'User') }
    Set-Item "env:$Name" $Value
}

# ---------------------------------------------------------------- загрузка

$script:Temp = $null
function Get-TempDir {
    if (-not $script:Temp) {
        $script:Temp = Join-Path $env:TEMP ('skyrimtools-setup-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
        New-Item -ItemType Directory -Force $script:Temp | Out-Null
    }
    $script:Temp
}

function Get-File([string]$Url, [string]$Sha256, [string]$What, [switch]$NoHash) {
    $dir = Join-Path (Get-TempDir) ([guid]::NewGuid().ToString('N').Substring(0, 8))
    New-Item -ItemType Directory -Force $dir | Out-Null
    $safeName = [IO.Path]::GetFileName(([Uri]$Url).LocalPath)
    if (-not $safeName -or $safeName -match '[\\/:*?"<>|]|\.\.') { $safeName = 'download.bin' }
    $file = Join-Path $dir $safeName
    Say "   скачиваю $What ..."
    Invoke-Native { & curl.exe -L --fail --retry 3 --connect-timeout 30 --max-time 600 --silent --show-error -o $file $Url }
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $file)) { Fail "не удалось скачать $Url" }
    if ($Sha256) {
        $got = (Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash.ToLower()
        if ($got -ne $Sha256.ToLower()) {
            Remove-Item -LiteralPath $file -Force
            Fail "контрольная сумма $What не совпала (ожидалось $Sha256, получено $got). Файл удалён."
        }
        Ok "$What скачан, SHA-256 совпал"
    }
    elseif ($NoHash) { Ok "$What скачан" }
    else { Warn "у $What нет опубликованной контрольной суммы, проверить нечем" }
    $file
}

function Expand-Zip([string]$Zip, [string]$Dest) {
    New-Item -ItemType Directory -Force $Dest | Out-Null
    Invoke-Native { & tar.exe -xf $Zip -C $Dest }
    if ($LASTEXITCODE -ne 0) { Fail "не удалось распаковать $Zip" }
}

function Expand-Archive7z([string]$Archive, [string]$Dest) {
    New-Item -ItemType Directory -Force $Dest | Out-Null
    Invoke-Native { & tar.exe -xf $Archive -C $Dest 2>$null }
    if ($LASTEXITCODE -eq 0) { return }
    $sevenZip = $null
    $cmd = Get-Command 7z -ErrorAction SilentlyContinue
    if ($cmd) { $sevenZip = $cmd.Source }
    if (-not $sevenZip) {
        foreach ($base in @($env:ProgramFiles, ${env:ProgramFiles(x86)})) {
            if ($base) {
                $cand = Join-Path $base '7-Zip\7z.exe'
                if (Test-Path -LiteralPath $cand -PathType Leaf) { $sevenZip = $cand; break }
            }
        }
    }
    if ($sevenZip) {
        Invoke-Native { & $sevenZip x -y "-o$Dest" $Archive | Out-Null }
        if ($LASTEXITCODE -eq 0) { return }
    }
    Fail "не удалось распаковать $Archive (tar.exe не поддержал .7z, 7z.exe не найден). Поставь 7-Zip и повтори setup.cmd -DevBench."
}

function Ensure-DirLiteral([string]$Path) {
    [void][IO.Directory]::CreateDirectory($Path)
}

function Copy-TreeLiteral([string]$Source, [string]$Dest) {
    Ensure-DirLiteral $Dest
    foreach ($entry in [IO.Directory]::EnumerateFileSystemEntries($Source)) {
        $name = [IO.Path]::GetFileName($entry)
        $target = [IO.Path]::Combine($Dest, $name)
        if ([IO.Directory]::Exists($entry)) { Copy-TreeLiteral $entry $target }
        else { [IO.File]::Copy($entry, $target, $true) }
    }
}

function Stop-GatewayForUpdate([string]$Gateway) {
    if (-not (Test-Path -LiteralPath $Gateway -PathType Leaf)) { return }
    $raw = Invoke-Native { & $Gateway status 2>$null }
    if ($LASTEXITCODE -ne 0) { return }
    try { $status = ($raw -join "`n") | ConvertFrom-Json } catch { Warn 'не удалось разобрать вывод skyrim-gateway status'; return }
    # В sessions учитывается и эта диагностическая сессия.
    if ($status.sessions -gt 1) { Fail 'skyrim-gateway используется. Закрой все MCP-клиенты и запусти setup ещё раз.' }
    $daemon = Get-Process -Id $status.pid -ErrorAction SilentlyContinue
    if (-not $daemon) { return }
    Invoke-Native { & $Gateway stop } | Out-Null
    if ($LASTEXITCODE -ne 0 -or -not $daemon.WaitForExit(15000)) {
        Fail 'не удалось остановить skyrim-gateway. Запусти scripts\run_gateway.cmd stop и повтори setup.'
    }
}

function Install-Gateway([string]$Gateway, [string]$Tag) {
    if (Test-Path -LiteralPath $Gateway -PathType Leaf) {
        $installed = Invoke-Native { & $Gateway version 2>$null }
        if ($LASTEXITCODE -eq 0 -and $installed -eq "skyrim-gateway $Tag") {
            Ok "skyrim-gateway $Tag уже установлен"
            return
        }
    }
    $repoUrl = 'https://api.github.com/repos/Se4u01a/SkyrimTools'
    try { $release = Invoke-RestMethod -Uri "$repoUrl/releases/tags/$Tag" -TimeoutSec 60 -Headers @{ 'User-Agent' = 'SkyrimTools-setup' } }
    catch {
        if ($_.Exception.Response.StatusCode -eq 404) {
            Warn "релиз SkyrimTools $Tag ещё не опубликован. При необходимости собери шлюз по gateway/README.md."
            return
        }
        Fail "не удалось получить релиз SkyrimTools $Tag : $($_.Exception.Message)"
    }
    $name = "skyrim-gateway-$Tag-windows-amd64.exe"
    $asset = $release.assets | Where-Object name -eq $name | Select-Object -First 1
    if (-not $asset -or $asset.digest -notmatch '^sha256:[0-9a-f]{64}$') {
        Fail "в релизе SkyrimTools $Tag отсутствует $name с SHA-256"
    }
    $url = "https://github.com/Se4u01a/SkyrimTools/releases/download/$Tag/$name"
    $download = Get-File $url $asset.digest.Substring(7) "skyrim-gateway $Tag"
    $version = Invoke-Native { & $download version }
    if ($LASTEXITCODE -ne 0 -or $version -ne "skyrim-gateway $Tag") { Fail "версия скачанного шлюза не совпадает с $Tag" }

    New-Item -ItemType Directory -Force (Split-Path -Parent $Gateway) | Out-Null
    $stage = "$Gateway.$([guid]::NewGuid().ToString('N')).tmp"
    $backup = "$stage.bak"
    try {
        Copy-Item -LiteralPath $download -Destination $stage
        Stop-GatewayForUpdate $Gateway
        if (Test-Path -LiteralPath $Gateway) { [IO.File]::Replace($stage, $Gateway, $backup) }
        else { [IO.File]::Move($stage, $Gateway) }
    }
    finally {
        if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Force }
    }
    if (Test-Path -LiteralPath $backup) { Remove-Item -LiteralPath $backup -Force }
    Ok "skyrim-gateway $Tag -> $Gateway"
}

# ---------------------------------------------------------------- поиск MO2 и игры

function Read-Mo2Value([string]$Mo2, [string]$Key) {
    $ini = Join-Path $Mo2 'ModOrganizer.ini'
    $line = Get-Content -LiteralPath $ini -Encoding UTF8 | Where-Object { $_ -match "^$Key\s*=" } | Select-Object -First 1
    if (-not $line) { return $null }
    $value = ($line -replace "^$Key\s*=\s*", '').Trim()
    if ($value -match '^@ByteArray\((.*)\)$') { $value = $Matches[1] }
    $value = $value.Replace('\\', '\').Trim('"')
    if ($value) { $value } else { $null }
}

# Портативные сборки пишут gamePath=..\ — релиз houseCARL 2.2.3 не разрешает такой путь от папки MO2.
function Test-Mo2Relative([string]$Mo2) {
    foreach ($key in 'gamePath', 'base_directory') {
        $v = Read-Mo2Value $Mo2 $key
        if ($v -and -not [IO.Path]::IsPathRooted($v)) { return $true }
    }
    $false
}

# Папка модов экземпляра: mod_directory из ModOrganizer.ini (может содержать %BASE_DIR%), иначе <base>\mods.
function Get-Mo2ModsDir([string]$Mo2) {
    $base = Read-Mo2Value $Mo2 'base_directory'
    if (-not $base) { $base = $Mo2 }
    elseif (-not [IO.Path]::IsPathRooted($base)) { $base = Join-Path $Mo2 $base }
    $mods = Read-Mo2Value $Mo2 'mod_directory'
    if ($mods) { $mods = $mods.Replace('%BASE_DIR%', $base) } else { $mods = Join-Path $base 'mods' }
    if (-not [IO.Path]::IsPathRooted($mods)) { $mods = Join-Path $Mo2 $mods }
    [IO.Path]::GetFullPath($mods)
}

function Read-GamePath([string]$Mo2) {
    $value = Read-Mo2Value $Mo2 'gamePath'
    if (-not $value) { return $null }
    if (-not [IO.Path]::IsPathRooted($value)) { $value = Join-Path $Mo2 $value }
    try { (Resolve-Path -LiteralPath $value).Path } catch { $null }
}

function Find-GameDir([string]$Mo2) {
    $candidates = @()
    if ($Mo2) { $candidates += Read-GamePath $Mo2 }
    foreach ($key in 'HKLM:\SOFTWARE\WOW6432Node\Bethesda Softworks\Skyrim Special Edition',
                     'HKLM:\SOFTWARE\Bethesda Softworks\Skyrim Special Edition') {
        try { $candidates += (Get-ItemProperty -LiteralPath $key -Name 'installed path').'installed path' } catch { }
    }
    foreach ($c in $candidates) {
        if ($c -and (Test-Path -LiteralPath (Join-Path $c 'SkyrimSE.exe'))) { return $c.TrimEnd('\') }
    }
    $null
}

function Test-IdaDir([string]$Dir) {
    if (-not $Dir -or -not (Test-Path -LiteralPath $Dir -PathType Container)) { return $false }
    (Test-Path -LiteralPath (Join-Path $Dir 'idalib.dll') -PathType Leaf) -and
    (Test-Path -LiteralPath (Join-Path $Dir 'idalib\python\py-activate-idalib.py') -PathType Leaf)
}

function Find-IdaDir([string]$Explicit) {
    $candidates = @()
    if ($Explicit) { $candidates += $Explicit }
    $saved = Get-UserEnv 'SKYRIM_IDA_DIR'
    if ($saved) { $candidates += $saved }
    if ($env:IDADIR) { $candidates += $env:IDADIR }
    $idaUsr = if ($env:IDAUSR) { $env:IDAUSR } else { Join-Path $env:APPDATA 'Hex-Rays\IDA Pro' }
    $idaCfg = Join-Path $idaUsr 'ida-config.json'
    if (Test-Path -LiteralPath $idaCfg -PathType Leaf) {
        try {
            $cfg = [IO.File]::ReadAllText($idaCfg) | ConvertFrom-Json
            if ($cfg.Paths -and $cfg.Paths.'ida-install-dir') { $candidates += [string]$cfg.Paths.'ida-install-dir' }
        }
        catch { }
    }
    foreach ($root in @($env:ProgramFiles, ${env:ProgramFiles(x86)})) {
        if ($root -and (Test-Path -LiteralPath $root)) {
            foreach ($pat in 'IDA Professional 9*', 'IDA Pro 9*') {
                Get-ChildItem -LiteralPath $root -Directory -Filter $pat -ErrorAction SilentlyContinue |
                    Sort-Object Name -Descending |
                    ForEach-Object { $candidates += $_.FullName }
            }
        }
    }
    foreach ($c in $candidates) {
        if (Test-IdaDir $c) { return (Resolve-Path -LiteralPath $c).Path.TrimEnd('\') }
    }
    $null
}

# ---------------------------------------------------------------- .NET и Python

function Test-DotNet10 {
    foreach ($root in "$env:ProgramFiles\dotnet", "$env:USERPROFILE\.dotnet") {
        $shared = Join-Path $root 'shared\Microsoft.NETCore.App'
        if ((Test-Path -LiteralPath $shared) -and (Get-ChildItem -LiteralPath $shared -Directory -Filter '10.*' -ErrorAction SilentlyContinue)) { return $true }
    }
    $false
}

function Get-Dotnet {
    $exe = Join-Path $env:ProgramFiles 'dotnet\dotnet.exe'
    if (Test-Path -LiteralPath $exe) { return $exe }
    $cmd = Get-Command dotnet.exe -ErrorAction SilentlyContinue
    if ($cmd) { $cmd.Source } else { $null }
}

# houseCARL собирается SDK 10.0.400+ (его global.json).
function Test-DotNetSdk10 {
    $dotnet = Get-Dotnet
    if (-not $dotnet) { return $false }
    $sdks = Invoke-Native { & $dotnet --list-sdks 2>$null }
    foreach ($s in @($sdks)) { if ("$s" -match '^10\.0\.(\d+)' -and [int]$Matches[1] -ge 400) { return $true } }
    $false
}

# Сборка houseCARL из исходников тега + фикс относительного gamePath (тот же порядок, что в их scripts\build-plugin.ps1:
# генератор corpus.json, publish сервера, corpus рядом с exe). Возвращает корень исходников; сервер в out\server.
function Build-HousecarlFromSource([string]$Tag) {
    if (-not (Test-DotNetSdk10)) {
        if (Test-Winget) {
            Say '   нужен .NET SDK 10 для сборки, ставлю через winget ...'
            Invoke-Native { & winget.exe install --id Microsoft.DotNet.SDK.10 -e --architecture x64 --accept-package-agreements --accept-source-agreements --silent }
        }
        if (-not (Test-DotNetSdk10)) { Fail '.NET SDK 10.0.400+ не установлен: https://dotnet.microsoft.com/download/dotnet/10.0 (SDK, x64)' }
    }
    $dotnet = Get-Dotnet
    try { $commit = (Invoke-RestMethod -Uri "https://api.github.com/repos/Avick3110/houseCARL/commits/$Tag" -Headers @{ 'User-Agent' = 'SkyrimTools-setup' }).sha }
    catch { Fail "не получилось узнать коммит тега houseCARL $Tag : $($_.Exception.Message)" }
    $zip = Get-File "https://github.com/Avick3110/houseCARL/archive/$commit.zip" $null "исходники houseCARL $Tag (коммит $($commit.Substring(0, 8)))" -NoHash
    $unpacked = Join-Path (Split-Path $zip) 'src'
    Expand-Zip $zip $unpacked
    $root = (Get-ChildItem -LiteralPath $unpacked -Directory | Select-Object -First 1).FullName

    $file = Join-Path $root 'src\housecarl-core\Mo2Instance.cs'
    $text = [IO.File]::ReadAllText($file)
    $gameLine = 'var gamePath = CleanValue(FindValue(lines, "gamePath"));'
    $oldBase = 'var baseDir  = CleanValue(FindValue(lines, "base_directory"));'
    $newBase = 'var basePath = baseSet ? CleanValue(baseRaw) ?? "" : instanceDir;'
    if ($text.Contains('Anchored(')) { Ok 'фикс относительного gamePath уже есть в исходниках' }
    elseif ($text.Contains($gameLine) -and ($text.Contains($oldBase) -or $text.Contains($newBase))) {
        $text = $text.Replace($gameLine, 'var gamePath = Anchored(instanceDir, CleanValue(FindValue(lines, "gamePath")));')
        $text = $text.Replace($oldBase, 'var baseDir  = Anchored(instanceDir, CleanValue(FindValue(lines, "base_directory")));')
        $text = $text.Replace($newBase, 'var basePath = baseSet ? Anchored(instanceDir, CleanValue(baseRaw)) ?? "" : instanceDir;')
        $end = $text.LastIndexOf('}')
        $method = "`n    // SkyrimTools setup: MO2 resolves a relative gamePath / base_directory (portable lists: ..\) against the instance folder.`n" +
                  "    static string? Anchored(string instanceDir, string? path)`n" +
                  "        => string.IsNullOrWhiteSpace(path) ? path : Path.GetFullPath(Path.Combine(instanceDir, path));`n"
        $text = $text.Substring(0, $end) + $method + $text.Substring($end)
        [IO.File]::WriteAllText($file, $text, (New-Object Text.UTF8Encoding $false))
        Ok 'фикс относительного gamePath наложен'
    }
    else { Warn 'исходники houseCARL изменились, фикс gamePath не наложен — собираю как есть' }

    $env:DOTNET_CLI_TELEMETRY_OPTOUT = '1'; $env:DOTNET_NOLOGO = '1'
    $log = Join-Path (Split-Path $zip) 'build.log'
    $out = Join-Path $root 'out\server'
    $version = $Tag.TrimStart('v')
    Push-Location -LiteralPath $root
    try {
        Say '   собираю houseCARL (генератор схем + сервер, около минуты) ...'
        Invoke-Native { & $dotnet run --project 'src\housecarl-generator' -c Release -- (Join-Path $root 'generated') (Join-Path $root '_ref') > $log 2>&1 }
        if ($LASTEXITCODE -ne 0) { Get-Content -LiteralPath $log -Tail 30 | ForEach-Object { Say "      $_" }; Fail "генератор houseCARL упал, лог: $log" }
        Invoke-Native { & $dotnet publish 'src\housecarl-mcp' -c Release -r win-x64 --self-contained false "-p:Version=$version" -o $out >> $log 2>&1 }
        if ($LASTEXITCODE -ne 0) { Get-Content -LiteralPath $log -Tail 30 | ForEach-Object { Say "      $_" }; Fail "сборка houseCARL упала, лог: $log" }
    }
    finally { Pop-Location }
    Get-ChildItem -LiteralPath $out -Filter 'appsettings*.json' | Remove-Item -Force
    Copy-Item -LiteralPath (Join-Path $root 'generated\corpus.json') -Destination $out -Force
    if (-not (Test-Path -LiteralPath (Join-Path $out 'housecarl-mcp.exe'))) { Fail 'после сборки нет housecarl-mcp.exe' }
    Ok "houseCARL $Tag собран из исходников"
    $root
}

function Test-Winget { [bool](Get-Command winget.exe -ErrorAction SilentlyContinue) }

function Find-Python {
    $candidates = @(
        @{ Exe = 'py'; Args = @('-3.13') }, @{ Exe = 'py'; Args = @('-3.12') }, @{ Exe = 'py'; Args = @('-3.11') },
        @{ Exe = "$env:LOCALAPPDATA\Programs\Python\Python313\python.exe"; Args = @() },
        @{ Exe = "$env:LOCALAPPDATA\Programs\Python\Python312\python.exe"; Args = @() },
        @{ Exe = 'python'; Args = @() }, @{ Exe = 'python3'; Args = @() }
    )
    foreach ($c in $candidates) {
        if (-not (Get-Command $c.Exe -ErrorAction SilentlyContinue)) { continue }
        $exe = $c.Exe; $a = $c.Args
        $v = Invoke-Native { & $exe @a -c "import sys;print('%d.%d' % sys.version_info[:2])" 2>$null }
        # 3.10-3.13: под 3.14 у части зависимостей pyghidra-mcp (onnxruntime, chromadb) может не быть сборок.
        if ($LASTEXITCODE -eq 0 -and "$v" -match '^3\.(\d+)$' -and [int]$Matches[1] -ge 10 -and [int]$Matches[1] -le 13) {
            return @{ Exe = $exe; Args = $a; Version = "$v" }
        }
    }
    $null
}

# ---------------------------------------------------------------- settings.json

function Read-Settings {
    if (-not (Test-Path -LiteralPath $SettingsPath)) { return [pscustomobject]@{} }
    $raw = [IO.File]::ReadAllText($SettingsPath)
    if ([string]::IsNullOrWhiteSpace($raw)) { return [pscustomobject]@{} }
    try { $raw | ConvertFrom-Json } catch { $null }
}

function Write-Settings($Settings) {
    New-Item -ItemType Directory -Force $ClaudeDir | Out-Null
    if (Test-Path -LiteralPath $SettingsPath) { Copy-Item -LiteralPath $SettingsPath -Destination "$SettingsPath.skyrimtools.bak" -Force }
    $json = $Settings | ConvertTo-Json -Depth 64
    $stage = "$SettingsPath.$([guid]::NewGuid().ToString('N')).tmp"
    [IO.File]::WriteAllText($stage, $json, (New-Object Text.UTF8Encoding $false))
    if (Test-Path -LiteralPath $SettingsPath) { [IO.File]::Replace($stage, $SettingsPath, "$SettingsPath.skyrimtools.bak") }
    else { [IO.File]::Move($stage, $SettingsPath) }
}

function Set-Prop($Object, [string]$Name, $Value) {
    $Object | Add-Member -NotePropertyName $Name -NotePropertyValue $Value -Force
}

function Get-OrAddObject($Object, [string]$Name) {
    if (-not ($Object.PSObject.Properties.Name -contains $Name) -or -not ($Object.$Name -is [pscustomobject])) {
        Set-Prop $Object $Name ([pscustomobject]@{})
    }
    $Object.$Name
}

function Register-Plugin {
    $s = Read-Settings
    if ($null -eq $s) {
        Warn "$SettingsPath не читается как JSON — не трогаю. Подключи плагин руками (см. INSTALL.md)."
        return
    }
    $markets = Get-OrAddObject $s 'extraKnownMarketplaces'
    $plugins = Get-OrAddObject $s 'enabledPlugins'
    $current = $markets.$MarketplaceName
    $same = $current -and $current.source -and $current.source.source -eq 'directory' -and
            $current.source.path -eq $Repo -and $plugins.$PluginId -eq $true
    if ($same) { Ok "плагин уже зарегистрирован в $SettingsPath"; return }
    Set-Prop $markets $MarketplaceName ([pscustomobject]@{ source = [pscustomobject]@{ source = 'directory'; path = $Repo } })
    Set-Prop $plugins $PluginId $true
    Write-Settings $s
    Ok "плагин $PluginId зарегистрирован в $SettingsPath (старая версия: settings.json.skyrimtools.bak)"
}

function Unregister-Plugin {
    $s = Read-Settings
    if ($null -eq $s) { Warn "$SettingsPath не читается как JSON — убери $PluginId руками"; return }
    $changed = $false
    foreach ($pair in @(@('extraKnownMarketplaces', $MarketplaceName), @('enabledPlugins', $PluginId))) {
        $obj = $s.($pair[0])
        if ($obj -is [pscustomobject] -and ($obj.PSObject.Properties.Name -contains $pair[1])) {
            $obj.PSObject.Properties.Remove($pair[1]); $changed = $true
        }
    }
    if ($changed) { Write-Settings $s; Ok "плагин убран из $SettingsPath" } else { Ok 'плагин не был зарегистрирован' }
}

# ---------------------------------------------------------------- проверки конфликтов

function Test-Conflicts {
    $claudeJson = Join-Path $env:USERPROFILE '.claude.json'
    if (Test-Path -LiteralPath $claudeJson) {
        try {
            $cj = [IO.File]::ReadAllText($claudeJson) | ConvertFrom-Json
            if ($cj.mcpServers -and ($cj.mcpServers.PSObject.Properties.Name -contains 'housecarl')) {
                Warn ('houseCARL уже зарегистрирован в ~/.claude.json своим установщиком: будет два одинаковых сервера. ' +
                      'Убери его: houseCARL-Setup.exe --uninstall --claude (скиллы в этом плагине те же).')
            }
        }
        catch {
            if ([IO.File]::ReadAllText($claudeJson) -match '"housecarl"\s*:\s*\{\s*"type"\s*:\s*"stdio"') {
                Warn 'похоже, houseCARL уже зарегистрирован в ~/.claude.json: проверь, что сервер не запускается дважды.'
            }
        }
    }
    if (Test-Path -LiteralPath (Join-Path $ClaudeDir 'skills\housecarl')) {
        Warn '~/.claude/skills/housecarl уже есть (родной установщик houseCARL): скиллы задублируются. Удали через houseCARL-Setup.exe --uninstall --claude.'
    }
    $s = Read-Settings
    if ($s -and $s.enabledPlugins) {
        foreach ($p in $s.enabledPlugins.PSObject.Properties) {
            if ($p.Name -like 'housecarl@*' -and $p.Value -eq $true) {
                Warn "включён и отдельный плагин $($p.Name): houseCARL запустится дважды. Выключи его в /plugin."
            }
        }
    }
}

function Test-ClaudeCode {
    $found = (Get-Command claude -ErrorAction SilentlyContinue) -or
             (Test-Path -LiteralPath "$env:USERPROFILE\.local\bin\claude.exe") -or
             (Test-Path -LiteralPath "$env:LOCALAPPDATA\AnthropicClaude") -or (Test-Path -LiteralPath $ClaudeDir)
    if (-not $found) {
        Warn 'Claude Code не найден. Поставь его (https://claude.com/claude-code: CLI или приложение Claude Desktop) и запусти setup ещё раз.'
    }
}

# ================================================================ удаление

if ($Uninstall) {
    Step 'Удаление SkyrimTools'
    Unregister-Plugin
    $home_ = Get-UserEnv 'SKYRIM_TOOLS_HOME'
    $mo2_ = Get-UserEnv 'SKYRIM_MO2_DIR'
    if ($mo2_ -and (Test-Path -LiteralPath (Join-Path $mo2_ 'ModOrganizer.ini'))) {
        $slMod = Join-Path (Get-Mo2ModsDir $mo2_) $SkyLinkModName
        if (Test-Path -LiteralPath (Join-Path $slMod $SkyLinkMarker)) {
            if (AskYesNo "Удалить мод '$slMod', который поставил setup -SkyLink?" $false) {
                Remove-Item -LiteralPath $slMod -Recurse -Force; Ok "$slMod удалена"
            }
            else { Say "   мод оставлен: $slMod" }
        }
        $dbMod = Join-Path (Get-Mo2ModsDir $mo2_) $DevBenchModName
        if (Test-Path -LiteralPath (Join-Path $dbMod $DevBenchMarker)) {
            if (AskYesNo "Удалить мод '$dbMod', который поставил setup -DevBench?" $false) {
                Remove-Item -LiteralPath $dbMod -Recurse -Force; Ok "$dbMod удалена"
            }
            else { Say "   мод оставлен: $dbMod" }
        }
    }
    $removeHome = $false
    if ($home_ -and (Test-Path -LiteralPath $home_)) {
        $removeHome = AskYesNo "Удалить папку установки $home_ (шлюз, houseCARL, Ghidra, проекты Ghidra)?" $false
        if ($removeHome) {
            Stop-GatewayForUpdate (Join-Path $home_ 'gateway\skyrim-gateway.exe')
        }
    }
    foreach ($n in $EnvNames) { if (Get-UserEnv $n) { [Environment]::SetEnvironmentVariable($n, $null, 'User'); Ok "переменная $n удалена" } }
    if ($removeHome) {
        Remove-Item -LiteralPath $home_ -Recurse -Force; Ok "$home_ удалена"
    }
    elseif ($home_ -and (Test-Path -LiteralPath $home_)) { Say "   папка оставлена: $home_" }
    Say ''
    Say 'Готово. Перезапусти Claude Code. Папку с репозиторием удали сам, если она больше не нужна.'
    exit 0
}

# ================================================================ сбор параметров

Write-Host 'SkyrimTools — установка' -ForegroundColor Cyan
Say "Репозиторий: $Repo"

if ([Environment]::Is64BitOperatingSystem -eq $false) { Fail 'нужна 64-битная Windows' }
if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { Warn 'ARM64: houseCARL и Ghidra x64 работают через эмуляцию; .NET ставь именно x64' }
foreach ($tool in 'curl.exe', 'tar.exe') {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) { Fail "нет $tool (нужна Windows 10 1803 или новее)" }
}
if (-not (Test-Path -LiteralPath (Join-Path $Repo '.claude-plugin\plugin.json'))) { Fail "setup.ps1 должен лежать в корне репозитория SkyrimTools ($Repo)" }

$explicitInstallDir = [bool]$InstallDir
if (-not $InstallDir) { $InstallDir = Get-UserEnv 'SKYRIM_TOOLS_HOME' }
if (-not $InstallDir) { $InstallDir = Join-Path $env:LOCALAPPDATA 'SkyrimTools' }
$InstallDir = [IO.Path]::GetFullPath($InstallDir)

# Свои пути, заданные раньше (например, собранный из исходников houseCARL), уважаются, если -InstallDir не указан явно.
$customHousecarl = if (-not $explicitInstallDir) { Get-UserEnv 'HOUSECARL_EXE' } else { $null }
if ($customHousecarl -and -not (Test-Path -LiteralPath $customHousecarl)) { $customHousecarl = $null }
$savedRe = if (-not $explicitInstallDir) { Get-UserEnv 'SKYRIM_RE_DIR' } else { $null }
$repoRe = Join-Path $Repo 're'
$ReDir = if ($savedRe -and (Test-Path -LiteralPath $savedRe)) { $savedRe }
         elseif (-not $explicitInstallDir -and (Test-Path -LiteralPath $repoRe)) { $repoRe }
         elseif ($savedRe) { $savedRe }
         else { Join-Path $InstallDir 're' }

# MO2
if (-not $Mo2Dir) { $Mo2Dir = Get-UserEnv 'SKYRIM_MO2_DIR' }
if (-not $Yes -or -not $Mo2Dir) {
    while ($true) {
        $answer = Ask 'Папка Mod Organizer 2, где лежит ModOrganizer.ini (Enter — пропустить, houseCARL спросит сам)' $Mo2Dir
        if (-not $answer) { $Mo2Dir = $null; break }
        if (Test-Path -LiteralPath (Join-Path $answer 'ModOrganizer.ini')) { $Mo2Dir = (Resolve-Path -LiteralPath $answer).Path.TrimEnd('\'); break }
        Say "   в '$answer' нет ModOrganizer.ini. Нужна папка экземпляра (в портативном MO2 — папка с ModOrganizer.exe)."
        if ($Yes) { $Mo2Dir = $null; break }
    }
}
elseif (-not (Test-Path -LiteralPath (Join-Path $Mo2Dir 'ModOrganizer.ini'))) { Fail "в $Mo2Dir нет ModOrganizer.ini" }
else { $Mo2Dir = (Resolve-Path -LiteralPath $Mo2Dir).Path.TrimEnd('\') }

$GameDir = Find-GameDir $Mo2Dir
$gameVersion = if ($GameDir) { (Get-Item -LiteralPath (Join-Path $GameDir 'SkyrimSE.exe')).VersionInfo.FileVersion } else { $null }

# houseCARL: релиз или сборка из исходников с поддержкой относительных путей MO2.
$relativeMo2 = [bool]($Mo2Dir -and (Test-Mo2Relative $Mo2Dir))
$FromSource = -not $customHousecarl -and ($HousecarlFromSource -or $relativeMo2)
$gatewayExe = Join-Path $InstallDir 'gateway\skyrim-gateway.exe'
$gatewayTag = 'v' + (Get-Content -LiteralPath (Join-Path $Repo '.claude-plugin\plugin.json') -Raw | ConvertFrom-Json).version
if ($gatewayTag -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+$') { Fail "некорректная версия SkyrimTools: $gatewayTag" }

# Ghidra
$reInstalled = Test-Path -LiteralPath (Join-Path $ReDir 'venv\Scripts\pyghidra-mcp.exe')
if ($Ghidra) { $WantGhidra = $true }
elseif ($NoGhidra) { $WantGhidra = $false }
elseif ($reInstalled) { $WantGhidra = $true }
else {
    Say ''
    Say 'Набор для реверса (Ghidra 12.2 + JDK 25 + pyghidra-mcp, ~2 ГБ) нужен только для SKSE-плагинов и разбора'
    Say 'крашей по адресам. Для ESP-патчей, SPID/KID/SkyPatcher, Papyrus и load order он не нужен.'
    $WantGhidra = AskYesNo 'Ставить набор для реверса?' $false
}

# ---------------------------------------------------------------- план

Step 'План'
Say "   папка установки:  $InstallDir"
Say ("   MO2:              " + $(if ($Mo2Dir) { $Mo2Dir } else { '(не задан — houseCARL спросит при первом запуске)' }))
Say ("   игра:             " + $(if ($GameDir) { "$GameDir (SkyrimSE.exe $gameVersion)" } else { '(не найдена)' }))
Say ("   .NET Runtime 10:  " + $(if (Test-DotNet10) { 'уже есть' } else { 'поставить через winget' }))
Say "   skyrim-gateway:   $gatewayTag -> $gatewayExe"
Say ("   houseCARL:        " + $(if ($customHousecarl) { "свой: $customHousecarl" }
                               elseif ($FromSource) { "$HousecarlVersion из исходников + фикс относительного gamePath (нужен .NET SDK 10)" }
                               else { "$HousecarlVersion -> $InstallDir\housecarl\server" }))
if ($relativeMo2 -and -not $customHousecarl) { Say '                     (в ModOrganizer.ini относительный gamePath — релиз houseCARL его не откроет)' }
$PapyrusDir = Join-Path $InstallDir 'papyrus-compiler'
Say ("   Papyrus:          " + $(if ($NoPapyrus) { 'не ставить (-NoPapyrus)' } else { "papyrus-compiler $($Pins.PapyrusTag) -> $PapyrusDir" }))
$SkyLinkDir = Join-Path $InstallDir 'skylink'
$Mo2ModsDir = if ($Mo2Dir) { Get-Mo2ModsDir $Mo2Dir } else { $null }
if ($SkyLink) {
    $dllTarget = if ($Mo2ModsDir) { "новый мод '$SkyLinkModName' в $Mo2ModsDir (включить в MO2 самому)" } else { 'MO2 не задан: DLL останется в папке установки' }
    Say "   SkyLink AI:       $($Pins.SkyLinkTag): сервер -> $SkyLinkDir\server; SKSE-плагин -> $dllTarget"
}
else { Say '   SkyLink AI:       не ставить (мост к запущенной игре: setup.cmd -SkyLink)' }
$DevBenchDir = Join-Path $InstallDir 'devbench'
if ($DevBench) {
    $dbDllTarget = if ($Mo2ModsDir) { "новый мод '$DevBenchModName' в $Mo2ModsDir (включить в MO2 самому)" } else { 'MO2 не задан: DLL останется в папке установки' }
    Say "   DevBench:         $DevBenchVersion : bridge -> $DevBenchDir\devbench-bridge.exe; SKSE-плагин -> $dbDllTarget"
}
else { Say '   DevBench:         не ставить (MCP/REST-мост к запущенной игре: setup.cmd -DevBench)' }
Say ("   реверс (Ghidra):  " + $(if ($WantGhidra) { $ReDir } else { 'не ставить' }))
$IdaMcpDir = Join-Path $InstallDir 'ida-mcp'
$resolvedIda = if ($Ida) { Find-IdaDir $IdaDir } else { $null }
if ($Ida) {
    Say ("   IDA Pro MCP:      " + $($Pins.IdaMcpTag) + " -> $IdaMcpDir\venv (IDA: " + $(if ($resolvedIda) { $resolvedIda } else { 'не найдена — задай -IdaDir' }) + ")")
}
else { Say '   IDA Pro MCP:      не ставить (headless IDA Pro 9+: setup.cmd -Ida)' }
if ($FilesOnly) { Say '   режим -FilesOnly: переменные окружения и settings.json не трогаю' }
else {
    Say "   переменные:       $($EnvNames -join ', ') (пользовательские)"
    Say "   Claude Code:      $SettingsPath  <- marketplace '$MarketplaceName' + плагин $PluginId"
}
if ($gameVersion -and -not $gameVersion.StartsWith('1.5.97')) {
    Warn "игра $gameVersion, а RE-скиллы и addrlib.py рассчитаны на SE 1.5.97. Остальное работает с любой версией."
}
Test-ClaudeCode
if (-not $Yes) {
    $go = Read-Host 'Enter — начать, q — выйти'
    if ($go.Trim().ToLower() -eq 'q') { Say 'Ничего не сделано.'; exit 0 }
}

New-Item -ItemType Directory -Force $InstallDir | Out-Null

# ================================================================ 1. .NET

Step '1. .NET Runtime 10 (x64)'
if (Test-DotNet10) { Ok 'уже установлен' }
elseif (Test-Winget) {
    Say '   ставлю через winget (может появиться запрос прав администратора) ...'
    Invoke-Native { & winget.exe install --id Microsoft.DotNet.Runtime.10 -e --architecture x64 --accept-package-agreements --accept-source-agreements --silent }
    if (Test-DotNet10) { Ok 'установлен' }
    else { Warn '.NET 10 не встал. Поставь руками x64-версию: https://dotnet.microsoft.com/download/dotnet/10.0 (без него houseCARL не запустится)' }
}
else { Warn 'нет winget. Поставь .NET Runtime 10 x64 руками: https://dotnet.microsoft.com/download/dotnet/10.0' }

# ================================================================ 2. houseCARL

Step 'skyrim-gateway (Windows x64)'
Install-Gateway $gatewayExe $gatewayTag

Step '2. houseCARL'
$hcRoot = Join-Path $InstallDir 'housecarl'
$hcExe = Join-Path $hcRoot 'server\housecarl-mcp.exe'
$hcVersionFile = Join-Path $hcRoot 'VERSION'
if ($customHousecarl) { Ok "используется свой сервер из HOUSECARL_EXE: $customHousecarl" }
else {
    $api = if ($HousecarlVersion -eq 'latest') { 'https://api.github.com/repos/Avick3110/houseCARL/releases/latest' }
           else { "https://api.github.com/repos/Avick3110/houseCARL/releases/tags/$HousecarlVersion" }
    try { $release = Invoke-RestMethod -Uri $api -Headers @{ 'User-Agent' = 'SkyrimTools-setup' } }
    catch { Fail "не получилось узнать релиз houseCARL ($api): $($_.Exception.Message)" }
    $tag = $release.tag_name
    $wanted = if ($FromSource) { "$tag+relative-gamepath" } else { $tag }
    $installedTag = if (Test-Path -LiteralPath $hcVersionFile) { (Get-Content -LiteralPath $hcVersionFile -Raw).Trim() } else { '' }
    if ($installedTag -eq $wanted -and (Test-Path -LiteralPath $hcExe)) { Ok "houseCARL $wanted уже установлен" }
    else {
        Stop-GatewayForUpdate $gatewayExe
        $running = Get-Process -Name 'housecarl-mcp' -ErrorAction SilentlyContinue |
                   Where-Object { $_.Path -and $_.Path.StartsWith($hcRoot, [StringComparison]::OrdinalIgnoreCase) }
        if ($running) {
            Fail 'houseCARL сейчас запущен (открыт Claude Code). Закрой все сессии Claude Code и запусти setup ещё раз.'
        }
        if ($FromSource) {
            $pkg = Build-HousecarlFromSource $tag
            $serverDir = Join-Path $pkg 'out\server'
        }
        else {
            $asset = $release.assets | Where-Object { $_.name -like 'houseCARL-*.zip' } | Select-Object -First 1
            if (-not $asset) { Fail "в релизе houseCARL $tag нет архива houseCARL-*.zip" }
            $sha = if ($asset.digest -like 'sha256:*') { $asset.digest.Substring(7) } elseif ($tag -eq 'v2.2.3') { $Pins.HousecarlV223Sha } else { $null }
            $zip = Get-File $asset.browser_download_url $sha "houseCARL $tag"
            $unpacked = Join-Path (Split-Path $zip) 'x'
            Expand-Zip $zip $unpacked
            $server = Get-ChildItem -LiteralPath $unpacked -Recurse -Filter 'housecarl-mcp.exe' | Select-Object -First 1
            if (-not $server) { Fail 'в архиве houseCARL не нашёлся housecarl-mcp.exe' }
            $serverDir = Split-Path $server.FullName
            $pkg = Split-Path $serverDir
        }
        if (Test-Path -LiteralPath (Join-Path $hcRoot 'server')) { Remove-Item -LiteralPath (Join-Path $hcRoot 'server') -Recurse -Force }
        New-Item -ItemType Directory -Force $hcRoot | Out-Null
        Copy-Item -LiteralPath $serverDir -Destination (Join-Path $hcRoot 'server') -Recurse -Force
        foreach ($f in 'LICENSE', 'THIRD-PARTY-NOTICES.txt', 'CHANGELOG.md', 'README.md') {
            if (Test-Path -LiteralPath (Join-Path $pkg $f)) { Copy-Item -LiteralPath (Join-Path $pkg $f) -Destination $hcRoot -Force }
        }
        Set-Content -LiteralPath $hcVersionFile -Value $wanted -Encoding ASCII
        $schemaCache = Join-Path $InstallDir 'gateway\schemas\housecarl.json'
        if (Test-Path -LiteralPath $schemaCache -PathType Leaf) { Remove-Item -LiteralPath $schemaCache -Force }
        Ok "houseCARL $wanted -> $hcRoot\server"
    }
}
New-Item -ItemType Directory -Force (Join-Path $InstallDir 'housecarl-data') | Out-Null

# ================================================================ 2b. компилятор Papyrus

if ($NoPapyrus) { Step '2b. Компилятор Papyrus — пропущен (-NoPapyrus)' }
else {
    Step '2b. Компилятор Papyrus'
    $papyrusExe = Join-Path $PapyrusDir 'papyrus-compiler\papyrus.exe'
    $papyrusVersion = Join-Path $PapyrusDir 'VERSION'
    $papyrusTag = if (Test-Path -LiteralPath $papyrusVersion) { (Get-Content -LiteralPath $papyrusVersion -Raw).Trim() } else { '' }
    if ($papyrusTag -eq $Pins.PapyrusTag -and (Test-Path -LiteralPath $papyrusExe)) { Ok "papyrus-compiler $papyrusTag уже установлен" }
    else {
        $zip = Get-File $Pins.PapyrusUrl $Pins.PapyrusSha "papyrus-compiler $($Pins.PapyrusTag)"
        if (Test-Path -LiteralPath $PapyrusDir) { Remove-Item -LiteralPath $PapyrusDir -Recurse -Force }
        Expand-Zip $zip $PapyrusDir
        if (-not (Test-Path -LiteralPath $papyrusExe)) { Fail "в архиве papyrus-compiler нет papyrus-compiler\papyrus.exe" }
        Set-Content -LiteralPath $papyrusVersion -Value $Pins.PapyrusTag -Encoding ASCII
        Ok "papyrus-compiler $($Pins.PapyrusTag) -> $PapyrusDir"
    }
    Say '   компиляция: python scripts\papyrus\papyrusc.py compile <.psc> -o <новый мод>\Scripts (импорты берутся из MO2)'
}

# ================================================================ 2c. SkyLink AI

if (-not $SkyLink) { Step '2c. SkyLink AI — пропущен (поставить: setup.cmd -SkyLink)' }
else {
    Step '2c. SkyLink AI (мост к запущенной игре)'
    $slServer = Join-Path $SkyLinkDir 'server'
    $slAssembly = Join-Path $slServer 'SkyrimMCP.dll'
    $slPlugins = Join-Path $SkyLinkDir 'SKSE\Plugins'
    $slHost = Join-Path $slPlugins 'SkyrimMCPPlugin.dll'
    $slLogic = Join-Path $slPlugins 'SkyLinkAI\SkyLinkLogic.dll'
    $slVersion = Join-Path $SkyLinkDir 'VERSION'
    $slTag = if (Test-Path -LiteralPath $slVersion) { (Get-Content -LiteralPath $slVersion -Raw).Trim() } else { '' }
    if ($slTag -eq $Pins.SkyLinkTag -and (Test-Path -LiteralPath $slAssembly, $slHost, $slLogic -PathType Leaf) -notcontains $false) { Ok "SkyLink AI $slTag уже скачан" }
    else {
        Stop-GatewayForUpdate $gatewayExe
        $legacyServer = Get-Process -Name 'SkyrimMCP' -ErrorAction SilentlyContinue |
            Where-Object { $_.Path -eq (Join-Path $slServer 'SkyrimMCP.exe') }
        $runningServer = if (Test-Path -LiteralPath $slAssembly) {
            Get-CimInstance Win32_Process -Filter "Name = 'dotnet.exe'" |
                Where-Object { $_.CommandLine -and $_.CommandLine.IndexOf($slAssembly, [StringComparison]::OrdinalIgnoreCase) -ge 0 }
        }
        if ($legacyServer -or $runningServer) {
            Fail 'сервер SkyLink сейчас запущен. Закрой MCP-клиенты и их шлюз, затем запусти setup ещё раз.'
        }
        $zip = Get-File $Pins.SkyLinkUrl $Pins.SkyLinkSha "SkyLink AI $($Pins.SkyLinkTag)"
        $unpacked = Join-Path (Split-Path $zip) 'skylink'
        Expand-Zip $zip $unpacked
        # Начиная с v1.7.0 релиз упакован как FOMOD (00 Core\SKSE\Plugins).
        $srcPlugins = Join-Path $unpacked '00 Core\SKSE\Plugins'
        if (-not (Test-Path -LiteralPath $srcPlugins)) { $srcPlugins = Join-Path $unpacked 'SKSE\Plugins' }
        $srcServer = Join-Path $srcPlugins 'SkyLinkAI_Server'
        $srcHost = Join-Path $srcPlugins 'SkyrimMCPPlugin.dll'
        $srcLogic = Join-Path $srcPlugins 'SkyLinkAI'
        $requiredFiles = (Join-Path $srcServer 'SkyrimMCP.dll'), $srcHost, (Join-Path $srcLogic 'SkyLinkLogic.dll')
        if ((Test-Path -LiteralPath $requiredFiles -PathType Leaf) -contains $false) {
            Fail 'в архиве SkyLink AI отсутствует сервер, SkyrimMCPPlugin.dll или SkyLinkAI\SkyLinkLogic.dll'
        }
        if (Test-Path -LiteralPath $SkyLinkDir) { Remove-Item -LiteralPath $SkyLinkDir -Recurse -Force }
        New-Item -ItemType Directory -Force $slPlugins | Out-Null
        Copy-Item -LiteralPath $srcServer -Destination $slServer -Recurse -Force
        Copy-Item -LiteralPath $srcHost, $srcLogic -Destination $slPlugins -Recurse -Force
        Set-Content -LiteralPath $slVersion -Value $Pins.SkyLinkTag -Encoding ASCII
        $slSchemaCache = Join-Path $InstallDir 'gateway\schemas\skylink.json'
        if (Test-Path -LiteralPath $slSchemaCache -PathType Leaf) { Remove-Item -LiteralPath $slSchemaCache -Force }
        Ok "SkyLink AI $($Pins.SkyLinkTag) -> $SkyLinkDir"
    }
    # SKSE-плагин — только в НОВУЮ папку мода (или в нашу же, помеченную маркером); чужую не трогаем.
    if (-not $Mo2ModsDir) { Warn "MO2 не задан. Установи папку SKSE из $SkyLinkDir как мод." }
    elseif (-not (Test-Path -LiteralPath $Mo2ModsDir)) { Warn "нет папки модов MO2 $Mo2ModsDir. Файлы плагина: $slPlugins" }
    else {
        $modDir = Join-Path $Mo2ModsDir $SkyLinkModName
        $marker = Join-Path $modDir $SkyLinkMarker
        if ((Test-Path -LiteralPath $modDir) -and -not (Test-Path -LiteralPath $marker)) {
            Warn "папка мода '$modDir' уже есть и создана не setup — не трогаю. Файлы плагина: $slPlugins"
        }
        else {
            $modPlugins = Join-Path $modDir 'SKSE\Plugins'
            Ensure-DirLiteral $modPlugins
            [IO.File]::Copy($slHost, (Join-Path $modPlugins 'SkyrimMCPPlugin.dll'), $true)
            Copy-TreeLiteral (Join-Path $slPlugins 'SkyLinkAI') (Join-Path $modPlugins 'SkyLinkAI')
            Set-Content -LiteralPath $marker -Value "SkyLink AI $($Pins.SkyLinkTag), installed by SkyrimTools setup.ps1. MCP server: $slServer" -Encoding ASCII
            Ok "SKSE-плагин -> $modDir (при первой установке включи мод в левой панели MO2; F5 — обновить список)"
        }
    }
    Say '   сервер стартует и без игры; инструменты отвечают, только когда игра запущена через SKSE с включённым модом.'
}

# ================================================================ 2d. DevBench

if (-not $DevBench) { Step '2d. DevBench — пропущен (поставить: setup.cmd -DevBench)' }
else {
    Step '2d. DevBench (MCP/REST-мост к запущенной игре)'
    $dbBridge = Join-Path $DevBenchDir 'devbench-bridge.exe'
    $dbPlugins = Join-Path $DevBenchDir 'SKSE\Plugins'
    $dbDll = Join-Path $dbPlugins 'devbench.dll'
    $dbPdb = Join-Path $dbPlugins 'devbench.pdb'
    $dbRecordings = Join-Path $dbPlugins 'devbench\recordings'
    $dbVersionFile = Join-Path $DevBenchDir 'VERSION'
    $dbApi = if ($DevBenchVersion -eq 'latest') { 'https://api.github.com/repos/alandtse/devbench/releases/latest' }
             else { "https://api.github.com/repos/alandtse/devbench/releases/tags/$DevBenchVersion" }
    try { $dbRelease = Invoke-RestMethod -Uri $dbApi -Headers @{ 'User-Agent' = 'SkyrimTools-setup' } }
    catch { Fail "не получилось узнать релиз DevBench ($dbApi): $($_.Exception.Message)" }
    $dbTag = $dbRelease.tag_name
    $dbInstalled = if (Test-Path -LiteralPath $dbVersionFile) { (Get-Content -LiteralPath $dbVersionFile -Raw).Trim() } else { '' }
    if ($dbInstalled -eq $dbTag -and (Test-Path -LiteralPath $dbBridge, $dbDll -PathType Leaf) -notcontains $false) {
        Ok "DevBench $dbTag уже скачан"
    }
    else {
        Stop-GatewayForUpdate $gatewayExe
        $runningBridge = Get-Process -Name 'devbench-bridge' -ErrorAction SilentlyContinue |
            Where-Object { $_.Path -and $_.Path.Equals($dbBridge, [StringComparison]::OrdinalIgnoreCase) }
        if ($runningBridge) {
            Fail 'devbench-bridge сейчас запущен. Закрой MCP-клиенты и шлюз, затем запусти setup ещё раз.'
        }
        $dbAsset = $dbRelease.assets | Where-Object { $_.name -like 'devbench-v*.7z' -and $_.name -notlike '*fallout4*' } | Select-Object -First 1
        if (-not $dbAsset) { Fail "в релизе DevBench $dbTag нет архива devbench-v*.7z" }
        $dbSha = if ($dbAsset.digest -like 'sha256:*') { $dbAsset.digest.Substring(7) } else { $null }
        $dbArchive = Get-File $dbAsset.browser_download_url $dbSha "DevBench $dbTag"
        $dbUnpacked = Join-Path (Split-Path $dbArchive) 'devbench'
        Expand-Archive7z $dbArchive $dbUnpacked
        $srcDll = Get-ChildItem -LiteralPath $dbUnpacked -Recurse -Filter 'devbench.dll' | Select-Object -First 1
        $srcBridge = Get-ChildItem -LiteralPath $dbUnpacked -Recurse -Filter 'devbench-bridge.exe' | Select-Object -First 1
        if (-not $srcDll -or -not $srcBridge) {
            Fail 'в архиве DevBench отсутствует devbench.dll или devbench-bridge.exe'
        }
        $srcPluginsDir = Split-Path $srcDll.FullName
        $srcPdb = Join-Path $srcPluginsDir 'devbench.pdb'
        $srcRec = Join-Path $srcPluginsDir 'devbench\recordings'
        if (Test-Path -LiteralPath $DevBenchDir) { Remove-Item -LiteralPath $DevBenchDir -Recurse -Force }
        New-Item -ItemType Directory -Force $dbPlugins | Out-Null
        Copy-Item -LiteralPath $srcBridge.FullName -Destination $dbBridge -Force
        Copy-Item -LiteralPath $srcDll.FullName -Destination $dbDll -Force
        if (Test-Path -LiteralPath $srcPdb -PathType Leaf) { Copy-Item -LiteralPath $srcPdb -Destination $dbPdb -Force }
        if (Test-Path -LiteralPath $srcRec -PathType Container) {
            New-Item -ItemType Directory -Force (Split-Path $dbRecordings) | Out-Null
            Copy-Item -LiteralPath $srcRec -Destination $dbRecordings -Recurse -Force
        }
        Set-Content -LiteralPath $dbVersionFile -Value $dbTag -Encoding ASCII
        $dbSchemaCache = Join-Path $InstallDir 'gateway\schemas\devbench.json'
        if (Test-Path -LiteralPath $dbSchemaCache -PathType Leaf) { Remove-Item -LiteralPath $dbSchemaCache -Force }
        Ok "DevBench $dbTag -> $DevBenchDir"
    }
    if (-not $Mo2ModsDir) { Warn "MO2 не задан. Установи папку SKSE из $DevBenchDir как мод." }
    elseif (-not (Test-Path -LiteralPath $Mo2ModsDir)) { Warn "нет папки модов MO2 $Mo2ModsDir. Файлы плагина: $dbPlugins" }
    else {
        $dbModDir = Join-Path $Mo2ModsDir $DevBenchModName
        $dbMarker = Join-Path $dbModDir $DevBenchMarker
        if ((Test-Path -LiteralPath $dbModDir) -and -not (Test-Path -LiteralPath $dbMarker)) {
            Warn "папка мода '$dbModDir' уже есть и создана не setup — не трогаю. Файлы плагина: $dbPlugins"
        }
        else {
            $dbModPlugins = Join-Path $dbModDir 'SKSE\Plugins'
            Ensure-DirLiteral $dbModPlugins
            [IO.File]::Copy($dbDll, (Join-Path $dbModPlugins 'devbench.dll'), $true)
            if (Test-Path -LiteralPath $dbPdb -PathType Leaf) {
                [IO.File]::Copy($dbPdb, (Join-Path $dbModPlugins 'devbench.pdb'), $true)
            }
            if (Test-Path -LiteralPath $dbRecordings -PathType Container) {
                Copy-TreeLiteral $dbRecordings (Join-Path $dbModPlugins 'devbench\recordings')
            }
            Set-Content -LiteralPath $dbMarker -Value "DevBench $dbTag, installed by SkyrimTools setup.ps1. Bridge: $dbBridge" -Encoding ASCII
            Ok "SKSE-плагин -> $dbModDir (при первой установке включи мод в левой панели MO2; F5 — обновить список)"
        }
    }
    Say '   bridge лежит вне VFS MO2 и читает %LOCALAPPDATA%\devbench\se\runtime.json после первого запуска игры.'
}

# ================================================================ 3. Ghidra

if ($WantGhidra) {
    Step "3. Набор для реверса -> $ReDir"
    Stop-GatewayForUpdate $gatewayExe
    foreach ($d in '', 'projects', 'bins\skyrim', 'gdt') { New-Item -ItemType Directory -Force (Join-Path $ReDir $d) | Out-Null }

    $jdkJava = Join-Path $ReDir "$($Pins.JdkDir)\bin\java.exe"
    $jdkSelection = Join-Path $ReDir 'jdk-current.txt'
    $jdkCurrent = if (Test-Path -LiteralPath $jdkSelection) { ([string](Get-Content -LiteralPath $jdkSelection -Raw)).Trim() }
    if ($jdkCurrent -ne $Pins.JdkDir -or -not (Test-Path -LiteralPath $jdkJava -PathType Leaf)) {
        Expand-Zip (Get-File $Pins.JdkUrl $Pins.JdkSha 'JDK 25 (Temurin, ~200 МБ)') $ReDir
        if (-not (Test-Path -LiteralPath $jdkJava -PathType Leaf)) { Fail "в архиве Temurin не найден $($Pins.JdkDir)\bin\java.exe" }
        Set-Content -LiteralPath $jdkSelection -Value $Pins.JdkDir -Encoding ASCII
    }
    Ok "Temurin $($Pins.JdkDir)"

    if (Get-ChildItem -LiteralPath $ReDir -Directory -Filter 'ghidra_*_PUBLIC' -ErrorAction SilentlyContinue) { Ok 'Ghidra уже есть' }
    else { Expand-Zip (Get-File $Pins.GhidraUrl $Pins.GhidraSha 'Ghidra 12.2 (~500 МБ, это надолго)') $ReDir; Ok 'Ghidra 12.2 распакована' }

    $venvPy = Join-Path $ReDir 'venv\Scripts\python.exe'
    if (-not (Test-Path -LiteralPath $venvPy)) {
        $py = Find-Python
        if (-not $py -and (Test-Winget)) {
            Say '   подходящего Python 3.10-3.13 нет, ставлю Python 3.13 через winget ...'
            Invoke-Native { & winget.exe install --id Python.Python.3.13 -e --scope user --accept-package-agreements --accept-source-agreements --silent }
            $py = Find-Python
        }
        if (-not $py) { Fail 'нужен Python 3.10-3.13: поставь с https://www.python.org/downloads/ и запусти setup ещё раз' }
        Say "   создаю venv на Python $($py.Version) ..."
        $pyExe = $py.Exe; $pyArgs = $py.Args
        Invoke-Native { & $pyExe @pyArgs -m venv (Join-Path $ReDir 'venv') }
        if (-not (Test-Path -LiteralPath $venvPy)) { Fail 'не удалось создать venv' }
    }
    Say '   ставлю Python-пакеты (pyghidra-mcp тянет много зависимостей, пара минут) ...'
    $req = Join-Path $Repo 'requirements-re.txt'
    Invoke-Native { & $venvPy -m pip install --disable-pip-version-check -q -r $req }
    if ($LASTEXITCODE -ne 0) { Fail "pip install -r $req завершился с ошибкой (вывод выше)" }
    Ok 'pyghidra-mcp, capstone, pefile установлены'

    # ghidrecomp 0.5.9: set_pdb печатает symbol_path до присваивания — любой анализ с .pdb падает. Меняем строки местами.
    $util = Join-Path $ReDir 'venv\Lib\site-packages\ghidrecomp\utility.py'
    if (Test-Path -LiteralPath $util) {
        $text = [IO.File]::ReadAllText($util)
        $pattern = "(?m)^([ \t]*)print\(f'Setting pdb to \{symbol_path\}'\)(\r?\n)[ \t]*symbol_path = Path\(path\)[^\r\n]*"
        if ($text -match $pattern) {
            $text = [regex]::Replace($text, $pattern, '$1symbol_path = Path(path)  # SkyrimTools setup: upstream printed it before assigning$2$1print(f''Setting pdb to {symbol_path}'')')
            [IO.File]::WriteAllText($util, $text, (New-Object Text.UTF8Encoding $false))
            Ok 'ghidrecomp: исправлен set_pdb'
        }
        elseif ($text -match 'symbol_path = Path\(path\)') { Ok 'ghidrecomp: set_pdb уже исправлен' }
        else { Warn 'ghidrecomp: не узнал set_pdb, патч не применён (анализ с .pdb может падать)' }
    }

    $gdtIsAe = [bool]($gameVersion -and $gameVersion.StartsWith('1.6.'))
    $gdtFile = if ($gdtIsAe) { $Pins.GdtAeFile } else { $Pins.GdtSeFile }
    $gdtSha  = if ($gdtIsAe) { $Pins.GdtAeSha } else { $Pins.GdtSeSha }
    $gdtDest = Join-Path $ReDir "gdt\$gdtFile"
    if (Test-Path -LiteralPath $gdtDest -PathType Leaf) { Ok "типы CommonLibSSE ($gdtFile) уже есть" }
    else {
        $gdtDl = Get-File "$($Pins.GdtBaseUrl)/$gdtFile" $gdtSha "Skyrim RE Toolkit ($gdtFile)"
        Copy-Item -LiteralPath $gdtDl -Destination $gdtDest -Force
        Ok "типы CommonLibSSE -> $gdtDest"
    }

    $exeCopy = Join-Path $ReDir 'bins\skyrim\SkyrimSE.exe'
    if (Test-Path -LiteralPath $exeCopy) { Ok 'копия SkyrimSE.exe уже есть' }
    elseif ($GameDir) { Copy-Item -LiteralPath (Join-Path $GameDir 'SkyrimSE.exe') -Destination $exeCopy; Ok "SkyrimSE.exe $gameVersion скопирован в bins\skyrim" }
    else { Warn "игра не найдена: положи копию SkyrimSE.exe в $exeCopy сам" }
}
else { Step '3. Набор для реверса — пропущен (поставить потом: setup.cmd -Ghidra)' }

# ================================================================ 3b. IDA Pro MCP (idalib-mcp)

$IdaDbResolved = $null
if ($IdaDbDir) {
    if (Test-Path -LiteralPath $IdaDbDir -PathType Container) { $IdaDbResolved = (Resolve-Path -LiteralPath $IdaDbDir).Path.TrimEnd('\') }
    else { Warn "папка базы IDA не найдена: $IdaDbDir" }
}
else {
    $savedIdaDb = Get-UserEnv 'SKYRIM_IDA_DB_DIR'
    $defaultIdaDb = Join-Path $ReDir 'ida'
    if ($savedIdaDb -and (Test-Path -LiteralPath $savedIdaDb -PathType Container)) { $IdaDbResolved = $savedIdaDb.TrimEnd('\') }
    elseif (Test-Path -LiteralPath (Join-Path $defaultIdaDb 'SkyrimSE.exe.i64') -PathType Leaf) { $IdaDbResolved = $defaultIdaDb }
}

if (-not $Ida) { Step '3b. IDA Pro MCP (idalib-mcp) — пропущен (поставить: setup.cmd -Ida)' }
else {
    Step '3b. IDA Pro MCP (idalib-mcp)'
    Stop-GatewayForUpdate $gatewayExe
    $IdaDir = Find-IdaDir $IdaDir
    if (-not $IdaDir) {
        Fail 'IDA Pro 9+ с idalib не найдена. Укажи папку явно: setup.cmd -Ida -IdaDir "<папка IDA Pro 9+>"'
    }
    Ok "IDA Pro: $IdaDir"
    $idaVenv = Join-Path $IdaMcpDir 'venv'
    $idaVenvPy = Join-Path $idaVenv 'Scripts\python.exe'
    $idaMcpExe = Join-Path $idaVenv 'Scripts\idalib-mcp.exe'
    $idaVersionFile = Join-Path $IdaMcpDir 'VERSION'
    $idaInstalled = if (Test-Path -LiteralPath $idaVersionFile -PathType Leaf) { (Get-Content -LiteralPath $idaVersionFile -Raw).Trim() } else { '' }
    if (-not (Test-Path -LiteralPath $idaVenvPy -PathType Leaf)) {
        $py = Find-Python
        if (-not $py -or [version]$py.Version -lt [version]'3.11') {
            Fail 'для ida-pro-mcp нужен Python 3.11-3.13 (py -3.13 / python.exe). Поставь Python 3.13 и повтори setup.cmd -Ida.'
        }
        Say "   создаю venv для idalib-mcp на Python $($py.Version) ..."
        Ensure-DirLiteral $IdaMcpDir
        $pyExe = $py.Exe; $pyArgs = $py.Args
        Invoke-Native { & $pyExe @pyArgs -m venv $idaVenv }
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $idaVenvPy -PathType Leaf)) { Fail 'не удалось создать venv для ida-pro-mcp' }
    }
    if ($idaInstalled -eq $Pins.IdaMcpCommit -and (Test-Path -LiteralPath $idaMcpExe -PathType Leaf)) {
        Ok "ida-pro-mcp $($Pins.IdaMcpTag) ($($Pins.IdaMcpCommit.Substring(0, 7))) уже установлен"
    }
    else {
        $localSrc = $null
        foreach ($cand in @((Join-Path $ReDir 'ida-pro-mcp'), (Join-Path $Repo 're\ida-pro-mcp'))) {
            if (Test-Path -LiteralPath (Join-Path $cand 'pyproject.toml') -PathType Leaf) { $localSrc = $cand; break }
        }
        if ($localSrc) {
            Say "   ставлю ida-pro-mcp из локальной копии $localSrc ..."
            $installSrc = $localSrc
        }
        else {
            $idaZip = Get-File "https://github.com/mrexodia/ida-pro-mcp/archive/$($Pins.IdaMcpCommit).zip" $null "ida-pro-mcp $($Pins.IdaMcpTag)" -NoHash
            $idaUnpacked = Join-Path (Split-Path $idaZip) 'ida-pro-mcp'
            Expand-Zip $idaZip $idaUnpacked
            $installSrc = (Get-ChildItem -LiteralPath $idaUnpacked -Directory | Select-Object -First 1).FullName
        }
        Invoke-Native { & $idaVenvPy -m pip install --disable-pip-version-check -q $installSrc }
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $idaMcpExe -PathType Leaf)) {
            Fail "не удалось установить ida-pro-mcp в $idaVenv"
        }
        $idaStamp = if ($localSrc) { 'local-checkout' } else { $Pins.IdaMcpCommit }
        Set-Content -LiteralPath $idaVersionFile -Value $idaStamp -Encoding ASCII
        $idaSchemaCache = Join-Path $InstallDir 'gateway\schemas\ida.json'
        if (Test-Path -LiteralPath $idaSchemaCache -PathType Leaf) { Remove-Item -LiteralPath $idaSchemaCache -Force }
        Ok "ida-pro-mcp $($Pins.IdaMcpTag) -> $idaMcpExe"
    }
    $activate = Join-Path $IdaDir 'idalib\python\py-activate-idalib.py'
    Invoke-Native { & $idaVenvPy $activate -d $IdaDir }
    if ($LASTEXITCODE -ne 0) { Fail "py-activate-idalib.py завершился с ошибкой для $IdaDir" }
    $verOut = Invoke-Native { & $idaVenvPy -c "import idapro; print(idapro.get_library_version())" 2>&1 }
    if ($LASTEXITCODE -ne 0) { Fail "не удалось загрузить idalib через idapro: $verOut" }
    Ok "idalib активирован: $verOut"
    if ($IdaDbResolved) {
        $hasIdb = Test-Path -LiteralPath (Join-Path $IdaDbResolved 'SkyrimSE.exe.i64') -PathType Leaf
        $hasRel = Test-Path -LiteralPath (Join-Path $IdaDbResolved 'REL_ID_Offset_data') -PathType Container
        Ok "база IDA: $IdaDbResolved (SkyrimSE.exe.i64=$hasIdb, REL_ID_Offset_data=$hasRel)"
    }
    else {
        Warn "база SkyrimSE.exe.i64 не найдена (ожидается в $ReDir\ida или задай -IdaDbDir)"
    }
}

# ================================================================ 4-5. переменные и регистрация

if ($FilesOnly) { Step '4-5. Переменные и регистрация — пропущены (-FilesOnly)' }
else {
    Step '4. Переменные окружения'
    Set-UserEnv 'SKYRIM_TOOLS_REPO' $Repo
    Set-UserEnv 'SKYRIM_TOOLS_HOME' $InstallDir
    if ($Mo2Dir) { Set-UserEnv 'SKYRIM_MO2_DIR' $Mo2Dir }
    if ($GameDir) { Set-UserEnv 'SKYRIM_GAME_DIR' $GameDir }
    if ($WantGhidra -or (Test-Path -LiteralPath (Join-Path $ReDir 'venv\Scripts\pyghidra-mcp.exe') -PathType Leaf)) { Set-UserEnv 'SKYRIM_RE_DIR' $ReDir }
    if ($Ida -and $IdaDir) { Set-UserEnv 'SKYRIM_IDA_DIR' $IdaDir }
    if ($IdaDbResolved) { Set-UserEnv 'SKYRIM_IDA_DB_DIR' $IdaDbResolved }
    foreach ($n in $EnvNames) { $v = Get-UserEnv $n; if ($v) { Ok "$n = $v" } }

    Step '5. Плагин Claude Code'
    Register-Plugin
}

Test-Conflicts

Cleanup-Temp

# ================================================================ итог

Step 'Готово'
Say '   1. Полностью закрой и снова открой Claude Code (все окна и терминалы), чтобы подхватились переменные.'
Say '   2. В Claude Code: /plugin — должен быть включён skyrim-tools; /mcp — сервер skyrim-gateway.'
if ($SkyLink) { Say "   *  SkyLink AI: включи мод '$SkyLinkModName' в MO2, запусти игру через SKSE и проверь SkyLink через gateway_status." }
if ($DevBench) { Say "   *  DevBench: включи мод '$DevBenchModName' в MO2, запусти игру через SKSE один раз (создаст runtime.json) и проверь через gateway_status." }
if ($Ida) { Say '   *  IDA Pro MCP: проверь через gateway_status (сервер ida); открывай SkyrimSE.exe.i64 с run_auto_analysis=false.' }
if (-not $Mo2Dir) { Say '   3. При первом обращении houseCARL спросит папку MO2 (с ModOrganizer.ini).' }
if ($WantGhidra) {
    Say '   *  Ghidra: первый импорт SkyrimSE.exe анализируется десятки минут. Попроси Claude:'
    Say "      `"импортируй $ReDir\bins\skyrim\SkyrimSE.exe в Ghidra`" и дождись конца анализа."
}
Say '   Обновление: git pull, снова setup.cmd, затем в Claude Code /plugin marketplace update skyrim-tools.'
Say '   Другой агент (Codex, VS Code, Cursor, Windsurf, Cline, Gemini CLI, opencode) — начни с AGENTS.md в папке'
Say '   репозитория; проверка установки: scripts\agents\doctor.ps1 -Fix; конфиг MCP:'
Say '   scripts\agents\connect.ps1 -Client <codex|vscode|cursor|windsurf|cline|gemini|opencode|json>'
if ($script:Warnings.Count) {
    Write-Host ''
    Write-Host 'Предупреждения:' -ForegroundColor Yellow
    foreach ($w in $script:Warnings) { Write-Host "   - $w" -ForegroundColor Yellow }
}
