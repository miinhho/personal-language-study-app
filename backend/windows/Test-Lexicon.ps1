# Test the updater's file operations with isolated service and CLI boundaries.
$ErrorActionPreference = 'Stop'
$temp = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$sandbox = Join-Path $temp "Study dictionary $([guid]::NewGuid())"
$data = Join-Path $sandbox 'pipeline\data'
$windows = Join-Path $sandbox 'backend\windows'
$active = Join-Path $data 'lexicon.sqlite'
$candidate = Join-Path $data 'lexicon.next.sqlite'
$journal = Join-Path $data 'lexicon.update.json'
$receipt = Join-Path $data 'lexicon.cleanup.json'
$checkpoint = "$active.encoding.sqlite"
$config = @{generate=$true; lexicon=$active; project='test-project'}
$root = $sandbox
$exe = Join-Path $root 'installed.ps1'
$source = Join-Path $root 'built.ps1'
$task = @{Enabled=$true}
$script:running = $true
$script:stops = 0

function Get-StudyTask { return $script:task }
function Register-StudyTask { $script:task.Enabled = $true }
function Backup-StudyBeforeUpdate {
    if ($script:running -or $script:task.Enabled) { throw 'Backup before shutdown.' }
    if ($failure -eq 'backup') { throw 'Study backup failed.' }
}
function Remove-OldStudyBackups { $script:pruned = $true }
function Set-StudyFile($from, $to) { [IO.File]::Copy($from,$to,$true) }
function Assert-StudyDatabase {}
function Get-StudyCredentials($project) {
    if ($project -ne $config.project) { throw 'Unexpected project.' }
    if ($failure -eq 'credentials') { throw 'Missing ADC.' }
}
function Test-StudyLock { return $script:running }
function Test-StudyResume { return $script:running }
function Stop-Study { $script:stops++; $script:running = $false }
function Start-Study {
    if (([IO.File]::ReadAllText($active) -eq 'next') -ne ((Get-LexiconHash $exe) -eq $buildHash)) {
        throw 'Started a mismatched reader.'
    }
    Register-StudyTask
    if ($failure -eq 'restart' -and [IO.File]::ReadAllText($active) -eq 'next') { throw 'Restart failed.' }
    $script:running = $true
}

$readerScript = {
    if ([IO.File]::ReadAllText($args[1]) -ne $expected) { throw 'Mismatched executable and dictionary.' }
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
        if ($args[7] -ne '--defer-cleanup') { throw 'Publication discarded recovery data.' }
        if ($script:running -or $script:task.Enabled) { throw 'Published before shutdown.' }
        if ($failure -eq 'publish') { throw 'Publish failed.' }
        [IO.File]::Replace($candidate, $active, [NullString]::Value)
    } elseif ($args[5] -eq '--finish') {
        if (![IO.File]::Exists($receipt) -or ($expectRunning -and !$script:running)) {
            throw 'Discarded checkpoint before commit.'
        }
        [IO.File]::Delete($checkpoint)
    } else { throw "Invalid pipeline invocation: $args" }
}

function Assert-UpdateFailure($message) {
    try { Update-StudyLexicon } catch {
        if ($_.Exception.Message -notlike $message) { throw }
        if (!$script:running -or !$script:task.Enabled -or (Get-LexiconHash $exe) -ne $readerHash -or
            [IO.File]::ReadAllText($active) -ne 'old') {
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
    [IO.File]::WriteAllText($exe, "`$expected = 'old'`n$readerScript")
    [IO.File]::WriteAllText($source, "`$expected = 'next'`n$readerScript")
    $readerHash = Get-LexiconHash $exe
    $savedReader = Join-Path $root "study.before-$readerHash.exe"
    $original = [IO.File]::ReadAllText($exe)
    $buildHash = Get-LexiconHash $source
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
    $failure = 'backup'
    Assert-UpdateFailure '*Study backup failed*'
    $failure = 'publish'
    Assert-UpdateFailure '*Publish failed*'
    if (![IO.File]::Exists($savedReader) -or [IO.File]::Exists($receipt)) { throw 'Committed failed publication.' }
    $failure = 'reader'
    Assert-UpdateFailure '*No context ranking*'
    $failure = 'restart'
    [IO.File]::WriteAllText($checkpoint, 'pending')
    Assert-UpdateFailure '*Restart failed*'
    if (![IO.File]::Exists($checkpoint)) { throw 'Lost checkpoint on rollback.' }

    # A kill just before publish or just after it must not forget Start.
    $failure = $null
    $old = Get-LexiconHash $active
    $backup = Join-Path $data "lexicon.before-$old.sqlite"
    [IO.File]::WriteAllText($candidate, 'next')
    $change = @{ old=$old; new=(Get-LexiconHash $candidate); resume=$true
                 reader=$readerHash; build=$buildHash } | ConvertTo-Json
    # Interruption between installing the binary and publishing the dictionary.
    Set-StudyFile $source $exe
    $script:task.Enabled = $false
    [IO.File]::WriteAllText($journal, $change)
    $script:running = $false
    $cache = Join-Path $data 'encoder-cache-v2.sqlite'
    [IO.File]::WriteAllText($cache, 'keep')
    $other = Join-Path $data "lexicon.before-$(Get-LexiconHash $cache).sqlite"
    [IO.File]::Copy($cache, $other)
    Update-StudyLexicon
    if (!$script:running -or [IO.File]::Exists($backup) -or [IO.File]::Exists($savedReader) -or
        [IO.File]::Exists($receipt) -or [IO.File]::Exists($checkpoint)) { throw 'Did not finish cleanup.' }
    if ([IO.File]::ReadAllText($cache) -ne 'keep' -or [IO.File]::ReadAllText($other) -ne 'keep') {
        throw 'Removed unrelated files.'
    }
    [IO.File]::WriteAllText($backup, 'old')
    [IO.File]::WriteAllText("$backup-wal", 'busy')
    $script:pruned = $false
    [IO.File]::WriteAllText($journal, $change)
    $script:running = $false
    try { Update-StudyLexicon; throw 'Deleted a busy database.' } catch {
        if ($_.Exception.Message -notlike '*Close all dictionary writers*') { throw }
    }
    if (!$script:pruned -or !$script:running -or [IO.File]::Exists($journal) -or ![IO.File]::Exists($receipt) -or
        [IO.File]::ReadAllText($backup) -ne 'old' -or [IO.File]::ReadAllText($active) -ne 'next') {
        throw 'Cleanup failure affected the installation.'
    }
    [IO.File]::Delete("$backup-wal")

    $before = $script:stops
    $currentBuild = $true
    Update-StudyLexicon
    if ([IO.File]::Exists($backup) -or [IO.File]::Exists($receipt)) { throw 'Cleanup retry failed.' }
    if ($script:stops -ne $before) { throw 'A current build stopped the service.' }
    $currentBuild = $expectRunning = $script:running = $false
    [IO.File]::WriteAllText($active, 'old')
    [IO.File]::WriteAllText($exe, $original)
    Update-StudyLexicon
    if ($script:running -or [IO.File]::ReadAllText($active) -ne 'next') { throw 'Changed service state.' }
    Write-Output 'Windows dictionary lifecycle passed.'
} finally {
    if ((Test-Path -LiteralPath $sandbox) -and (Resolve-Path -LiteralPath $sandbox).Path -eq $sandbox -and
        $sandbox.StartsWith($temp)) {
        Remove-Item -LiteralPath $sandbox -Recurse -Force
    }
}
