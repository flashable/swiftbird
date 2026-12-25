param(
    [string]$GradleFile = "apps\client-flutter\android\app\build.gradle.kts",
    [string]$ManifestFile = "apps\client-flutter\android\app\src\main\AndroidManifest.xml",
    [string]$BundleConfig = "apps\client-flutter\android\bundle-config-16k.json",
    [string]$ApkPath = "",
    [string]$AabPath = ""
)

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot

Write-Host "[Play-16K Audit] Checking static Gradle/Manifest/BundleConfig compliance..."
$gradle = Get-Content (Join-Path $repoRoot $GradleFile) -Raw
if ($gradle -notmatch "compileSdk\s*=\s*(3[6-9]|[4-9][0-9])") { throw "FAIL: compileSdk must be >= 36" }
if ($gradle -notmatch "targetSdk\s*=\s*(3[6-9]|[4-9][0-9])") { throw "FAIL: targetSdk must be >= 36" }
if ($gradle -notmatch "useLegacyPackaging\s*=\s*false") { throw "FAIL: jniLibs.useLegacyPackaging must be false" }

$manifest = Get-Content (Join-Path $repoRoot $ManifestFile) -Raw
if ($manifest -notmatch 'android:extractNativeLibs="false"') { throw 'FAIL: AndroidManifest.xml must set android:extractNativeLibs="false"' }

$bcfg = Get-Content (Join-Path $repoRoot $BundleConfig) -Raw | ConvertFrom-Json
if (-not $bcfg.optimizations.uncompressNativeLibraries.enabled -or $bcfg.optimizations.uncompressNativeLibraries.alignment -ne "PAGE_ALIGNMENT_16K") {
    throw "FAIL: bundle-config-16k.json must enable PAGE_ALIGNMENT_16K"
}
Write-Host "PASS: Static Android API >= 36 and 16KB page-alignment configs verified."

if ($ApkPath -and (Test-Path $ApkPath)) {
    Write-Host "[Play-16K Audit] Running zipalign -c -P 16 4 on $ApkPath..."
    zipalign -c -P 16 4 $ApkPath
    if ($LASTEXITCODE -ne 0) { throw "FAIL: APK failed 16KB zipalign check" }
    Write-Host "PASS: APK passed 16KB zipalign verification."
}

if ($AabPath -and (Test-Path $AabPath)) {
    Write-Host "[Play-16K Audit] Running bundletool validate on $AabPath..."
    bundletool validate --bundle=$AabPath
    if ($LASTEXITCODE -ne 0) { throw "FAIL: AAB failed bundletool validate" }
    Write-Host "PASS: AAB passed bundletool validate."
}
