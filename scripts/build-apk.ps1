$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
$FrontendDir = Join-Path $RootDir "frontend"
$AndroidDir = Join-Path $FrontendDir "android"

# Auto-detect JAVA_HOME if not set
if (-not $env:JAVA_HOME) {
    $JavacCmd = Get-Command javac -ErrorAction SilentlyContinue
    if ($JavacCmd) {
        $env:JAVA_HOME = Split-Path -Parent (Split-Path -Parent $JavacCmd.Source)
    }
}
if (-not $env:JAVA_HOME -or -not (Test-Path $env:JAVA_HOME)) {
    throw "JDK 17+ is required. Set JAVA_HOME or install Temurin JDK 17."
}

# Auto-detect Android SDK
$SdkCandidates = @(
    $env:ANDROID_HOME,
    $env:ANDROID_SDK_ROOT,
    (Join-Path $env:LOCALAPPDATA "Android\Sdk"),
    (Join-Path $env:USERPROFILE "scoop\apps\android-clt\current"),
    "C:\Android\Sdk"
) | Where-Object { $_ -and (Test-Path $_) }

$SdkDir = $SdkCandidates | Select-Object -First 1
if (-not $SdkDir) {
    throw "Android SDK not found. Install Android Command-Line Tools and set ANDROID_HOME."
}
$env:ANDROID_HOME = $SdkDir
$env:ANDROID_SDK_ROOT = $SdkDir

Write-Host "Using JAVA_HOME=$env:JAVA_HOME" -ForegroundColor DarkGray
Write-Host "Using ANDROID_HOME=$env:ANDROID_HOME" -ForegroundColor DarkGray

Write-Host "[1/4] Building shared React frontend..." -ForegroundColor Cyan
Push-Location $FrontendDir
try {
    & npm.cmd run build
    if ($LASTEXITCODE -ne 0) { throw "Frontend build failed with exit code $LASTEXITCODE" }

    if (-not (Test-Path $AndroidDir)) {
        Write-Host "[2/4] Initializing Capacitor Android project..." -ForegroundColor Cyan
        & npx.cmd cap add android
        if ($LASTEXITCODE -ne 0) { throw "npx cap add android failed with exit code $LASTEXITCODE" }
    } else {
        Write-Host "[2/4] Syncing Capacitor Android project..." -ForegroundColor Cyan
    }

    & npx.cmd cap sync android
    if ($LASTEXITCODE -ne 0) { throw "npx cap sync android failed with exit code $LASTEXITCODE" }
}
finally {
    Pop-Location
}

# Ensure AndroidManifest.xml retains cleartext LAN streaming & storage permissions
$ManifestPath = Join-Path $AndroidDir "app\src\main\AndroidManifest.xml"
$ManifestContent = Get-Content -Raw $ManifestPath
$Changed = $false
if ($ManifestContent -notmatch 'android:usesCleartextTraffic="true"') {
    $ManifestContent = $ManifestContent -replace '<application\s+', "<application`r`n        android:usesCleartextTraffic=`"true`" "
    $Changed = $true
}
foreach ($Perm in @(
    'android.permission.ACCESS_NETWORK_STATE',
    'android.permission.ACCESS_WIFI_STATE',
    'android.permission.READ_MEDIA_VIDEO'
)) {
    if ($ManifestContent -notmatch [regex]::Escape($Perm)) {
        $ManifestContent = $ManifestContent -replace '</manifest>', "    <uses-permission android:name=`"$Perm`" />`r`n</manifest>"
        $Changed = $true
    }
}
if ($Changed) {
    Set-Content -Path $ManifestPath -Value $ManifestContent -Encoding UTF8
}

# Write local.properties for Gradle so sdk.dir is always valid
$EscapedSdk = $SdkDir.Replace('\', '\\').Replace(':', '\:')
Set-Content -Path (Join-Path $AndroidDir "local.properties") -Value "sdk.dir=$EscapedSdk" -Encoding ASCII

Write-Host "[3/4] Compiling debug APK via Gradle CLI..." -ForegroundColor Cyan
Push-Location $AndroidDir
try {
    & .\gradlew.bat assembleDebug --no-daemon
    if ($LASTEXITCODE -ne 0) { throw "Gradle assembleDebug failed with exit code $LASTEXITCODE" }
}
finally {
    Pop-Location
}

Write-Host "[4/4] Locating generated APK..." -ForegroundColor Cyan
$ApkDir = Join-Path $AndroidDir "app\build\outputs\apk\debug"
$BuiltApk = Get-ChildItem -Path $ApkDir -Filter "*.apk" | Select-Object -First 1
if (-not $BuiltApk) {
    throw "No APK generated under $ApkDir"
}

$TargetApk = Join-Path $ApkDir "CineVault-debug.apk"
if ($BuiltApk.FullName -ne $TargetApk) {
    Copy-Item -Force $BuiltApk.FullName $TargetApk
}

Write-Host "Build succeeded: $TargetApk" -ForegroundColor Green
