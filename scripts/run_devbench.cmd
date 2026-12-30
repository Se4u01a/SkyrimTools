@echo off
rem DevBench stdio MCP bridge, for SkyrimTools (.mcp.json / skyrim-gateway). Installed by setup.cmd -DevBench:
rem   SKYRIM_TOOLS_HOME    install root       default %LOCALAPPDATA%\SkyrimTools
rem   DEVBENCH_BRIDGE_EXE  bridge override    default %SKYRIM_TOOLS_HOME%\devbench\devbench-bridge.exe
rem   DEVBENCH_GAME        runtime selector   default se (use vr for Skyrim VR)
rem --check-install [root] [bridge override] prints the resolved path without starting the bridge.
rem Live tools need Skyrim running through SKSE with the "DevBench" mod enabled in MO2.
setlocal
if "%~1"=="--check-install" if not "%~2"=="" set "SKYRIM_TOOLS_HOME=%~2"
if "%~1"=="--check-install" if not "%~3"=="" set "DEVBENCH_BRIDGE_EXE=%~3"
if not defined SKYRIM_TOOLS_HOME set "SKYRIM_TOOLS_HOME=%LOCALAPPDATA%\SkyrimTools"
if not defined DEVBENCH_GAME set "DEVBENCH_GAME=se"
set "DB_GAME_OK="
if /i "%DEVBENCH_GAME%"=="se" set "DB_GAME_OK=se"
if /i "%DEVBENCH_GAME%"=="vr" set "DB_GAME_OK=vr"
if not defined DB_GAME_OK (
    echo Invalid DEVBENCH_GAME value: must be "se" or "vr". 1>&2
    exit /b 1
)
set "DEVBENCH_GAME=%DB_GAME_OK%"
set "BRIDGE="
if defined DEVBENCH_BRIDGE_EXE if exist "%DEVBENCH_BRIDGE_EXE%" if not exist "%DEVBENCH_BRIDGE_EXE%\*" set "BRIDGE=%DEVBENCH_BRIDGE_EXE%"
for %%D in ("%SKYRIM_TOOLS_HOME%" "%LOCALAPPDATA%\SkyrimTools") do (
    if not defined BRIDGE if exist "%%~fD\devbench\devbench-bridge.exe" set "BRIDGE=%%~fD\devbench\devbench-bridge.exe"
)
if not defined BRIDGE goto missing
if "%~1"=="--check-install" (
    echo("%BRIDGE%"
    exit /b 0
)
"%BRIDGE%" --game "%DEVBENCH_GAME%" %*
exit /b %errorlevel%

:missing
if "%~1"=="--check-install" exit /b 1
echo DevBench not found under "%SKYRIM_TOOLS_HOME%\devbench". Optional: run setup.cmd -DevBench, then restart the client. 1>&2
exit /b 1
