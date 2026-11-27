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

$ProgId     = "CineVault.Video"
$Extensions = @(".mp4", ".mkv", ".avi", ".mov", ".webm", ".m4v", ".ts", ".m2ts")

if ($Uninstall) {
    Stop-Process -Name "CineVault" -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 500
    Remove-Item -Force -ErrorAction SilentlyContinue $StartMenuShortcut, $DesktopShortcut
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $InstallDir
    Remove-Item -Path $UninstallReg -Force -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue "HKCU:\Software\Classes\Applications\CineVault.exe"
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue "HKCU:\Software\Classes\$ProgId"
    foreach ($ext in $Extensions) {
        Remove-ItemProperty -Path "HKCU:\Software\Classes\$ext\OpenWithProgids" -Name $ProgId -ErrorAction SilentlyContinue
    }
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

# ── File Associations (Open With for video files) ────────────────────────────
# Register Applications\CineVault.exe so Windows shows it in "Open with"
$AppKey = "HKCU:\Software\Classes\Applications\CineVault.exe"
New-Item -Path "$AppKey\shell\open\command" -Force | Out-Null
Set-ItemProperty -Path "$AppKey\shell\open\command" -Name "(Default)" `
    -Value "`"$InstalledExe`" `"%1`""
New-Item -Path "$AppKey\SupportedTypes" -Force | Out-Null
foreach ($ext in $Extensions) {
    Set-ItemProperty -Path "$AppKey\SupportedTypes" -Name $ext -Value "" -Type String
}
Set-ItemProperty -Path $AppKey -Name "FriendlyAppName" -Value "CineVault" -Type String

# Register ProgID CineVault.Video
$ProgKey = "HKCU:\Software\Classes\$ProgId"
New-Item -Path $ProgKey -Force | Out-Null
Set-ItemProperty -Path $ProgKey -Name "(Default)" -Value "CineVault Video" -Type String
New-Item -Path "$ProgKey\DefaultIcon" -Force | Out-Null
Set-ItemProperty -Path "$ProgKey\DefaultIcon" -Name "(Default)" `
    -Value "`"$InstalledExe`",0" -Type String
New-Item -Path "$ProgKey\shell\open\command" -Force | Out-Null
Set-ItemProperty -Path "$ProgKey\shell\open\command" -Name "(Default)" `
    -Value "`"$InstalledExe`" `"%1`"" -Type String

# Associate each extension with the ProgID
foreach ($ext in $Extensions) {
    $extKey = "HKCU:\Software\Classes\$ext\OpenWithProgids"
    New-Item -Path $extKey -Force | Out-Null
    Set-ItemProperty -Path $extKey -Name $ProgId -Value ([byte[]]@()) -Type Binary
}

# Notify Windows Shell to refresh file associations immediately
$NativeSig = @"
[DllImport("shell32.dll")]
public static extern void SHChangeNotify(uint wEventId, uint uFlags, IntPtr dwItem1, IntPtr dwItem2);
"@
$NativeType = Add-Type -MemberDefinition $NativeSig -Name "Shell32" -Namespace "Win32" -PassThru
$NativeType::SHChangeNotify(0x08000000, 0x0000, [IntPtr]::Zero, [IntPtr]::Zero)

Write-Host "CineVault v$Version installed to: $InstalledExe" -ForegroundColor Green
Write-Host "Start Menu shortcut: $StartMenuShortcut" -ForegroundColor Green
Write-Host "Desktop shortcut:    $DesktopShortcut" -ForegroundColor Green
Write-Host "File associations registered for: $($Extensions -join ', ')" -ForegroundColor Cyan
