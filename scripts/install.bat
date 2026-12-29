@echo off
setlocal
cd /d "%~dp0.." || exit /b 1

echo [1/3] Running tests...
go test ./... || goto :fail

echo [2/3] Running vet...
go vet ./... || goto :fail

echo [3/3] Installing burnmint...
go install ./cmd/burnmint || goto :fail

echo.
echo OK: burnmint installed.
where burnmint
pause
exit /b 0

:fail
echo.
echo FAILED! Exit code: %ERRORLEVEL%
pause
exit /b %ERRORLEVEL%