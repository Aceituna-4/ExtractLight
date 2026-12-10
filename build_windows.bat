@echo off
setlocal
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
    echo ERROR: No se encontro Go.
    echo Instala Go 1.24 o superior desde https://go.dev/dl/
    pause
    exit /b 1
)

echo Comprobando version de Go...
go version
if errorlevel 1 goto :error

if not exist dist mkdir dist

echo [1/5] Resolviendo dependencias y actualizando go.sum...
REM go mod download no crea siempre las sumas que faltan para imports nuevos.
REM tidy descarga y registra el modulo directo y sus dependencias transitivas.
go mod tidy
if errorlevel 1 goto :error

echo [2/5] Descargando dependencias verificadas...
go mod download
if errorlevel 1 goto :error

echo [3/5] Generando el icono y el manifiesto incrustados...
if exist rsrc_windows_amd64.syso del /q rsrc_windows_amd64.syso
go run ./tools/icon
if errorlevel 1 goto :error
REM winres.json fija el manifiesto (DPI de sistema, controles v6) y la version.
go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --arch amd64 --out rsrc
if errorlevel 1 goto :error

if not exist rsrc_windows_amd64.syso (
    echo ERROR: No se genero rsrc_windows_amd64.syso.
    goto :error
)

echo [4/5] Compilando el instalador grafico para Windows x64...
REM Go puede estar instalado como windows/386; fijamos explicitamente el destino x64.
REM El recurso rsrc_windows_amd64.syso solo se incrusta en una compilacion amd64.
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
go build -trimpath -ldflags="-H windowsgui" -o "dist\ExtractLight-Setup.exe" .
if errorlevel 1 goto :error

echo [5/5] Listo.
echo.
echo Instalador generado: %CD%\dist\ExtractLight-Setup.exe
echo Al ejecutarlo aparecera el asistente de instalacion.
echo.
pause
exit /b 0

:error
echo.
echo No se pudo generar el instalador. Revisa los mensajes anteriores: pueden indicar un error de dependencias o de compilacion.
pause
exit /b 1
