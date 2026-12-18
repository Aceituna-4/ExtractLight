@echo off
setlocal
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
    echo ERROR: Go was not found.
    echo Install Go 1.25.5 or newer from https://go.dev/dl/
    pause
    exit /b 1
)

echo Checking Go version...
go version
if errorlevel 1 goto :error

if not exist dist mkdir dist

echo [1/5] Resolving dependencies and updating go.sum...
REM go mod download does not always add the sums required by new imports.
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
    echo ERROR: rsrc_windows_amd64.syso was not generated.
    goto :error
)

echo [4/5] Building the graphical installer for Windows x64...
REM Go may be installed as windows/386; set the x64 target explicitly.
REM The rsrc_windows_amd64.syso resource is only embedded in an amd64 build.
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
go build -trimpath -ldflags="-H windowsgui" -o "dist\ExtractLight-Setup.exe" .
if errorlevel 1 goto :error

echo [5/5] Done.
echo.
echo Installer: %CD%\dist\ExtractLight-Setup.exe
echo Running it opens the setup wizard.
echo.
pause
exit /b 0

:error
echo.
echo Could not build the installer. Check the messages above for dependency or build errors.
pause
exit /b 1
