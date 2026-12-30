<#
.SYNOPSIS
    Print the MCP server configuration of this machine for any agent client, and optionally link the skills.

.DESCRIPTION
    SkyrimTools ships five stdio MCP servers behind .cmd launchers: housecarl (live MO2 load order), pyghidra-mcp
    (headless Ghidra), optional ida (headless IDA Pro 9+ idalib-mcp), optional skylink (SkyLink AI, the running game)
    and optional devbench (DevBench stdio bridge, the running game), plus skyrim-gateway (a shared per-user daemon
    fronting all five). .mcp.json in the repo root is the Claude Code form and uses ${CLAUDE_PLUGIN_ROOT},
    which no other client understands. This script prints the servers in the shape a given client expects, with this
    repo's absolute paths, plus the file it belongs in. Pass -Gateway to emit the single skyrim-gateway server instead.

    -LinkSkills instead creates one directory junction per skill in an agent's skills folder, so an edit here is live
    there. Real directories are never overwritten; -Force only replaces an existing junction.

    See docs/mcp-clients.md for the per-client prose and pitfalls.

.PARAMETER Client
    claude, codex, vscode, cursor, windsurf, cline, gemini, opencode, dsh, or json (client-neutral mcpServers block).

.PARAMETER Gateway
    Emit a single skyrim-gateway server (scripts\run_gateway.cmd) instead of the five direct backend servers.

.PARAMETER Portable
    Use %SKYRIM_TOOLS_REPO% instead of the absolute repo path (works only when the client starts the command through
    cmd.exe and the variable is set).

.PARAMETER LinkSkills
    Create the skill junctions instead of printing a config.

.PARAMETER SkillsTarget
    Folder that receives the junctions. Defaults to ~\.claude\skills for -Client claude and ~\.codex\skills for codex;
    required for any other client.

.PARAMETER Force
    Replace an existing junction. Never removes a real directory.

.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\agents\connect.ps1 -Client codex

.EXAMPLE
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\agents\connect.ps1 -Client claude -LinkSkills
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [ValidateSet('claude', 'codex', 'vscode', 'cursor', 'windsurf', 'cline', 'gemini', 'opencode', 'dsh', 'json')]
    [string]$Client = 'json',
    [switch]$Gateway,
    [switch]$Portable,
    [switch]$LinkSkills,
    [string]$SkillsTarget,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$Repo = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)

$gatewayPath = Join-Path $Repo 'scripts\run_gateway.cmd'
$housecarl = Join-Path $Repo 'scripts\run_housecarl.cmd'
$ghidra = Join-Path $Repo 'scripts\re\run_ghidra_mcp.cmd'
$skylink = Join-Path $Repo 'scripts\run_skylink.cmd'
$devbench = Join-Path $Repo 'scripts\run_devbench.cmd'
$ida = Join-Path $Repo 'scripts\re\run_ida_mcp.cmd'
foreach ($launcher in @($gatewayPath, $housecarl, $ghidra, $ida, $skylink, $devbench)) {
    if (-not (Test-Path -LiteralPath $launcher)) { throw "launcher missing: $launcher (incomplete checkout?)" }
}
if ($Portable) {
    $gatewayPath = '%SKYRIM_TOOLS_REPO%\scripts\run_gateway.cmd'
    $housecarl = '%SKYRIM_TOOLS_REPO%\scripts\run_housecarl.cmd'
    $ghidra = '%SKYRIM_TOOLS_REPO%\scripts\re\run_ghidra_mcp.cmd'
    $ida = '%SKYRIM_TOOLS_REPO%\scripts\re\run_ida_mcp.cmd'
    $skylink = '%SKYRIM_TOOLS_REPO%\scripts\run_skylink.cmd'
    $devbench = '%SKYRIM_TOOLS_REPO%\scripts\run_devbench.cmd'
}

$configPaths = @{
    claude   = 'already wired by setup.cmd: <repo>\.mcp.json + plugin registration (~\.claude\settings.json); /mcp in session'
    codex    = "$env:USERPROFILE\.codex\config.toml  (append the tables)"
    vscode   = '<repo>\.vscode\mcp.json  (this repo already has it; elsewhere copy the block)'
    cursor   = "$env:USERPROFILE\.cursor\mcp.json  (or .cursor\mcp.json inside a project)"
    windsurf = "$env:USERPROFILE\.codeium\windsurf\mcp_config.json"
    cline    = 'MCP Servers -> Configure MCP Servers (writes cline_mcp_settings.json), or edit that file'
    gemini   = "$env:USERPROFILE\.gemini\settings.json"
    opencode = 'opencode.json (project) or ~\.config\opencode\opencode.json'
    dsh      = "skills: $env:USERPROFILE\.dsh\skills  (link with -Client dsh -LinkSkills); MCP: Zed forwards its own context_servers over ACP, the desktop app has its own MCP settings"
    json     = 'any client: mcpServers shape, adapt the keys'
}

function New-StdioServer {
    param([string]$Path, [switch]$WithType)
    if ($WithType) {
        return [pscustomobject]@{ type = 'stdio'; command = 'cmd.exe'; args = @('/c', $Path) }
    }
    return [pscustomobject]@{ command = 'cmd.exe'; args = @('/c', $Path) }
}

function Write-Section {
    param([string]$Title)
    Write-Host ''
    Write-Host $Title -ForegroundColor Cyan
    Write-Host ('-' * $Title.Length) -ForegroundColor DarkGray
}

function Show-Json {
    param($Object)
    Write-Host ($Object | ConvertTo-Json -Depth 8)
}

# ---------------------------------------------------------------- skills junctions
if ($LinkSkills) {
    $target = $SkillsTarget
    if (-not $target) {
        $target = switch ($Client) {
            'claude' { Join-Path $env:USERPROFILE '.claude\skills' }
            'codex' { Join-Path $env:USERPROFILE '.codex\skills' }
            'dsh' { Join-Path $env:USERPROFILE '.dsh\skills' }
            default { '' }
        }
    }
    if (-not $target) {
        Write-Host "  -LinkSkills needs -SkillsTarget for '$Client': only claude (~\.claude\skills), codex (~\.codex\skills) and dsh (~\.dsh\skills) have a known skills folder here." -ForegroundColor Red
        exit 1
    }
    if (-not (Test-Path -LiteralPath $target)) {
        if ($PSCmdlet.ShouldProcess($target, 'create directory')) { New-Item -ItemType Directory -Path $target -Force | Out-Null }
    }
    Write-Section "Skills -> $target"
    $skills = @(Get-ChildItem -LiteralPath (Join-Path $Repo 'skills') -Directory | Where-Object { Test-Path -LiteralPath (Join-Path $_.FullName 'SKILL.md') })
    if ($skills.Count -eq 0) { Write-Host '  no skills found in the repo' -ForegroundColor Red; exit 1 }
    $linked = 0; $skipped = 0; $failed = 0
    foreach ($skill in $skills) {
        $link = Join-Path $target $skill.Name
        $exists = Test-Path -LiteralPath $link
        $isLink = $false
        $pointsHere = $false
        if ($exists) {
            $item = Get-Item -LiteralPath $link -Force
            $isLink = [bool]($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint)
            if ($isLink) {
                $resolved = $null
                try { $resolved = @($item.Target)[0] } catch { }
                if ($resolved) {
                    $pointsHere = ((Resolve-Path -LiteralPath $resolved -ErrorAction SilentlyContinue).Path -eq (Resolve-Path -LiteralPath $skill.FullName).Path)
                }
            }
        }
        if ($exists -and $pointsHere) {
            Write-Host "  linked   $($skill.Name) (already)" -ForegroundColor DarkGray
            $linked++
            continue
        }
        if ($exists -and -not $isLink) {
            Write-Host "  skipped  $($skill.Name): a real directory is there, not a link - left untouched" -ForegroundColor Yellow
            $skipped++
            continue
        }
        if ($exists -and $isLink -and -not $Force) {
            Write-Host "  skipped  $($skill.Name): another link is there (use -Force to replace)" -ForegroundColor Yellow
            $skipped++
            continue
        }
        try {
            if ($exists -and $isLink) {
                if ($PSCmdlet.ShouldProcess($link, 'remove old junction')) { [System.IO.Directory]::Delete($link, $false) }
            }
            if ($PSCmdlet.ShouldProcess($link, "junction -> $($skill.FullName)")) {
                New-Item -ItemType Junction -Path $link -Target $skill.FullName | Out-Null
            }
            Write-Host $(if ($WhatIfPreference) { "  would link $($skill.Name)" } else { "  linked   $($skill.Name)" }) -ForegroundColor Green
            $linked++
        } catch {
            Write-Host "  failed   $($skill.Name): $($_.Exception.Message)" -ForegroundColor Red
            $failed++
        }
    }
    Write-Host ''
    Write-Host "  $linked linked, $skipped skipped, $failed failed" -ForegroundColor $(if ($failed) { 'Red' } else { 'Green' })
    Write-Host '  The junction points into this repo: git pull updates the other agent too.' -ForegroundColor DarkGray
    if ($failed) { exit 1 }
    exit 0
}

# ---------------------------------------------------------------- MCP config
$gw = New-StdioServer $gatewayPath -WithType
$hc = New-StdioServer $housecarl -WithType
$gh = New-StdioServer $ghidra -WithType
$sl = New-StdioServer $skylink -WithType
$db = New-StdioServer $devbench -WithType
$im = New-StdioServer $ida -WithType

Write-Section "MCP servers for $Client"
Write-Host ('  config: ' + $configPaths[$Client]) -ForegroundColor DarkGray
Write-Host '  launchers read the SKYRIM_* user variables themselves; no env block is needed.'
if ($Gateway) {
    Write-Host '  skyrim-gateway fronts housecarl, pyghidra-mcp, ida, skylink and devbench through one shared daemon (use gateway_status).'
} else {
    Write-Host '  startup: houseCARL a few seconds, pyghidra-mcp 20-60 s (JVM) - raise the client timeout if it gives up.'
    Write-Host '  ida, skylink and devbench are optional (setup.cmd -Ida / -SkyLink / -DevBench).'
}

switch ($Client) {
    'codex' {
        function Format-TomlPath([string]$P) {
            if ($P.Contains("'")) { return '"' + $P.Replace('\', '\\').Replace('"', '\"') + '"' }
            return "'" + $P + "'"
        }
        Write-Host ''
        if ($Gateway) {
            Write-Host ("[mcp_servers.skyrim-gateway]`ncommand = `"cmd.exe`"`nargs = [`"/c`", $(Format-TomlPath $gatewayPath)]`nstartup_timeout_sec = 120")
        } else {
            Write-Host ("[mcp_servers.housecarl]`ncommand = `"cmd.exe`"`nargs = [`"/c`", $(Format-TomlPath $housecarl)]`nstartup_timeout_sec = 120`n`n" +
                        "[mcp_servers.pyghidra-mcp]`ncommand = `"cmd.exe`"`nargs = [`"/c`", $(Format-TomlPath $ghidra)]`nstartup_timeout_sec = 300`n`n" +
                        "[mcp_servers.ida]`ncommand = `"cmd.exe`"`nargs = [`"/c`", $(Format-TomlPath $ida)]`nstartup_timeout_sec = 90`n`n" +
                        "[mcp_servers.skylink]`ncommand = `"cmd.exe`"`nargs = [`"/c`", $(Format-TomlPath $skylink)]`nstartup_timeout_sec = 60`n`n" +
                        "[mcp_servers.devbench]`ncommand = `"cmd.exe`"`nargs = [`"/c`", $(Format-TomlPath $devbench)]`nstartup_timeout_sec = 30")
        }
    }
    'opencode' {
        if ($Gateway) {
            Show-Json ([pscustomobject]@{ mcp = [pscustomobject]@{ 'skyrim-gateway' = [pscustomobject]@{ type = 'local'; command = @('cmd.exe', '/c', $gatewayPath); enabled = $true } } })
        } else {
            Show-Json ([pscustomobject]@{
                    mcp = [pscustomobject]@{
                        housecarl      = [pscustomobject]@{ type = 'local'; command = @('cmd.exe', '/c', $housecarl); enabled = $true }
                        'pyghidra-mcp' = [pscustomobject]@{ type = 'local'; command = @('cmd.exe', '/c', $ghidra); enabled = $true }
                        ida            = [pscustomobject]@{ type = 'local'; command = @('cmd.exe', '/c', $ida); enabled = $true }
                        skylink        = [pscustomobject]@{ type = 'local'; command = @('cmd.exe', '/c', $skylink); enabled = $true }
                        devbench       = [pscustomobject]@{ type = 'local'; command = @('cmd.exe', '/c', $devbench); enabled = $true }
                    }
                })
        }
    }
    'vscode' {
        if ($Gateway) {
            Show-Json ([pscustomobject]@{ servers = [pscustomobject]@{ 'skyrim-gateway' = $gw } })
        } else {
            Show-Json ([pscustomobject]@{ servers = [pscustomobject]@{ housecarl = $hc; 'pyghidra-mcp' = $gh; ida = $im; skylink = $sl; devbench = $db } })
        }
    }
    { $_ -in @('cursor', 'windsurf', 'cline', 'gemini', 'json') } {
        if ($Gateway) {
            Show-Json ([pscustomobject]@{ mcpServers = [pscustomobject]@{ 'skyrim-gateway' = (New-StdioServer $gatewayPath) } })
        } else {
            $plainHc = New-StdioServer $housecarl
            $plainGh = New-StdioServer $ghidra
            $plainIm = New-StdioServer $ida
            $plainSl = New-StdioServer $skylink
            $plainDb = New-StdioServer $devbench
            Show-Json ([pscustomobject]@{ mcpServers = [pscustomobject]@{ housecarl = $plainHc; 'pyghidra-mcp' = $plainGh; ida = $plainIm; skylink = $plainSl; devbench = $plainDb } })
        }
    }
    'claude' {
        if ($Gateway) {
            Show-Json ([pscustomobject]@{ mcpServers = [pscustomobject]@{ 'skyrim-gateway' = $gw } })
        } else {
            Show-Json ([pscustomobject]@{ mcpServers = [pscustomobject]@{ housecarl = $hc; 'pyghidra-mcp' = $gh; ida = $im; skylink = $sl; devbench = $db } })
        }
        Write-Host ''
        Write-Host '  Normally nothing to paste: setup.cmd registered the plugin. By hand:' -ForegroundColor DarkGray
        Write-Host ('  claude mcp add --transport stdio skyrim-gateway -- cmd.exe /c "' + $gatewayPath + '"')
    }
    'dsh' {
        Write-Host ''
        Write-Host '  DeepSeek Harness has no mcpServers file to paste:'
        Write-Host '  - desktop app: MCP servers are configured in its own settings;'
        Write-Host '  - Zed External Agent: Zed may forward its own context_servers to the agent over ACP.'
        Write-Host ''
        Write-Host '  Skills are the part this script wires:  -Client dsh -LinkSkills  ->  ' -NoNewline -ForegroundColor DarkGray
        Write-Host "$env:USERPROFILE\.dsh\skills"
        Write-Host '  DSH discovers <root>\<name>\SKILL.md one level deep, so one junction per skill.' -ForegroundColor DarkGray
    }
}

if ($Portable) {
    Write-Host ''
    Write-Host '  portable form: %SKYRIM_TOOLS_REPO% is expanded by cmd.exe at launch, so the file works after a move - as long' -ForegroundColor DarkGray
    Write-Host '  as the client starts the command through cmd.exe and the variable is visible to it.' -ForegroundColor DarkGray
}

# ---------------------------------------------------------------- readiness
$home_ = [Environment]::GetEnvironmentVariable('SKYRIM_TOOLS_HOME', 'User')
if (-not $home_) { $home_ = Join-Path $env:LOCALAPPDATA 'SkyrimTools' }
$hcExe = [Environment]::GetEnvironmentVariable('HOUSECARL_EXE', 'User')
if (-not $hcExe) { $hcExe = Join-Path $home_ 'housecarl\server\housecarl-mcp.exe' }
$re = [Environment]::GetEnvironmentVariable('SKYRIM_RE_DIR', 'User')
if (-not $re) { $re = Join-Path $home_ 're' }

Write-Section 'Readiness'
if ($Gateway) {
    $gwPath = & (Join-Path $Repo 'scripts\run_gateway.cmd') --check-install $home_
    if ($LASTEXITCODE -eq 0) {
        Write-Host "  gateway       ready: $gwPath" -ForegroundColor Green
    } else {
        Write-Host '  gateway       not installed (falls back to houseCARL or builds with Go) - run setup.cmd' -ForegroundColor Yellow
    }
}
if (Test-Path -LiteralPath $hcExe) {
    Write-Host "  housecarl     ready: $hcExe" -ForegroundColor Green
} else {
    Write-Host "  housecarl     NOT installed ($hcExe) - run setup.cmd, then restart the client" -ForegroundColor Red
}
if (Test-Path -LiteralPath (Join-Path $re 'venv\Scripts\pyghidra-mcp.exe')) {
    Write-Host "  pyghidra-mcp  ready: $re" -ForegroundColor Green
} else {
    Write-Host "  pyghidra-mcp  not installed ($re) - optional, setup.cmd -Ghidra" -ForegroundColor Yellow
}
$slOverride = [Environment]::GetEnvironmentVariable('SKYLINK_EXE', 'User')
$slPath = & (Join-Path $Repo 'scripts\run_skylink.cmd') --check-install $home_ $slOverride
if ($LASTEXITCODE -eq 0) {
    Write-Host "  skylink       ready: $slPath (tools answer only while the game runs)" -ForegroundColor Green
} else {
    Write-Host '  skylink       not installed - optional, setup.cmd -SkyLink' -ForegroundColor Yellow
}
$dbOverride = [Environment]::GetEnvironmentVariable('DEVBENCH_BRIDGE_EXE', 'User')
$dbPath = & (Join-Path $Repo 'scripts\run_devbench.cmd') --check-install $home_ $dbOverride
if ($LASTEXITCODE -eq 0) {
    Write-Host "  devbench      ready: $dbPath (tools answer only while the game runs)" -ForegroundColor Green
} else {
    Write-Host '  devbench      not installed - optional, setup.cmd -DevBench' -ForegroundColor Yellow
}
$idaOverride = [Environment]::GetEnvironmentVariable('IDA_MCP_EXE', 'User')
$idaPath = & (Join-Path $Repo 'scripts\re\run_ida_mcp.cmd') --check-install $home_ $idaOverride
if ($LASTEXITCODE -eq 0) {
    Write-Host "  ida           ready: $idaPath (requires activated IDA Pro 9+)" -ForegroundColor Green
} else {
    Write-Host '  ida           not installed - optional, setup.cmd -Ida' -ForegroundColor Yellow
}
$repoVar = [Environment]::GetEnvironmentVariable('SKYRIM_TOOLS_REPO', 'User')
if (-not $repoVar) {
    Write-Host '  SKYRIM_TOOLS_REPO is not set: the skills will not find scripts/ - run setup.cmd' -ForegroundColor Yellow
} elseif ($repoVar.TrimEnd('\') -ne $Repo.TrimEnd('\')) {
    Write-Host "  note: SKYRIM_TOOLS_REPO points at $repoVar, this copy is $Repo" -ForegroundColor Yellow
}
Write-Host ''
Write-Host '  Full check of the machine: scripts\agents\doctor.ps1 -Fix' -ForegroundColor DarkGray
Write-Host ''
