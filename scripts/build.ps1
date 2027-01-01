param(
    [ValidatePattern('^v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?$')]
    [string]$Version = 'v1.0.4',
    [ValidateSet('windows-x64', 'macos-x64', 'macos-arm64', 'linux-x64', 'linux-arm64')]
    [string]$Target = 'windows-x64',
    [ValidatePattern('^[0-9a-fA-F]{40}$')]
    [string]$SigningThumbprint,
    [uri]$TimestampServer,
    [string]$Go = 'go'
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$platforms = @{
    'windows-x64' = @('windows', 'amd64', 'StatHop.exe')
    'macos-x64'   = @('darwin', 'amd64', 'stathop')
    'macos-arm64' = @('darwin', 'arm64', 'stathop')
    'linux-x64'   = @('linux', 'amd64', 'stathop')
    'linux-arm64' = @('linux', 'arm64', 'stathop')
}
$goOS, $goArch, $fileName = $platforms[$Target]
$buildEnvironment = @{
    GOOS = $goOS
    GOARCH = $goArch
    GOAMD64 = 'v1'
    GOARM64 = 'v8.0'
    CGO_ENABLED = '0'
}
$previousEnvironment = @{}
foreach ($key in $buildEnvironment.Keys) {
    $previousEnvironment[$key] = [Environment]::GetEnvironmentVariable($key, 'Process')
}

Push-Location (Join-Path $PSScriptRoot '..')
try {
    $hostOS, $hostArch = & $Go env GOHOSTOS GOHOSTARCH
    if ($goOS -eq 'windows' -and "$hostOS/$hostArch" -ne 'windows/amd64') {
        throw 'Generate the Windows release on Windows with an x64 Go toolchain.'
    }
    foreach ($key in $buildEnvironment.Keys) {
        [Environment]::SetEnvironmentVariable($key, $buildEnvironment[$key], 'Process')
    }

    $buildDir = "dist/$Version"
    if ($goOS -eq 'windows') {
        & $Go generate ./cmd/stathop
        $linkFlags = '-H=windowsgui -s -w'
    } else {
        $buildDir = "$buildDir/$Target"
        $linkFlags = '-s -w'
    }
    $linkFlags += " -X stathop/internal/updates.Version=$Version"
    New-Item -ItemType Directory -Path $buildDir -Force | Out-Null
    $executable = "$buildDir/$fileName"
    $package = $executable
    if ($goOS -eq 'darwin') {
        $package = "$buildDir/StatHop.app"
        $executable = "$package/Contents/MacOS/$fileName"
        New-Item -ItemType Directory -Path "$package/Contents/MacOS" -Force | Out-Null
        $bundleVersion = $Version.Substring(1).Split('-')[0]
        (Get-Content -LiteralPath 'scripts/macos/Info.plist' -Raw).Replace('@VERSION@', $bundleVersion) |
            Set-Content -LiteralPath "$package/Contents/Info.plist" -Encoding utf8
        $resources = (New-Item -ItemType Directory -Path "$package/Contents/Resources" -Force).FullName
        Copy-Item -LiteralPath 'scripts/macos/StatHop.icns' -Destination $resources
    }
    & $Go build -trimpath -buildvcs=false -ldflags $linkFlags -o $executable ./cmd/stathop

    if ($SigningThumbprint -and $goOS -eq 'windows') {
        $certificate = Get-Item -LiteralPath "Cert:\CurrentUser\My\$SigningThumbprint" -ErrorAction Stop
        $sign = @{ FilePath = $executable; Certificate = $certificate; HashAlgorithm = 'SHA256' }
        if ($TimestampServer) { $sign.TimestampServer = $TimestampServer.AbsoluteUri }
        $signature = Set-AuthenticodeSignature @sign
        if ($signature.Status -ne 'Valid') { throw "Windows signature verification failed: $($signature.Status)" }
    }

    $notices = "$buildDir/THIRD-PARTY-NOTICES.txt"
    $goRoot = & $Go env GOROOT
    # Include licenses from modules used only on other targets, even on a fresh checkout.
    & $Go mod download all
    $modules = & $Go list -m -f '{{if not .Main}}{{.Path}}|{{.Dir}}{{end}}' all
    $sources = @("Go toolchain|$goRoot") + @($modules | Where-Object { $_ })
    $content = foreach ($source in $sources) {
        $name, $directory = $source -split '\|', 2
        $licenseFiles = Get-ChildItem -LiteralPath $directory -File |
            Where-Object { $_.Name -match '^(LICENSE|COPYING|NOTICE|PATENTS)(\.|$)' }
        if (-not $licenseFiles) { throw "No license found for $name" }
        foreach ($file in $licenseFiles) {
            "=== $name / $($file.Name) ==="
            Get-Content -LiteralPath $file.FullName -Raw
            ''
        }
    }
    $vendor = Join-Path $goRoot 'src/vendor'
    $vendorNotices = if (Test-Path -LiteralPath $vendor) {
        foreach ($file in Get-ChildItem -LiteralPath $vendor -File -Recurse |
                Where-Object { $_.Name -in 'LICENSE', 'PATENTS' }) {
            $relative = [IO.Path]::GetRelativePath($goRoot, $file.FullName)
            "=== Go toolchain / $relative ==="
            Get-Content -LiteralPath $file.FullName -Raw
            ''
        }
    }
    $scannerNotices = @(
        '=== pdf-lib 1.17.1 / LICENSE.md ==='
        (Get-Content -LiteralPath 'internal/receiver/web/vendor/pdf-lib-1.17.1/LICENSE.md' -Raw)
        ''
    )
    $hashNotices = @(
        '=== js-sha256 0.11.1 / LICENSE.txt ==='
        (Get-Content -LiteralPath 'internal/receiver/web/vendor/js-sha256-0.11.1/LICENSE.txt' -Raw)
        ''
    )
    $dnsNotice = Get-Content -LiteralPath 'internal/adblock/ADAWAY-NOTICE.txt' -Raw
    $signingNotice = @(
        '=== TweetNaCl.js 1.0.3 / LICENSE ==='
        (Get-Content -LiteralPath 'internal/receiver/web/vendor/tweetnacl-1.0.3/LICENSE' -Raw)
        ''
    )
    $ocrNotices = foreach ($file in Get-ChildItem -LiteralPath 'internal/receiver/web/vendor/tesseract-ocr-7.0.0' -File |
            Where-Object { $_.Name -match '^LICENSE-|\.LICENSE\.txt$' } | Sort-Object Name) {
        "=== Vietnamese OCR / $($file.Name) ==="
        Get-Content -LiteralPath $file.FullName -Raw
        ''
    }
    ($content + $vendorNotices + $scannerNotices + $ocrNotices + $hashNotices + $dnsNotice + $signingNotice) | Set-Content -LiteralPath $notices -Encoding utf8

    $archive = "dist/StatHop-$Version-$Target.zip"
    # Stage the public guides separately so local drafts stay out of the ZIP.
    $stagingRoot = (New-Item -ItemType Directory -Path '.build/package-docs' -Force).FullName
    $staging = New-Item -ItemType Directory -Path (Join-Path $stagingRoot ([Guid]::NewGuid().ToString('N')))
    try {
        $documentation = @(
            'advanced.md'
            'images/logo.png'
            'vps.md'
            'vps.vi.md'
            'images/vps/form-en.png'
            'images/vps/form-vi.png'
            'images/vps/connected-en.png'
            'images/vps/connected-vi.png'
        )
        $documentation += @(Get-ChildItem -LiteralPath 'docs/images/screens' -File -Filter '*.png' |
            ForEach-Object { "images/screens/$($_.Name)" })
        $documentation += @(Get-ChildItem -LiteralPath 'docs/releases' -File -Filter 'v*.md' |
            ForEach-Object { "releases/$($_.Name)" })
        $packagedDocs = Join-Path $staging.FullName 'docs'
        foreach ($relative in $documentation) {
            $destination = Join-Path $packagedDocs $relative
            New-Item -ItemType Directory -Path (Split-Path -Parent $destination) -Force | Out-Null
            Copy-Item -LiteralPath (Join-Path 'docs' $relative) -Destination $destination
        }
        $files = @($package, $notices, 'LICENSE', 'README.md', $packagedDocs)
        if ($goOS -eq 'windows') {
            $extension = (New-Item -ItemType Directory -Path (Join-Path $staging.FullName 'youtube-filter')).FullName
            $previewExtension = (New-Item -ItemType Directory -Path (Join-Path $buildDir 'youtube-filter') -Force).FullName
            foreach ($file in @('manifest.json', 'ad-rules.json', 'youtube.css', 'player.js', '_locales')) {
                $source = Join-Path 'extensions/chrome/youtube-filter' $file
                Copy-Item -LiteralPath $source -Destination $extension -Recurse -Force
                Copy-Item -LiteralPath $source -Destination $previewExtension -Recurse -Force
            }
            $files += $extension
        }
        if ($goOS -eq 'darwin') {
            $env:GOOS = $hostOS
            $env:GOARCH = $hostArch
            & $Go run ./scripts/package-macos.go $archive @files
        } else {
            Compress-Archive -LiteralPath $files -DestinationPath $archive -Force
        }
    } finally {
        $resolved = (Resolve-Path -LiteralPath $staging.FullName).ProviderPath
        if ((Split-Path -Parent $resolved) -eq $stagingRoot) {
            Remove-Item -LiteralPath $resolved -Recurse -Force
        }
    }
    $hash = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $(Split-Path -Leaf $archive)" | Set-Content -LiteralPath "$archive.sha256" -Encoding ascii
    Get-Item -LiteralPath $executable, $archive, "$archive.sha256" |
        Select-Object FullName, Length
} finally {
    foreach ($key in $previousEnvironment.Keys) {
        [Environment]::SetEnvironmentVariable($key, $previousEnvironment[$key], 'Process')
    }
    Pop-Location
}
