# Loaded by Study.ps1 under the installation management lock. The pipeline
# owns source verification, manifest checks and replacement of the database.
function Invoke-LexiconPipeline($pipeline, $arguments) {
    Push-Location -LiteralPath $pipeline
    try {
        & uv.exe run --locked python -m study_pipeline @arguments | Out-Host
        if ($LASTEXITCODE) { throw 'Dictionary update failed. Check the pipeline output.' }
    } finally { Pop-Location }
}

function Assert-LexiconReader($path) {
    # An older executable can open the schema but fail to decode a cue vector.
    $result = & $exe -lexicon $path -lang en -lookup bank -cue river | Out-String
    if ($LASTEXITCODE -or [string]::IsNullOrWhiteSpace($result)) { throw 'Installed reader failed. Check the dictionary and run Update.' }
    $rows = $result | ConvertFrom-Json
    if (!$rows -or $null -eq $rows[0].cueScore) { throw 'No context ranking from the installed reader.' }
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

function Update-StudyLexicon {
    $pipeline = (Resolve-Path -LiteralPath "$PSScriptRoot\..\..\pipeline").Path
    $data = Join-Path $pipeline 'data'
    $active = Join-Path $data 'lexicon.sqlite'
    $candidate = Join-Path $data 'lexicon.next.sqlite'
    $journal = Join-Path $data 'lexicon.update.json'
    if (!$config.generate -or $config.lexicon -ne $active -or !(Get-StudyTask)) {
        throw 'Run from the checkout configured for generation with Install -Generate.'
    }
    Assert-StudyDatabase $config.database
    # Remember restart intent before Stop disarms the scheduled retry.
    # On interruption only the two recorded file identities may be recovered.
    $change = $null
    if ([IO.File]::Exists($journal)) {
        $change = [IO.File]::ReadAllText($journal) | ConvertFrom-Json
        if ($change.old -isnot [string] -or $change.new -isnot [string] -or
            $change.old -notmatch '^[A-F0-9]{64}$' -or $change.new -notmatch '^[A-F0-9]{64}$' -or
            $change.resume -isnot [bool]) { throw 'Invalid dictionary update record.' }
        if ($change.resume) { $null = Get-StudyCredentials $config.project }
        $current = Get-LexiconHash $active
        if ($current -eq $change.old) {
            # Interrupted before replacement or just after rollback.
            if ($change.resume) { Start-Study }
            [IO.File]::Delete($journal)
            $change = $null
        } elseif ($current -ne $change.new) { throw 'Unexpected dictionary after interruption.' }
    }
    if (!$change) {
        if (![IO.File]::Exists($candidate)) {
            Invoke-LexiconPipeline $pipeline @('--reuse-only','--stage',$candidate)
            if (![IO.File]::Exists($candidate)) {
                Assert-LexiconReader $active
                return
            }
        }
        $old = Get-LexiconHash $active
        $new = Get-LexiconHash $candidate
        if ($old -eq $new) { throw 'Dictionary candidate is identical to the original.' }
        Assert-LexiconReader $candidate
        $backup = Join-Path $data "lexicon.before-$old.sqlite"
        $draft = Join-Path $data ([IO.Path]::GetRandomFileName())
        try {
            if (![IO.File]::Exists($backup)) {
                [IO.File]::Copy($active, $draft)
                [IO.File]::Move($draft, $backup)
            }
            $change = @{ old=$old; new=$new; resume=(Test-StudyResume) }
            if ($change.resume) { $null = Get-StudyCredentials $config.project }
            $current = $old
            [IO.File]::WriteAllText($draft, ($change | ConvertTo-Json))
            [IO.File]::Move($draft, $journal)
        } finally { [IO.File]::Delete($draft) }
    }

    $backup = Join-Path $data "lexicon.before-$($change.old).sqlite"
    if ((Get-LexiconHash $backup) -ne $change.old) { throw 'Invalid dictionary rollback copy.' }
    try {
        if ($current -eq $change.old) {
            if ((Get-LexiconHash $candidate) -ne $change.new) { throw 'Dictionary candidate changed.' }
            Stop-Study
            Invoke-LexiconPipeline $pipeline @('--publish',$candidate)
            $current = Get-LexiconHash $active
        }
        if ($current -ne $change.new) { throw 'Unexpected dictionary after publication.' }
        Assert-LexiconReader $active
        if ($change.resume) { Start-Study }
    } catch {
        $current = Get-LexiconHash $active
        if ($current -eq $change.new) {
            Stop-Study
            if ((Get-LexiconHash $backup) -ne $change.old -or (Get-LexiconHash $active) -ne $change.new) {
                throw 'Dictionary or rollback copy changed during recovery.'
            }
            [IO.File]::Replace($backup, $active, [NullString]::Value)
        } elseif ($current -ne $change.old) {
            throw 'Dictionary changed externally. Check the update record before restoring.'
        }
        if ($change.resume) { Start-Study }
        [IO.File]::Delete($journal)
        throw
    }
    [IO.File]::Delete($journal)
    Write-Output "Previous dictionary: $backup"
}
