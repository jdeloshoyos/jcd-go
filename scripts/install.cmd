@echo off
rem Installs JCD for the current user by running install.ps1, without having to
rem change the PowerShell execution policy. PowerShell 7 is used when it is
rem installed, so that its profile gets the jcd function.
rem
rem Use "install.cmd /nopause" to return without waiting for a key.

setlocal EnableExtensions DisableDelayedExpansion
if not exist "%~dp0install.ps1" (
    echo Error: install.ps1 was not found. Extract the full ZIP first, then run install.cmd.
    if /i not "%~1"=="/nopause" pause
    endlocal & exit /b 1
)
set "_ps="
for %%p in (pwsh.exe) do set "_ps=%%~$PATH:p"
if not defined _ps set "_ps=%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe"

"%_ps%" -NoProfile -ExecutionPolicy Bypass -File "%~dp0install.ps1"
set "_rc=%ERRORLEVEL%"
if /i not "%~1"=="/nopause" pause
endlocal & exit /b %_rc%
