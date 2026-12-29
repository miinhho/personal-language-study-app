[CmdletBinding()]
param(
    [Parameter(Mandatory, Position=0)]
    [ValidateSet('Install', 'Start', 'Stop', 'Status', 'Update', 'Uninstall', 'Watch', 'SendHint')]
    [string] $Action,
    [ValidatePattern('^[a-z][a-z0-9-]{4,61}[a-z0-9]$')] [string] $Project,
    [ValidatePattern('^[A-Za-z0-9_-]{1,128}$')] [string] $Owner,
    [switch] $Generate,
    [switch] $Fcm,
    [string] $Database,
    [string] $StartupFolder = [Environment]::GetFolderPath('Startup')
)

$ErrorActionPreference = 'Stop'
$root = Join-Path $env:LOCALAPPDATA 'LanguageStudy'
$exe = Join-Path $root 'study.exe'
$launcher = Join-Path $root 'Study.ps1'
$settings = Join-Path $root 'settings.json'
$state = Join-Path $root 'launcher.txt'
$shell = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
$arguments = '-NoProfile -NonInteractive -WindowStyle Hidden -File "' + $launcher + '" Watch'
$shortcut = Join-Path $StartupFolder 'Language Study.lnk'
$source = Join-Path $PSScriptRoot '..\bin\study.exe'
$setFcm = $PSBoundParameters.ContainsKey('Fcm')

function Assert-StudyDatabase($path) {
    if (!(Test-Path -LiteralPath $path -PathType Leaf) -or (Get-Item -LiteralPath $path).Length -eq 0) {
        throw 'Study DB missing or empty. Restore a backup and run Install -Database with the recovered file.'
    }
}

function Test-StudyLock($path) {
    if (!(Test-Path -LiteralPath "$path.lock")) { return $false }
    $file = [IO.File]::Open("$path.lock", 'Open', 'ReadWrite', 'ReadWrite')
    try {
        $file.Lock(0, 1)
        $file.Unlock(0, 1)
        return $false
    } catch [IO.IOException] {
        return $true
    } finally { $file.Dispose() }
}

function Get-StudyCredentials($id) {
    if ($id.StartsWith('demo-')) {
        if (!$env:FIRESTORE_EMULATOR_HOST) { throw 'Demo requires a local Firestore emulator.' }
        return
    }
    if ($env:FIRESTORE_EMULATOR_HOST) { throw 'Remove FIRESTORE_EMULATOR_HOST before production use.' }
    $file = Join-Path $root 'gcloud\application_default_credentials.json'
    try {
        $adc = [IO.File]::ReadAllText($file) | ConvertFrom-Json
        $target = [Uri]::UnescapeDataString($adc.service_account_impersonation_url)
    } catch { throw 'Missing or invalid private ADC. Sign in again.' }
    $expected = "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/study-pc-sync@$id.iam.gserviceaccount.com:generateAccessToken"
    if ($adc.type -cne 'impersonated_service_account' -or $target -cne $expected) {
        throw 'ADC must impersonate the dedicated study-pc-sync service account for this project.'
    }
    return $file
}

function Get-StudyCodex($saved) {
    if ($saved -is [string] -and $saved -and (Test-Path -LiteralPath $saved -PathType Leaf)) { return $saved }
    $cmd = Get-Command codex.exe -CommandType Application -TotalCount 1 -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    # The Store app's installation directory changes on update.
    $package = Get-AppxPackage OpenAI.Codex
    if ($package) { return (Resolve-Path -LiteralPath "$($package.InstallLocation)\app\resources\codex.exe").Path }
    throw 'Install Codex before enabling generation.'
}

function Test-StudyWatcher {
    $handle = $null
    if (![Threading.EventWaitHandle]::TryOpenExisting($config.signal, [ref]$handle)) { return $false }
    $handle.Dispose()
    return $true
}

function Test-StudyFcm {
    return ($config.fcm -is [bool] -and $config.fcm -and !$config.project.StartsWith('demo-'))
}

function Send-StudyHint {
    if (!(Test-StudyFcm)) { throw 'Enable FCM on a production install first.' }
    $before = $env:GOOGLE_APPLICATION_CREDENTIALS, $env:STUDY_FCM
    try {
        $env:GOOGLE_APPLICATION_CREDENTIALS = Get-StudyCredentials $config.project
        $env:STUDY_FCM = '1'
        & $exe -send-hint -project $config.project
        if ($LASTEXITCODE) { throw 'FCM did not confirm acceptance.' }
    } finally {
        $env:GOOGLE_APPLICATION_CREDENTIALS, $env:STUDY_FCM = $before
    }
}

function Watch-Study {
    # One manual-reset event per installation. A stop also interrupts retry sleep.
    $created = $false
    $stop = [Threading.EventWaitHandle]::new($false, 'ManualReset', $config.signal, [ref]$created)
    $before = $env:GOOGLE_APPLICATION_CREDENTIALS, $env:STUDY_FCM, $env:CODEX_PATH
    try {
        if (!$created) { return }
        $delay = 5
        while (!$stop.WaitOne(0)) {
            if (Test-StudyLock $config.database) { throw 'The DB is already in use outside this launcher.' }
            Assert-StudyDatabase $config.database
            $env:GOOGLE_APPLICATION_CREDENTIALS = Get-StudyCredentials $config.project
            $env:STUDY_FCM = if (Test-StudyFcm) { '1' } else { '0' }
            $cli = "-run -db `"$($config.database)`" -project $($config.project) -owner $($config.owner)"
            $mode = 'sync only'
            if ($config.generate) {
                try {
                    $env:CODEX_PATH = Get-StudyCodex $config.codex
                    foreach ($path in $config.lexicon, $config.adapter, $config.node) {
                        if ($path -isnot [string] -or !(Test-Path -LiteralPath $path -PathType Leaf)) { throw 'Missing generation dependency.' }
                    }
                    $cli += " -lexicon `"$($config.lexicon)`" -- `"$($config.node)`" `"$($config.adapter)`""
                    $mode = 'sync and generation'
                } catch { $mode = 'sync only, check Codex, Node, adapter and lexicon then restart' }
            }
            Set-Content -LiteralPath $state -Value "$(Get-Date -Format s) launching $mode"
            $child = Start-Process -FilePath $exe -ArgumentList $cli -WorkingDirectory $root -WindowStyle Hidden -PassThru
            $exited = [Threading.AutoResetEvent]::new($false)
            try {
                # Wait on the kernel process handle without polling the idle service.
                $exited.SafeWaitHandle = [Microsoft.Win32.SafeHandles.SafeWaitHandle]::new($child.Handle, $false)
                if ([Threading.WaitHandle]::WaitAny(@($exited, $stop)) -eq 1) {
                    # Stop may have arrived before the Go process acquired its lock.
                    while (!$child.WaitForExit(250)) {
                        & $exe -stop -db $config.database
                        if ($LASTEXITCODE) { throw 'Graceful shutdown failed.' }
                    }
                    return
                }
                if ($child.ExitCode -eq 0) { return }
                if ((Get-Date) - $child.StartTime -gt [TimeSpan]::FromMinutes(5)) { $delay = 5 }
            } finally {
                $exited.Dispose()
                $child.Dispose()
            }
            Set-Content -LiteralPath $state -Value "$(Get-Date -Format s) unexpected exit, retry in $delay seconds"
            if ($stop.WaitOne($delay * 1000)) { return }
            $delay = [Math]::Min(300, 2 * $delay)
        }
    } catch {
        Set-Content -LiteralPath $state -Value "$(Get-Date -Format s) launcher failed, verify DB, credentials and executable"
        throw
    } finally {
        $stop.Dispose()
        $env:GOOGLE_APPLICATION_CREDENTIALS, $env:STUDY_FCM, $env:CODEX_PATH = $before
    }
}

function Start-Study {
    if (Test-StudyWatcher) { return }
    Assert-StudyDatabase $config.database
    if (Test-StudyLock $config.database) { throw 'The DB is already in use outside this launcher.' }
    $null = Get-StudyCredentials $config.project
    $watcher = Start-Process -FilePath $shell -ArgumentList $arguments -WorkingDirectory $root -WindowStyle Hidden -PassThru
    try {
        for ($i = 0; $i -lt 100; $i++) {
            if ($watcher.WaitForExit(100)) { break }
            if (Test-StudyLock $config.database) { return }
        }
        throw 'Start not confirmed. Check Status before retrying.'
    } finally { $watcher.Dispose() }
}

function Stop-Study {
    $handle = $null
    if ([Threading.EventWaitHandle]::TryOpenExisting($config.signal, [ref]$handle)) {
        try { $null = $handle.Set() } finally { $handle.Dispose() }
        for ($i = 0; $i -lt 350; $i++) {
            if (!(Test-StudyWatcher)) { break }
            Start-Sleep -Milliseconds 100
        }
        if (Test-StudyWatcher) { throw 'Still waiting for the study service to stop.' }
    }
    if (Test-StudyLock $config.database) {
        throw 'The DB is still locked. Verify the owner before manually running study.exe -stop -db <path>.'
    }
}

function Set-StudyFile($from, $to) {
    $staged = Join-Path $root ([IO.Path]::GetRandomFileName())
    try {
        [IO.File]::Copy($from, $staged)
        if ([IO.File]::Exists($to)) { [IO.File]::Replace($staged, $to, [NullString]::Value) }
        else { [IO.File]::Move($staged, $to) }
    } finally { [IO.File]::Delete($staged) }
}

function Get-StudyLink {
    $link = (New-Object -ComObject WScript.Shell).CreateShortcut($shortcut)
    if ((Test-Path -LiteralPath $shortcut) -and ($link.TargetPath -ne $shell -or $link.Arguments -ne $arguments)) {
        throw 'Startup shortcut belongs to another application.'
    }
    return $link
}

function Install-Study {
    if (!$Project -or !$Owner) { throw 'Install requires -Project and -Owner.' }
    if ($Fcm -and $Project.StartsWith('demo-')) { throw 'FCM requires a production project.' }
    $link = Get-StudyLink
    if ($config) {
        if ((Test-StudyWatcher) -or (Test-StudyLock $config.database)) {
            throw 'Stop the service before reconfiguring it.'
        }
        if ($config.project -cne $Project -or $config.owner -cne $Owner) { throw 'Another study account is configured.' }
        $path = $config.database
    } else { $path = Join-Path $env:APPDATA 'language-study\study.sqlite' }
    if ($Database) {
        $path = (Resolve-Path -LiteralPath $Database).Path
        if ($path -match '\.backups[\\/]|\.before-[^\\/]*\.sqlite$|[\\/]study-auto-[^\\/]*\.sqlite$') {
            throw 'Never use a snapshot directly. Run -restore into a new path.'
        }
    } elseif (!$config -and (Test-Path -LiteralPath $path)) {
        throw 'Default study DB already exists. Back up and restore into a new path before installing.'
    }
    if ($config -or $Database -or (Test-Path -LiteralPath $path)) { Assert-StudyDatabase $path }
    if (Test-StudyLock $path) { throw 'Stop the study service first.' }
    $null = Get-StudyCredentials $Project
    $data = @{
        project = $Project
        owner = $Owner
        database = $path
        generate = $Generate.IsPresent
        fcm = if ($setFcm) { $Fcm.IsPresent } else { Test-StudyFcm }
        signal = "Local\LanguageStudy-$([guid]::NewGuid())"
    }
    if ($Generate) {
        $data.lexicon = (Resolve-Path -LiteralPath "$PSScriptRoot\..\..\pipeline\data\lexicon.sqlite").Path
        $data.adapter = (Resolve-Path -LiteralPath "$PSScriptRoot\..\..\data\tools\acp6\node_modules\@agentclientprotocol\codex-acp\dist\index.js").Path
        $data.node = (Get-Command node.exe -CommandType Application -TotalCount 1).Source
        $data.codex = Get-StudyCodex $env:CODEX_PATH
    }
    if (!(Test-Path -LiteralPath $exe)) { Set-StudyFile $source $exe }
    $report = & $exe -db $path -check
    if ($LASTEXITCODE) { throw 'Study DB initialization failed.' }
    if ($Database -and $config.database -ne $path -and $report[0] -notlike 'generation paused after restore*') {
        throw 'Changing the study DB requires a new -restore result with generation still on hold.'
    }
    $report
    Set-StudyFile $PSCommandPath $launcher
    $draft = Join-Path $root ([IO.Path]::GetRandomFileName())
    try {
        [IO.File]::WriteAllText($draft, ($data | ConvertTo-Json))
        Set-StudyFile $draft $settings
    } finally { [IO.File]::Delete($draft) }
    $link.TargetPath = $shell
    $link.Arguments = $arguments
    $link.WorkingDirectory = $root
    $link.Save()
    Write-Output 'Automatic start enabled at sign-in. Use Start to run now.'
}

function Publish-StudyRollback($installedHash) {
    # A locked rollback.zip may have interrupted an earlier update after the swap.
    $archive = Join-Path $root "rollback-$installedHash.zip"
    if (![IO.File]::Exists($archive)) { return }
    $previous = Join-Path $root 'rollback.zip'
    if ([IO.File]::Exists($previous)) { [IO.File]::Replace($archive, $previous, [NullString]::Value) }
    else { [IO.File]::Move($archive, $previous) }
}

function Update-Study {
    Assert-StudyDatabase $config.database
    $new = Get-FileHash -LiteralPath $source
    $old = Get-FileHash -LiteralPath $exe
    Publish-StudyRollback $old.Hash
    $running = Test-StudyWatcher
    if ($running) { Stop-Study }
    try {
        if (Test-StudyLock $config.database) { throw 'Stop the external study service first.' }
        if ($new.Hash -ne $old.Hash) {
            $snapshot = "$($config.database).before-$(Get-Date -Format yyyyMMdd-HHmmss-fff).sqlite"
            & $exe -db $config.database -backup $snapshot
            if ($LASTEXITCODE -or !(Test-Path -LiteralPath $snapshot)) { throw 'Pre-update backup failed.' }
            Write-Output "Pre-update backup: $snapshot"
            $archive = Join-Path $root "rollback-$($new.Hash).zip"
            try {
                Compress-Archive -LiteralPath $exe,$launcher -DestinationPath $archive -CompressionLevel Fastest -Force
                Set-StudyFile $source $exe
            } catch {
                [IO.File]::Delete($archive)
                throw
            }
        }
        Set-StudyFile $PSCommandPath $launcher
        if ($new.Hash -ne $old.Hash) { Publish-StudyRollback $new.Hash }
    } finally { if ($running) { Start-Study } }
    # A failed update never removes older snapshots. Retry cleanup even on a no-op update.
    & $exe -db $config.database -prune-update-backups
    if ($LASTEXITCODE) { throw 'Update installed but backup retention failed. Retry Update.' }
}

function Show-Study {
    $db = $config.database
    Write-Output "Autostart: $(Test-Path -LiteralPath $shortcut)  Supervisor: $(Test-StudyWatcher)  DB locked: $(Test-StudyLock $db)"
    Write-Output "DB: $db  Generation enabled: $($config.generate)  FCM enabled: $(Test-StudyFcm)"
    if (Test-Path -LiteralPath $state) { Get-Content -LiteralPath $state }
    $latest = Get-ChildItem -LiteralPath "$db.backups" -Filter 'study-auto-????-??-??.sqlite' -File -ErrorAction SilentlyContinue |
        Sort-Object Name -Descending | Select-Object -First 1
    if ($latest) { Write-Output "Last daily backup: $($latest.FullName)" }
    $log = "$db.log"
    if (Test-Path -LiteralPath $log) { Get-Content -LiteralPath $log -Tail 5 -Encoding UTF8 }
    Assert-StudyDatabase $db
    if (Test-Path -LiteralPath $exe) {
        & $exe -db $db -check
        if ($LASTEXITCODE) { throw 'Study DB check failed.' }
    }
}

if ($Action -ne 'Install' -and ($Project -or $Owner -or $Database -or $Generate -or $setFcm)) {
    throw 'Settings can only be changed with Install.'
}
if ($Action -eq 'Install') { $null = [IO.Directory]::CreateDirectory($root) }
if (!(Test-Path -LiteralPath $settings) -and $Action -ne 'Install') {
    if ($Action -in 'Uninstall','Stop','Status') { Write-Output 'Study is not installed.'; return }
    throw 'Run Install first.'
}
$guard = $null
try {
    if ($Action -notin 'Watch','Status') {
        $guard = [IO.File]::Open("$root\management.lock", 'OpenOrCreate', 'ReadWrite', 'None')
    }
    $config = $null
    if (Test-Path -LiteralPath $settings) { $config = [IO.File]::ReadAllText($settings) | ConvertFrom-Json }
    switch ($Action) {
        'Install'   { Install-Study }
        'Start'     { Start-Study }
        'Watch'     { Watch-Study }
        'Stop'      { Stop-Study }
        'Status'    { Show-Study }
        'SendHint'  { Send-StudyHint }
        'Update'    { Update-Study }
        'Uninstall' {
            $null = Get-StudyLink
            Stop-Study
            [IO.File]::Delete($shortcut)
            [IO.File]::Delete($launcher)
            [IO.File]::Delete($exe)
            Write-Output 'Autostart and program removed. Database, backups, settings and credentials retained.'
        }
    }
} finally { if ($guard) { $guard.Dispose() } }
