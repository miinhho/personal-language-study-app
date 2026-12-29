# Sign only after the release build, without giving Gradle access to the key.
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [string] $Version,
    [Parameter(Mandatory)] [string] $Keystore,
    [Parameter(Mandatory)] [string] $OutputApk,
    [string] $ConfigPath = (Join-Path $PSScriptRoot '../firebase/google-services.json')
)
$ErrorActionPreference = 'Stop'
$release = Join-Path $PSScriptRoot 'app/build/outputs/apk/release'
$metadata = Get-Content -LiteralPath "$release/output-metadata.json" -Raw | ConvertFrom-Json
$package = 'io.github.miinhho.study'
if ($metadata.applicationId -cne $package -or $metadata.variantName -cne 'release' -or
    $metadata.elements.Count -ne 1 -or $metadata.elements[0].versionName -cne $Version) {
    throw 'Wrong application, variant or version for this release.'
}
$config = Get-Content -LiteralPath $ConfigPath -Raw | ConvertFrom-Json
$client = $config.client | Where-Object { $_.client_info.android_client_info.package_name -ceq $package }
$registered = $client.oauth_client | Where-Object {
    $_.client_type -eq 1 -and $_.android_info.package_name -ceq $package
} | ForEach-Object { $_.android_info.certificate_hash }
if (!$registered -or !$env:STORE_PASSWORD) { throw 'Missing Android OAuth fingerprint or signing password.' }
$signer = Join-Path $env:ANDROID_HOME 'build-tools/36.0.0/apksigner'
if ($env:OS -eq 'Windows_NT') { $signer += '.bat' }
$unsigned = Join-Path $release $metadata.elements[0].outputFile
if (Test-Path -LiteralPath $OutputApk) { throw 'Signed output already exists.' }
$candidate = "$OutputApk.$([Guid]::NewGuid()).apk"
try {
    & $signer sign --ks $Keystore --ks-key-alias language-study --ks-pass env:STORE_PASSWORD --v4-signing-enabled false --out $candidate $unsigned
    if ($LASTEXITCODE) { throw 'Release signing failed.' }
    $cert = & $signer verify --print-certs $candidate
    if ($LASTEXITCODE -or ($cert -join "`n") -notmatch 'certificate SHA-1 digest:\s*([0-9a-f]{40})') {
        throw 'APK signature verification failed.'
    }
    if ($registered -notcontains $Matches[1]) {
        throw 'Release certificate does not match the Firebase Android OAuth client.'
    }
    [IO.File]::Move($candidate, $OutputApk)
} finally {
    Remove-Item -LiteralPath $candidate -Force -ErrorAction SilentlyContinue
}
Write-Host "Verified $package $Version ($($metadata.elements[0].versionCode))"
