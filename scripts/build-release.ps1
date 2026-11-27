param(
    [string]$Version = ""
)

$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
$VersionFile = Join-Path $RootDir "VERSION"
$ReleaseDir = Join-Path $RootDir "release"

if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = (Get-Content -Raw $VersionFile).Trim()
}
$Version = $Version.TrimStart("v")

# Persist VERSION file so repo stays synced with released version
Set-Content -Path $VersionFile -Value "$Version`n" -NoNewline -Encoding ASCII

Write-Host "=== Building CineVault v$Version Release Artifacts ===" -ForegroundColor Cyan
& powershell -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot "build-exe.ps1") -Version $Version
if ($LASTEXITCODE -ne 0) { throw "Windows build failed" }

& powershell -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot "build-apk.ps1") -Version $Version
if ($LASTEXITCODE -ne 0) { throw "Android build failed" }

Write-Host "Generating SHA256SUMS.txt..." -ForegroundColor Cyan
$ChecksumsPath = Join-Path $ReleaseDir "SHA256SUMS.txt"
$Files = Get-ChildItem -Path $ReleaseDir -File | Where-Object { $_.Name -ne "SHA256SUMS.txt" }
$Lines = foreach ($f in $Files) {
    $h = (Get-FileHash -Path $f.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    "$h  $($f.Name)"
}
Set-Content -Path $ChecksumsPath -Value $Lines -Encoding ASCII

Write-Host "`nAll v$Version artifacts generated in $ReleaseDir :" -ForegroundColor Green
Get-ChildItem -Path $ReleaseDir | Select-Object Name, Length | Format-Table -AutoSize
