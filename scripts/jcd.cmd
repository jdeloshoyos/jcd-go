@echo off
rem jcd.cmd - change the cmd.exe directory using the jcd terminal navigator.
rem
rem Usage:
rem   jcd [directory]
rem
rem jcd renders its interface on stderr. On exit it prints a banner and the
rem final directory to stdout, as UTF-8. --help and --version print an
rem "Information" line first, then text to show. Keep that marker in sync with
rem internal/cli.ModeInfo in the Go code.
rem
rem Every program is called by its full path, because cmd.exe searches the
rem current directory first. Set JCD_BIN to override the executable.

setlocal EnableExtensions DisableDelayedExpansion
set "_sys=%SystemRoot%\System32"

set "_bin=%~dp0jcd_bin.exe"
if exist "%_bin%" goto found
set "_bin="
for %%p in (jcd_bin.exe) do set "_bin=%%~$PATH:p"
:found
if defined JCD_BIN set "_bin=%JCD_BIN%"
if not defined _bin (
    echo jcd: jcd_bin.exe was not found>&2
    endlocal & exit /b 1
)

:pick
set "_out=%TEMP%\jcd-%RANDOM%%RANDOM%.tmp"
if exist "%_out%" goto pick

"%_bin%" %* >"%_out%"
set "_rc=%ERRORLEVEL%"
if not "%_rc%"=="0" goto done

rem Read the result as UTF-8, then restore the code page. The number follows
rem the colon in every language ("Active code page: 850").
set "_cp="
for /f "tokens=2 delims=:." %%c in ('%_sys%\chcp.com') do set "_cp=%%c"
if defined _cp set "_cp=%_cp: =%"
"%_sys%\chcp.com" 65001 >nul

set "_first="
set "_last="
for /f "usebackq delims=" %%l in ("%_out%") do (
    if not defined _first set "_first=%%l"
    set "_last=%%l"
)
rem No output: the session was canceled.
if not defined _first goto restore
if "%_first%"=="Information" goto info
if not "%_first%"=="%_last%" echo %_first%
if "%_last:~0,2%"=="\\" goto unc

rem endlocal restores the directory, so change it afterwards. The loop variable
rem carries the path across, with every special character intact.
if defined _cp "%_sys%\chcp.com" %_cp% >nul
del "%_out%" >nul 2>&1
for /f "delims=" %%d in ("%_last%") do (
    endlocal
    if not exist "%%d\" (
        echo jcd: '%%d' is not a valid directory>&2
        exit /b 1
    )
    echo Changing current directory to %%d
    cd /d "%%d" || exit /b 1
)
exit /b 0

:unc
for /f "delims=" %%d in ("%_last%") do echo jcd: cmd.exe cannot change to the network path '%%d'>&2
set "_rc=1"
goto restore

:info
rem findstr numbers the lines, because for /f skips blank ones.
for /f "skip=1 tokens=1* delims=:" %%a in ('%_sys%\findstr.exe /n "^" "%_out%"') do echo(%%b

:restore
if defined _cp "%_sys%\chcp.com" %_cp% >nul
:done
del "%_out%" >nul 2>&1
endlocal & exit /b %_rc%
