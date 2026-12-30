@echo off
rem idalib-mcp (headless IDA Pro 9+ over MCP), for SkyrimTools / skyrim-gateway. Installed by setup.cmd -Ida:
rem   SKYRIM_TOOLS_HOME    install root        default %LOCALAPPDATA%\SkyrimTools
rem   SKYRIM_RE_DIR        RE workspace        default %SKYRIM_TOOLS_HOME%\re (fallback <repo>\re)
rem   IDA_MCP_EXE          idalib-mcp override optional explicit path to idalib-mcp.exe
rem --check-install [home] [override] prints the resolved idalib-mcp.exe path without starting the server.
rem Pass --http <args...> to run HTTP mode instead of --stdio.
setlocal
if "%~1"=="--check-install" if not "%~2"=="" set "SKYRIM_TOOLS_HOME=%~2"
if "%~1"=="--check-install" if not "%~3"=="" set "IDA_MCP_EXE=%~3"
if not defined SKYRIM_TOOLS_HOME set "SKYRIM_TOOLS_HOME=%LOCALAPPDATA%\SkyrimTools"
if not defined SKYRIM_RE_DIR set "SKYRIM_RE_DIR=%SKYRIM_TOOLS_HOME%\re"
for %%I in ("%~dp0..\..") do set "REPO_RE=%%~fI\re"
set "IDA_MCP="
if defined IDA_MCP_EXE if exist "%IDA_MCP_EXE%" set "IDA_MCP=%IDA_MCP_EXE%"
if not defined IDA_MCP if exist "%SKYRIM_TOOLS_HOME%\ida-mcp\venv\Scripts\idalib-mcp.exe" set "IDA_MCP=%SKYRIM_TOOLS_HOME%\ida-mcp\venv\Scripts\idalib-mcp.exe"
if not defined IDA_MCP if exist "%SKYRIM_RE_DIR%\ida-venv\Scripts\idalib-mcp.exe" set "IDA_MCP=%SKYRIM_RE_DIR%\ida-venv\Scripts\idalib-mcp.exe"
if not defined IDA_MCP if exist "%REPO_RE%\ida-venv\Scripts\idalib-mcp.exe" set "IDA_MCP=%REPO_RE%\ida-venv\Scripts\idalib-mcp.exe"
if not defined IDA_MCP if exist "%SKYRIM_RE_DIR%\venv\Scripts\idalib-mcp.exe" set "IDA_MCP=%SKYRIM_RE_DIR%\venv\Scripts\idalib-mcp.exe"
if not defined IDA_MCP if exist "%REPO_RE%\venv\Scripts\idalib-mcp.exe" set "IDA_MCP=%REPO_RE%\venv\Scripts\idalib-mcp.exe"
if not defined IDA_MCP goto missing
if "%~1"=="--check-install" (
    echo("%IDA_MCP%"
    exit /b 0
)
set "IDA_CFG="
if defined IDAUSR (
    for %%P in ("%IDAUSR:;=" "%") do if not defined IDA_CFG if exist "%%~P\ida-config.json" set "IDA_CFG=%%~P\ida-config.json"
    if not defined IDA_CFG set "IDA_CFG=%IDAUSR%\ida-config.json"
) else (
    set "IDA_CFG=%APPDATA%\Hex-Rays\IDA Pro\ida-config.json"
)
if not exist "%IDA_CFG%" (
    echo idalib is not activated - missing "%IDA_CFG%". Run: setup.cmd -Ida 1>&2
    exit /b 1
)
if /I "%~1"=="--http" (
    shift
    set "IDA_HTTP_ARGS="
    goto collect_http
)
"%IDA_MCP%" --stdio %*
exit /b %errorlevel%

:collect_http
if "%~1"=="" (
    "%IDA_MCP%" %IDA_HTTP_ARGS%
    exit /b %errorlevel%
)
set "IDA_HTTP_ARGS=%IDA_HTTP_ARGS% "%~1""
shift
goto collect_http

:missing
if "%~1"=="--check-install" exit /b 1
echo IDA Pro MCP not found under "%SKYRIM_TOOLS_HOME%\ida-mcp". Optional (requires licensed IDA Pro 9+): run setup.cmd -Ida, then restart the client. 1>&2
exit /b 1
