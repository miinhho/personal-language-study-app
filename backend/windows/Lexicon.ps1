# Loaded by Study.ps1 under the installation management lock. The pipeline
# owns source verification, manifest checks and replacement of the database.
function Invoke-LexiconPipeline($pipeline, $arguments) {
    Push-Location -LiteralPath $pipeline
    try {
        & uv.exe run --locked python -m study_pipeline @arguments | Out-Host
        if ($LASTEXITCODE) { throw 'Dictionary update failed. Check the pipeline output.' }
    } finally { Pop-Location }
}

function Assert-LexiconReader($reader, $path) {
    # An older executable can open the schema but fail to decode a cue vector.
    $result = & $reader -lexicon $path -lang en -lookup bank -cue river | Out-String
    if ($LASTEXITCODE -or [string]::IsNullOrWhiteSpace($result)) { throw 'Reader failed. Check the dictionary and executable.' }
    $rows = $result | ConvertFrom-Json
    if (!$rows -or $null -eq $rows[0].cueScore) { throw 'No context ranking from the reader.' }
}

function Get-LexiconHash($path) {
    if ((Get-Item -LiteralPath $path).Attributes -band [IO.FileAttributes]::ReparsePoint) {
        throw 'Expected a regular dictionary file.'
    }
    foreach ($suffix in '-wal','-shm','-journal') {
        if (Test-Path -LiteralPath "$path$suffix") { throw 'Close all dictionary writers first.' }
    }
    return (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash
}

function Save-LexiconFile($from, $to, $hash) {
    if (![IO.File]::Exists($to)) {
        $draft = Join-Path (Split-Path $to) ([IO.Path]::GetRandomFileName())
        try {
            [IO.File]::Copy($from, $draft)
            [IO.File]::Move($draft, $to)
        } finally { [IO.File]::Delete($draft) }
    }
    if ((Get-LexiconHash $to) -ne $hash) { throw 'Invalid rollback copy.' }
}

function Suspend-LexiconReader {
    if (!(Get-StudyTask).Enabled) {
        if (Test-StudyLock $config.database) { throw 'Study DB is still locked.' }
        return
    }
    Stop-Study
    # Stop leaves the logon trigger armed. Prevent a reboot from starting
    # the task between the two atomic replacements.
    (Get-StudyTask).Enabled = $false
}

function Resume-LexiconReader($change) {
    if ($change.resume) { Start-Study }
    else { Register-StudyTask }
}

function Restore-LexiconPair($change, $active) {
    $current = Get-LexiconHash $active
    $installed = Get-LexiconHash $exe
    if ($current -notin $change.old,$change.new -or $installed -notin $change.reader,$change.build) {
        throw 'Unexpected dictionary or executable. Check the update record before restoring.'
    }
    if ($current -ne $change.old -or $installed -ne $change.reader) {
        Suspend-LexiconReader
        if ($installed -ne $change.reader) {
            $saved = Join-Path $root "study.before-$($change.reader).exe"
            if ((Get-LexiconHash $saved) -ne $change.reader) { throw 'Invalid reader rollback copy.' }
            Set-StudyFile $saved $exe $change.reader
        }
        if ($current -ne $change.old) {
            $backup = Join-Path (Split-Path $active) "lexicon.before-$($change.old).sqlite"
            if ((Get-LexiconHash $backup) -ne $change.old) { throw 'Invalid dictionary rollback copy.' }
            [IO.File]::Replace($backup, $active, [NullString]::Value)
        }
    }
    Resume-LexiconReader $change
}

function Read-LexiconChange($path) {
    $change = [IO.File]::ReadAllText($path) | ConvertFrom-Json
    foreach ($hash in $change.old,$change.new,$change.reader,$change.build) {
        if ($hash -isnot [string] -or $hash -notmatch '\A[A-F0-9]{64}\z') {
            throw 'Invalid dictionary update record.'
        }
    }
    if ($change.resume -isnot [bool]) { throw 'Invalid restart intent.' }
    return $change
}

function Remove-LexiconCopies($receipt, $pipeline) {
    $change = Read-LexiconChange $receipt
    Invoke-LexiconPipeline $pipeline @('--finish')
    $backup = Join-Path (Split-Path $receipt) "lexicon.before-$($change.old).sqlite"
    $copies = @{ $backup = $change.old }
    if ($change.reader -ne $change.build) {
        $copies[(Join-Path $root "study.before-$($change.reader).exe")] = $change.reader
    }
    foreach ($path in $copies.Keys) {
        if (!(Test-Path -LiteralPath $path)) { continue }
        if ((Get-LexiconHash $path) -ne $copies[$path]) { throw "Changed rollback copy: $path" }
        [IO.File]::Delete($path)
    }
    [IO.File]::Delete($receipt)
}

function Update-StudyLexicon {
    $pipeline = (Resolve-Path -LiteralPath "$PSScriptRoot\..\..\pipeline").Path
    $data = Join-Path $pipeline 'data'
    $active = Join-Path $data 'lexicon.sqlite'
    $candidate = Join-Path $data 'lexicon.next.sqlite'
    $journal = Join-Path $data 'lexicon.update.json'
    $receipt = Join-Path $data 'lexicon.cleanup.json'
    if (!$config.generate -or $config.lexicon -ne $active -or !(Get-StudyTask)) {
        throw 'Run from the checkout configured for generation with Install -Generate.'
    }
    Assert-StudyDatabase $config.database
    if ([IO.File]::Exists($receipt)) {
        if ([IO.File]::Exists($journal)) { throw 'Conflicting dictionary update records.' }
        Remove-LexiconCopies $receipt $pipeline
    }
    $change = $null
    if ([IO.File]::Exists($journal)) {
        $change = Read-LexiconChange $journal
        if ($change.resume) { $null = Get-StudyCredentials $config.project }
        if ((Get-LexiconHash $active) -ne $change.new -or (Get-LexiconHash $exe) -ne $change.build) {
            Restore-LexiconPair $change $active
            [IO.File]::Delete($journal)
            $change = $null
        }
    }
    $publish = !$change
    if ($publish) {
        if (!(Get-StudyTask).Enabled) { throw 'Enable the scheduled study task before updating.' }
        if (![IO.File]::Exists($candidate)) {
            Invoke-LexiconPipeline $pipeline @('--reuse-only','--stage',$candidate)
            if (![IO.File]::Exists($candidate)) {
                Assert-LexiconReader $exe $active
                return
            }
        }
        $change = @{
            old = Get-LexiconHash $active
            new = Get-LexiconHash $candidate
            reader = Get-LexiconHash $exe
            build = Get-LexiconHash $source
            resume = Test-StudyResume
        }
        if ($change.old -eq $change.new) { throw 'Dictionary candidate is identical to the original.' }
        Assert-LexiconReader $source $candidate
        if ($change.resume) { $null = Get-StudyCredentials $config.project }
        Save-LexiconFile $active (Join-Path $data "lexicon.before-$($change.old).sqlite") $change.old
        if ($change.reader -ne $change.build) {
            Save-LexiconFile $exe (Join-Path $root "study.before-$($change.reader).exe") $change.reader
        }
        $draft = Join-Path $data ([IO.Path]::GetRandomFileName())
        try {
            [IO.File]::WriteAllText($draft, ($change | ConvertTo-Json))
            [IO.File]::Move($draft, $journal)
        } finally { [IO.File]::Delete($draft) }
    }
    try {
        if ($publish) {
            if ((Get-LexiconHash $candidate) -ne $change.new) { throw 'Dictionary candidate changed.' }
            Suspend-LexiconReader
            if ((Get-LexiconHash $exe) -ne $change.reader) { throw 'Installed reader changed.' }
            if ($change.reader -ne $change.build) {
                Backup-StudyBeforeUpdate
                Set-StudyFile $source $exe $change.build
            }
            Invoke-LexiconPipeline $pipeline @('--publish',$candidate,'--defer-cleanup')
            if ((Get-LexiconHash $active) -ne $change.new) { throw 'Unexpected dictionary after publication.' }
        }
        Assert-LexiconReader $exe $active
        Resume-LexiconReader $change
    } catch {
        Restore-LexiconPair $change $active
        [IO.File]::Delete($journal)
        throw
    }
    # Commit before deleting either copy. A cleanup failure must never trigger rollback.
    [IO.File]::Move($journal, $receipt)
    if ($change.reader -ne $change.build) { Remove-OldStudyBackups }
    Remove-LexiconCopies $receipt $pipeline
}
