@echo off
setlocal

set "ROOT=%~dp0"

where go >nul 2>nul
if errorlevel 1 (
    echo Go was not found. Install Go and make sure it is on PATH.
    exit /b 1
)

where npm >nul 2>nul
if errorlevel 1 (
    echo npm was not found. Install Node.js and make sure npm is on PATH.
    exit /b 1
)

if not exist "%ROOT%frontend\node_modules" (
    echo Installing frontend dependencies...
    pushd "%ROOT%frontend"
    call npm ci
    if errorlevel 1 (
        popd
        exit /b 1
    )
    popd
)

echo Building frontend...
pushd "%ROOT%frontend"
call npm run build
if errorlevel 1 (
    popd
    exit /b 1
)
popd

echo Building FamilyFlix...
pushd "%ROOT%backend"
go build -trimpath -o familyflix.exe .
if errorlevel 1 (
    popd
    exit /b 1
)

echo Starting FamilyFlix at http://localhost:3000
familyflix.exe
popd
