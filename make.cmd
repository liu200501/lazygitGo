@echo off
setlocal EnableExtensions DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
where.exe go.exe >nul 2>&1 || (
    echo Install Go 1.27.5 from https://go.dev/dl/ and reopen your terminal.
    popd
    if "%~1"=="" if not defined CI pause
    exit /b 1
)
rem winmake.exe runs from the build cache, and Windows keeps a running program
rem from being deleted: the cache is emptied once winmake has ended.
if /I "%~1"=="clean-cache" if "%~2"=="" goto clean_cache
go.exe run ./scripts/winmake %*
set "result=%errorlevel%"
goto done
:clean_cache
go.exe run ./scripts/winmake clean
set "result=%errorlevel%"
if "%result%"=="0" (
    go.exe clean -cache
    if errorlevel 1 set "result=1"
)
:done
popd
if not "%result%"=="0" if "%~1"=="" if not defined CI pause
exit /b %result%
