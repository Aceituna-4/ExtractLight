@echo off
setlocal
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
    echo ERROR: Go was not found.
    echo Install Go 1.24 or later from https://go.dev/dl/
    pause
    exit /b 1
)

echo Checking the Go version...
go version
if errorlevel 1 goto :error

if not exist dist mkdir dist

echo [1/5] Resolving dependencies and updating go.sum...
REM go mod download does not always create missing sums for new imports.
REM tidy downloads and records the direct module and its transitive dependencies.
go mod tidy
if errorlevel 1 goto :error

echo [2/5] Downloading verified dependencies...
go mod download
if errorlevel 1 goto :error

echo [3/5] Generating the embedded icon and manifest...
if exist rsrc_windows_amd64.syso del /q rsrc_windows_amd64.syso
go run ./tools/icon
if errorlevel 1 goto :error
REM winres.json sets the manifest (system DPI, v6 controls) and the version.
go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --arch amd64 --out rsrc
if errorlevel 1 goto :error

if not exist rsrc_windows_amd64.syso (
    echo ERROR: Could not generate rsrc_windows_amd64.syso.
    goto :error
)

echo [4/5] Building the graphical installer for Windows x64...
REM Go may be installed as windows/386; the x64 target is set explicitly.
REM The rsrc_windows_amd64.syso resource is only embedded in an amd64 build.
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
go build -trimpath -ldflags="-H windowsgui" -o "dist\ExtractLight-Setup.exe" .
if errorlevel 1 goto :error

echo [5/5] Done.
echo.
echo Installer created: %CD%\dist\ExtractLight-Setup.exe
echo Running it opens the setup wizard.
echo.
pause
exit /b 0

:error
echo.
echo Could not create the installer. Check the messages above: they may point to a dependency or build error.
pause
exit /b 1
