$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
$FrontendDir = Join-Path $RootDir "frontend"
$DesktopDir = Join-Path $RootDir "desktop"
$DesktopDistDir = Join-Path $DesktopDir "frontend\dist"

Write-Host "[1/4] Building shared React frontend..." -ForegroundColor Cyan
Push-Location $FrontendDir
try {
    & npm.cmd run build
    if ($LASTEXITCODE -ne 0) { throw "Frontend build failed with exit code $LASTEXITCODE" }
}
finally {
    Pop-Location
}

Write-Host "[2/4] Syncing frontend/dist into desktop/frontend/dist..." -ForegroundColor Cyan
if (Test-Path $DesktopDistDir) {
    Remove-Item -Recurse -Force $DesktopDistDir
}
New-Item -ItemType Directory -Force -Path $DesktopDistDir | Out-Null
Copy-Item -Recurse -Force (Join-Path $FrontendDir "dist\*") $DesktopDistDir

Write-Host "[3/4] Tidying Go modules in desktop/..." -ForegroundColor Cyan
Push-Location $DesktopDir
try {
    & go mod tidy
    if ($LASTEXITCODE -ne 0) { throw "go mod tidy failed with exit code $LASTEXITCODE" }

    $GoBin = Join-Path (go env GOPATH) "bin"
    $WailsExe = Join-Path $GoBin "wails.exe"
    if (-not (Test-Path $WailsExe)) {
        $Cmd = Get-Command wails -ErrorAction SilentlyContinue
        if ($Cmd) { $WailsExe = $Cmd.Source }
    }
    if (-not (Test-Path $WailsExe)) {
        throw "wails CLI not found. Install via: go install github.com/wailsapp/wails/v2/cmd/wails@latest"
    }

    Write-Host "[4/4] Building CineVault.exe via Wails v2..." -ForegroundColor Cyan
    & $WailsExe build -s -clean -platform windows/amd64
    if ($LASTEXITCODE -ne 0) { throw "wails build failed with exit code $LASTEXITCODE" }
}
finally {
    Pop-Location
}

$OutputExe = Join-Path $DesktopDir "build\bin\CineVault.exe"
if (-not (Test-Path $OutputExe)) {
    throw "Expected output binary missing: $OutputExe"
}

Write-Host "Build succeeded: $OutputExe" -ForegroundColor Green
