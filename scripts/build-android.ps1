param(
    [string]$AndroidSdk = $env:ANDROID_HOME,
    [string]$Jdk = $env:JAVA_HOME,
    [string]$BuildToolsVersion = '36.1.0',
    [string]$OutputDirectory
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if (-not $AndroidSdk) { $AndroidSdk = $env:ANDROID_SDK_ROOT }
if (-not $AndroidSdk -and $IsWindows) { $AndroidSdk = Join-Path $env:LOCALAPPDATA 'Android/Sdk' }
if (-not $AndroidSdk) { throw 'Set ANDROID_HOME or pass -AndroidSdk.' }

$suffix = if ($IsWindows) { '.exe' } else { '' }
$java = if ($Jdk) { Join-Path $Jdk "bin/java$suffix" } else { 'java' }
$javac = if ($Jdk) { Join-Path $Jdk "bin/javac$suffix" } else { 'javac' }
$jar = if ($Jdk) { Join-Path $Jdk "bin/jar$suffix" } else { 'jar' }
$keytool = if ($Jdk) { Join-Path $Jdk "bin/keytool$suffix" } else { 'keytool' }
$androidJar = Join-Path $AndroidSdk 'platforms/android-36/android.jar'
$tools = Join-Path $AndroidSdk "build-tools/$BuildToolsVersion"
$aapt2 = Join-Path $tools "aapt2$suffix"
$zipalign = Join-Path $tools "zipalign$suffix"
$d8 = Join-Path $tools 'lib/d8.jar'
$apksigner = Join-Path $tools 'lib/apksigner.jar'
foreach ($file in @($androidJar, $aapt2, $zipalign, $d8, $apksigner)) {
    if (-not (Test-Path -LiteralPath $file -PathType Leaf)) { throw "Missing Android SDK file: $file" }
}

$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$source = Join-Path $root 'mobile/android'
$cache = (New-Item -ItemType Directory -Path (Join-Path $root '.build/android') -Force).FullName
if (!$OutputDirectory) { $OutputDirectory = Join-Path $root 'dist' }
$output = (New-Item -ItemType Directory -Path $OutputDirectory -Force).FullName
$scratch = (New-Item -ItemType Directory -Path (Join-Path $cache ([guid]::NewGuid().ToString('N')))).FullName
try {
    $generated = (New-Item -ItemType Directory -Path (Join-Path $scratch 'generated')).FullName
    $compiled = (New-Item -ItemType Directory -Path (Join-Path $scratch 'compiled')).FullName
    $dex = (New-Item -ItemType Directory -Path (Join-Path $scratch 'dex')).FullName
    $resources = Join-Path $scratch 'resources.zip'
    $classes = Join-Path $scratch 'classes.jar'
    $raw = Join-Path $scratch 'raw.apk'
    $aligned = Join-Path $scratch 'aligned.apk'
    $apk = Join-Path $output 'StatHop-Android-debug.apk'
    $key = Join-Path $cache 'debug.p12'

    & $aapt2 compile --dir (Join-Path $source 'res') -o $resources
    & $aapt2 link -I $androidJar --manifest (Join-Path $source 'AndroidManifest.xml') `
        --min-sdk-version 23 --target-sdk-version 36 --version-code 1 --version-name '0.1.0' `
        --java $generated -o $raw $resources
    $sources = Get-ChildItem -LiteralPath (Join-Path $source 'src'), $generated -Filter '*.java' -Recurse -File |
        Select-Object -ExpandProperty FullName
    & $javac --release 8 -encoding UTF-8 -classpath $androidJar -d $compiled @sources
    & $jar cf $classes -C $compiled .
    & $java -cp $d8 com.android.tools.r8.D8 --min-api 23 --lib $androidJar --output $dex $classes
    & $jar uf $raw -C $dex classes.dex
    & $zipalign -f 4 $raw $aligned

    if (-not (Test-Path -LiteralPath $key)) {
        & $keytool -genkeypair -keystore $key -storetype PKCS12 -storepass android -keypass android `
            -alias androiddebugkey -dname 'CN=SyncVoice Android Debug' -keyalg RSA -keysize 2048 -validity 10000
    }
    & $java -jar $apksigner sign --ks $key --ks-key-alias androiddebugkey --ks-pass pass:android `
        --key-pass pass:android --v4-signing-enabled false --out $apk $aligned
    & $java -jar $apksigner verify $apk
    Get-Item -LiteralPath $apk | Select-Object FullName, Length
} finally {
    $scratchPath = (Resolve-Path -LiteralPath $scratch).Path
    $cachePath = (Resolve-Path -LiteralPath $cache).Path
    if ([IO.Path]::GetDirectoryName($scratchPath) -eq $cachePath) {
        Remove-Item -LiteralPath $scratchPath -Recurse -Force
    }
}
