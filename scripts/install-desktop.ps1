param(
    [switch]$Uninstall
)

$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
$SourceExe = Join-Path $RootDir "desktop\build\bin\CineVault.exe"
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\CineVault"
$InstalledExe = Join-Path $InstallDir "CineVault.exe"
$StartMenuShortcut = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\CineVault.lnk"
$DesktopShortcut = Join-Path ([Environment]::GetFolderPath("Desktop")) "CineVault.lnk"
$UninstallReg = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\CineVault"

if ($Uninstall) {
    Stop-Process -Name "CineVault" -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 500
    Remove-Item -Force -ErrorAction SilentlyContinue $StartMenuShortcut, $DesktopShortcut
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $InstallDir
    Remove-Item -Path $UninstallReg -Force -ErrorAction SilentlyContinue
    Write-Host "CineVault uninstalled cleanly." -ForegroundColor Yellow
    exit 0
}

if (-not (Test-Path $SourceExe)) {
    throw "CineVault.exe not found at $SourceExe. Run scripts/build-exe.ps1 first."
}

$Version = "1.0.0"
$VersionFile = Join-Path $RootDir "VERSION"
if (Test-Path $VersionFile) {
    $Version = (Get-Content -Raw $VersionFile).Trim()
}

Stop-Process -Name "CineVault" -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 500

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item -Force $SourceExe $InstalledExe

$WshShell = New-Object -ComObject WScript.Shell
foreach ($LinkPath in @($StartMenuShortcut, $DesktopShortcut)) {
    $Shortcut = $WshShell.CreateShortcut($LinkPath)
    $Shortcut.TargetPath = $InstalledExe
    $Shortcut.WorkingDirectory = $InstallDir
    $Shortcut.Description = "CineVault Local Media Server & Video Player"
    $Shortcut.IconLocation = "$InstalledExe,0"
    $Shortcut.Save()
}

New-Item -Path $UninstallReg -Force | Out-Null
Set-ItemProperty -Path $UninstallReg -Name "DisplayName" -Value "CineVault"
Set-ItemProperty -Path $UninstallReg -Name "DisplayVersion" -Value $Version
Set-ItemProperty -Path $UninstallReg -Name "Publisher" -Value "CineVault"
Set-ItemProperty -Path $UninstallReg -Name "InstallLocation" -Value $InstallDir
Set-ItemProperty -Path $UninstallReg -Name "DisplayIcon" -Value $InstalledExe
Set-ItemProperty -Path $UninstallReg -Name "UninstallString" -Value "powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$PSCommandPath`" -Uninstall"

Write-Host "CineVault v$Version installed to: $InstalledExe" -ForegroundColor Green
Write-Host "Start Menu shortcut: $StartMenuShortcut" -ForegroundColor Green
Write-Host "Desktop shortcut:    $DesktopShortcut" -ForegroundColor Green
