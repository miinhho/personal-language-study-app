# Generate release-only Android resources. Never import service account credentials.
[CmdletBinding()]
param(
    [ValidatePattern('^[A-Za-z0-9_-]{1,128}$')]
    [string] $OwnerUid,
    [string] $ConfigPath = (Join-Path $PSScriptRoot '../firebase/google-services.json')
)

$ErrorActionPreference = 'Stop'
$output = Join-Path $PSScriptRoot 'app/src/release/res/values/firebase.xml'
$package = 'io.github.miinhho.study'
$config = Get-Content -LiteralPath $ConfigPath -Raw | ConvertFrom-Json
$clients = @($config.client | Where-Object { $_.client_info.android_client_info.package_name -ceq $package })
if ($clients.Count -ne 1) { throw "Expected one Firebase Android app for $package." }
$app = $clients[0]
$web = @($app.oauth_client | Where-Object { $_.client_type -eq 3 })
$android = @($app.oauth_client | Where-Object {
    $_.client_type -eq 1 -and $_.android_info.package_name -ceq $package -and $_.android_info.certificate_hash
})
if ($web.Count -ne 1 -or !$android.Count -or @($app.api_key).Count -ne 1) {
    throw 'Check Google sign-in, signing fingerprints and the Android API key in Firebase.'
}
$values = @{
    study_project_id = $config.project_info.project_id
    study_app_id = $app.client_info.mobilesdk_app_id
    study_api_key = $app.api_key[0].current_key
    study_sender_id = $config.project_info.project_number
    study_web_client_id = $web[0].client_id
}
foreach ($name in $values.Keys) {
    if ($values[$name] -notmatch '^[A-Za-z0-9._:-]+$' -or !$values[$name]) {
        throw "Missing or invalid Firebase value for $name."
    }
}
if (Test-Path -LiteralPath $output) {
    [xml]$previous = Get-Content -LiteralPath $output -Raw
    $existing = $previous.SelectSingleNode('/resources/string[@name="study_owner_uid"]').InnerText
    if ($existing -and !$OwnerUid) { throw 'Specify -OwnerUid to replace an existing owner configuration.' }
}
$values.study_owner_uid = [string]$OwnerUid
[xml]$xml = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'app/src/main/res/values/sync.xml') -Raw
foreach ($node in $xml.resources.string) {
    $node.InnerText = $values[$node.name]
}
$null = New-Item -ItemType Directory -Path (Split-Path $output) -Force
$xml.Save($output)
Write-Output 'Release resources generated. Rebuild the app to apply them.'
