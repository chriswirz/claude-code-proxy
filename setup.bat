@echo off
setlocal enabledelayedexpansion

echo Claude Code Proxy Setup
echo =======================
echo.

REM Check if Go is installed
go version >nul 2>&1
if errorlevel 1 (
    echo Error: Go is not installed
    echo Please install Go 1.21 or later from https://golang.org/doc/install
    exit /b 1
)

echo [OK] Go is installed
for /f "tokens=*" %%i in ('go version') do echo %%i
echo.

REM Build the binary
echo Building proxy...
go build -o claude-proxy.exe .
if errorlevel 1 (
    echo [ERROR] Build failed
    exit /b 1
)
echo [OK] Build successful
echo.

REM Check configuration
if not exist "config.json" (
    echo [WARNING] config.json not found, creating default...
    (
        echo {
        echo   "proxy": {
        echo     "listen_addr": "127.0.0.1",
        echo     "listen_port": 8080,
        echo     "upstream_url": "http://10.10.0.200:11434",
        echo     "request_timeout_seconds": 300,
        echo     "idle_timeout_seconds": 90
        echo   },
        echo   "logging": {
        echo     "level": "info",
        echo     "format": "json"
        echo   },
        echo   "transform": {
        echo     "enabled": true,
        echo     "claude_api_key_required": false,
        echo     "pass_through_auth_headers": false
        echo   },
        echo   "routes": {
        echo     "/v1/messages": "/v1/chat/completions",
        echo     "/v1/models": "/v1/models"
        echo   }
        echo }
    ) > config.json
    echo [OK] config.json created
) else (
    echo [OK] config.json exists
)
echo.

echo Setup complete! Next steps:
echo.
echo 1. Run now:  claude-proxy.exe
echo 2. Docker:   docker build -t claude-proxy .
echo.
echo Configuration file: config.json
echo Ready to start!
echo.

pause
