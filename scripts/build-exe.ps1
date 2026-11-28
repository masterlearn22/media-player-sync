param(
    [string]$Version = "",
    [switch]$SkipInstaller
)

$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
$FrontendDir = Join-Path $RootDir "frontend"
$DesktopDir = Join-Path $RootDir "desktop"
$DesktopDistDir = Join-Path $DesktopDir "frontend\dist"
$ReleaseDir = Join-Path $RootDir "release"
$VersionFile = Join-Path $RootDir "VERSION"

if ([string]::IsNullOrWhiteSpace($Version)) {
    if (Test-Path $VersionFile) {
        $Version = (Get-Content -Raw $VersionFile).Trim()
    } else {
        $Version = "1.0.0"
    }
}
$Version = $Version.TrimStart("v")

# Keep productVersion in desktop/wails.json synced with requested version
$WailsJsonPath = Join-Path $DesktopDir "wails.json"
if (Test-Path $WailsJsonPath) {
    $WailsCfg = Get-Content -Raw $WailsJsonPath | ConvertFrom-Json
    $WailsCfg.info.productVersion = $Version
    $JsonOut = $WailsCfg | ConvertTo-Json -Depth 10
    [System.IO.File]::WriteAllText($WailsJsonPath, $JsonOut, [System.Text.UTF8Encoding]::new($false))
}

New-Item -ItemType Directory -Force -Path $ReleaseDir | Out-Null

Write-Host "[1/5] Building shared React frontend (v$Version)..." -ForegroundColor Cyan
$env:APP_VERSION = $Version
Push-Location $FrontendDir
try {
    & npm.cmd run build
    if ($LASTEXITCODE -ne 0) { throw "Frontend build failed with exit code $LASTEXITCODE" }
}
finally {
    Pop-Location
}

Write-Host "[2/5] Syncing frontend/dist into desktop/frontend/dist..." -ForegroundColor Cyan
if (Test-Path $DesktopDistDir) {
    Remove-Item -Recurse -Force $DesktopDistDir
}
New-Item -ItemType Directory -Force -Path $DesktopDistDir | Out-Null
Copy-Item -Recurse -Force (Join-Path $FrontendDir "dist\*") $DesktopDistDir

Write-Host "[3/5] Tidying Go modules in desktop/..." -ForegroundColor Cyan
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

    Write-Host "[4/5] Building Portable CineVault.exe (v$Version)..." -ForegroundColor Cyan
    & $WailsExe build -s -clean -platform windows/amd64
    if ($LASTEXITCODE -ne 0) { throw "wails portable build failed with exit code $LASTEXITCODE" }

    $PortableExe = Join-Path $DesktopDir "build\bin\CineVault.exe"
    if (-not (Test-Path $PortableExe)) {
        throw "Expected output binary missing: $PortableExe"
    }

    $ReleasePortableExe = Join-Path $ReleaseDir "CineVault-v$Version-windows-amd64-portable.exe"
    $ReleasePortableZip = Join-Path $ReleaseDir "CineVault-v$Version-windows-amd64-portable.zip"
    Copy-Item -Force $PortableExe $ReleasePortableExe
    if (Test-Path $ReleasePortableZip) { Remove-Item -Force $ReleasePortableZip }
    Compress-Archive -Path $PortableExe -DestinationPath $ReleasePortableZip

    $Makensis = Get-Command makensis -ErrorAction SilentlyContinue
    if (-not $SkipInstaller -and $Makensis) {
        Write-Host "[5/5] Building Windows Installer (NSIS Setup v$Version)..." -ForegroundColor Cyan
        & $WailsExe build -s -nsis -platform windows/amd64
        if ($LASTEXITCODE -ne 0) { throw "wails nsis installer build failed with exit code $LASTEXITCODE" }

        $InstallerExe = Get-ChildItem -Path (Join-Path $DesktopDir "build\bin") -Filter "*-installer.exe" | Select-Object -First 1
        if ($InstallerExe) {
            $ReleaseSetupExe = Join-Path $ReleaseDir "CineVault-v$Version-windows-amd64-setup.exe"
            Copy-Item -Force $InstallerExe.FullName $ReleaseSetupExe
            Write-Host "Installer ready: $ReleaseSetupExe" -ForegroundColor Green
        }
    } elseif (-not $SkipInstaller) {
        Write-Host "[5/5] Skipping NSIS Setup (makensis not found on PATH; Portable build complete)." -ForegroundColor Yellow
    }
}
finally {
    Pop-Location
}

Write-Host "Portable ready: $ReleasePortableExe" -ForegroundColor Green
Write-Host "Portable ZIP:   $ReleasePortableZip" -ForegroundColor Green
