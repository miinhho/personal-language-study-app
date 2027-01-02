# Test the updater's file operations with isolated service and CLI boundaries.
$ErrorActionPreference = 'Stop'
$temp = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$sandbox = Join-Path $temp "Study dictionary $([guid]::NewGuid())"
$data = Join-Path $sandbox 'pipeline\data'
$windows = Join-Path $sandbox 'backend\windows'
$active = Join-Path $data 'lexicon.sqlite'
$candidate = Join-Path $data 'lexicon.next.sqlite'
$journal = Join-Path $data 'lexicon.update.json'
$config = @{generate=$true; lexicon=$active; project='test-project'}
$exe = 'Invoke-TestReader'
$script:running = $true
$script:stops = 0

function Get-StudyTask { return $true }
function Assert-StudyDatabase {}
function Get-StudyCredentials($project) {
    if ($project -ne $config.project) { throw 'Unexpected project.' }
    if ($failure -eq 'credentials') { throw 'Missing ADC.' }
}
function Test-StudyResume { return $script:running }
function Stop-Study { $script:stops++; $script:running = $false }
function Start-Study {
    if ($failure -eq 'restart' -and [IO.File]::ReadAllText($active) -eq 'next') { throw 'Restart failed.' }
    $script:running = $true
}

function Invoke-TestReader {
    if ($args[0] -ne '-lexicon' -or $args[6] -ne '-cue') { throw "Invalid lookup: $args" }
    if ($failure -eq 'reader' -and $args[1] -eq $active) { return '[{"id":"unranked"}]' }
    if ($failure -eq 'candidate' -and $args[1] -eq $candidate) { return '[]' }
    return '[{"id":"ranked","cueScore":0.9}]'
}

function uv.exe {
    if ($args[5] -eq '--reuse-only' -and $args[6] -eq '--stage' -and $args[7] -eq $candidate) {
        if (!$script:running -and $expectRunning) { throw 'Stopped before staging.' }
        if (!$currentBuild) { [IO.File]::WriteAllText($candidate, 'next') }
    } elseif ($args[5] -eq '--publish' -and $args[6] -eq $candidate) {
        if ($script:running) { throw 'Published before shutdown.' }
        if ($failure -eq 'publish') { throw 'Publish failed.' }
        [IO.File]::Replace($candidate, $active, [NullString]::Value)
    } else { throw "Invalid pipeline invocation: $args" }
}

function Assert-UpdateFailure($message) {
    try { Update-StudyLexicon } catch {
        if ($_.Exception.Message -notlike $message) { throw }
        if (!$script:running -or [IO.File]::ReadAllText($active) -ne 'old') {
            throw "Did not recover from $message"
        }
        return
    }
    throw "Expected failure: $message"
}

try {
    $null = [IO.Directory]::CreateDirectory($windows)
    $null = [IO.Directory]::CreateDirectory($data)
    Copy-Item -LiteralPath "$PSScriptRoot\Lexicon.ps1" -Destination $windows
    . "$windows\Lexicon.ps1"
    $LASTEXITCODE = 0
    [IO.File]::WriteAllText($active, 'old')
    $expectRunning = $true
    $config.lexicon = $candidate
    Assert-UpdateFailure '*configured for generation*'
    $config.lexicon = $active
    $failure = 'candidate'
    Assert-UpdateFailure '*No context ranking*'
    if ($script:stops) { throw 'Stopped a healthy service before reader verification.' }
    $failure = 'credentials'
    Assert-UpdateFailure '*Missing ADC*'
    if ($script:stops -or [IO.File]::Exists($journal)) { throw 'Attempted shutdown without credentials.' }
    $failure = 'publish'
    Assert-UpdateFailure '*Publish failed*'
    $failure = 'reader'
    Assert-UpdateFailure '*No context ranking*'
    $failure = 'restart'
    Assert-UpdateFailure '*Restart failed*'

    # A kill just before publish or just after it must not forget Start.
    $failure = $null
    $old = Get-LexiconHash $active
    $backup = Join-Path $data "lexicon.before-$old.sqlite"
    [IO.File]::WriteAllText($candidate, 'next')
    $change = @{ old=$old; new=(Get-LexiconHash $candidate); resume=$true } | ConvertTo-Json
    [IO.File]::WriteAllText($journal, $change)
    $script:running = $false
    Update-StudyLexicon
    if (!$script:running -or [IO.File]::ReadAllText($backup) -ne 'old') { throw 'Lost previous dictionary.' }
    [IO.File]::WriteAllText($journal, $change)
    $script:running = $false
    Update-StudyLexicon
    if (!$script:running -or [IO.File]::Exists($journal)) { throw 'Did not finish interrupted publication.' }

    $before = $script:stops
    $currentBuild = $true
    Update-StudyLexicon
    if ($script:stops -ne $before) { throw 'A current build stopped the service.' }
    $currentBuild = $expectRunning = $script:running = $false
    [IO.File]::WriteAllText($active, 'old')
    Update-StudyLexicon
    if ($script:running -or [IO.File]::ReadAllText($active) -ne 'next') { throw 'Changed service state.' }
    Write-Output 'Windows dictionary lifecycle passed.'
} finally {
    if ((Test-Path -LiteralPath $sandbox) -and (Resolve-Path -LiteralPath $sandbox).Path -eq $sandbox -and
        $sandbox.StartsWith($temp)) {
        Remove-Item -LiteralPath $sandbox -Recurse -Force
    }
}
