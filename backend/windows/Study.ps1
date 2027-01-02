[CmdletBinding()]
param(
    [Parameter(Mandatory, Position=0)]
    [ValidateSet('Install', 'Start', 'Stop', 'Status', 'Update', 'UpdateLexicon', 'Uninstall', 'SendHint')]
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
$source = Join-Path $PSScriptRoot '..\bin\study-task.exe'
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
    if (!$config.signal) { return $false }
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
        & $exe -send-hint -project $config.project | Out-Host
        if ($LASTEXITCODE) { throw 'FCM did not confirm acceptance.' }
    } finally {
        $env:GOOGLE_APPLICATION_CREDENTIALS, $env:STUDY_FCM = $before
    }
}

# Interactive user only. The GUI-subsystem executable never allocates a console.
function Get-StudyTask {
    $task = try { $folder.GetTask($taskName) } catch {
        if ($_.Exception.GetBaseException().HResult -eq -2147024894) { return }
        throw
    }
    $actions = $task.Definition.Actions
    if ($actions.Count -ne 1 -or $actions.Item(1).Path -ne $exe -or $actions.Item(1).Arguments -ne '-background') {
        throw 'Task belongs to another application.'
    }
    return $task
}

function Register-StudyTask([switch]$StartNow) {
    $existing = Get-StudyTask
    $def = $scheduler.NewTask(0)
    $def.RegistrationInfo.Date = (Get-Date).ToString("yyyy-MM-dd'T'HH:mm:ss")
    $def.Principal.UserId = $userSid
    $def.Principal.LogonType = 3 # interactive token, no password
    $def.Principal.RunLevel = 0
    $trigger = $def.Triggers.Create(9) # logon
    $trigger.UserId = $userSid
    # A killed action can return -1 without triggering RestartOnFailure.
    # Repeat at logon, or from this session when Start is requested explicitly.
    if ($StartNow) {
        $trigger = $def.Triggers.Create(1) # time trigger
        $trigger.StartBoundary = (Get-Date).AddMinutes(1).ToString("yyyy-MM-dd'T'HH:mm:ss")
    }
    $trigger.Repetition.Interval = 'PT1M'
    $options = $def.Settings
    $options.MultipleInstances = 2 # ignore a second start
    $options.DisallowStartIfOnBatteries = $false
    $options.StopIfGoingOnBatteries = $false
    $options.ExecutionTimeLimit = 'PT0S'
    $command = $def.Actions.Create(0)
    $command.Path = $exe
    $command.WorkingDirectory = $root
    $command.Arguments = '-background'
    $flags = if ($existing) { 4 } else { 2 }
    $null = $folder.RegisterTaskDefinition($taskName, $def, $flags, $userSid, $null, 3, $null)
    if (Test-Path -LiteralPath $shortcut) {
        $null = Get-StudyLink
        [IO.File]::Delete($shortcut)
    }
}

function Test-StudyRunning {
    $task = Get-StudyTask
    return ($task -and $task.State -eq 4)
}

function Start-Study {
    Assert-StudyDatabase $config.database
    $task = Get-StudyTask
    if (!$task) { throw 'Run Update to migrate the old login shortcut.' }
    if ($task.State -eq 4 -and (Test-StudyLock $config.database)) { return }
    if (Test-StudyLock $config.database) { throw 'The DB is already in use outside this launcher.' }
    $null = Get-StudyCredentials $config.project
    Register-StudyTask -StartNow
    $task = Get-StudyTask
    $null = $task.Run($null)
    for ($i = 0; $i -lt 150; $i++) {
        Start-Sleep -Milliseconds 100
        if ($task.State -eq 4 -and (Test-StudyLock $config.database)) { return }
    }
    throw "Start not confirmed. Check Status. Task result: $($task.LastTaskResult)"
}

function Stop-Study {
    # Migrate a running pre-scheduler installation via its original stop signal.
    $handle = $null
    if ($config.signal -and [Threading.EventWaitHandle]::TryOpenExisting($config.signal, [ref]$handle)) {
        try { $null = $handle.Set() } finally { $handle.Dispose() }
        for ($i = 0; $i -lt 350 -and (Test-StudyWatcher); $i++) { Start-Sleep -Milliseconds 100 }
        if (Test-StudyWatcher) { throw 'Still waiting for the old launcher.' }
    }
    $task = Get-StudyTask
    if ($task) {
        # Disarm future starts before requesting a graceful exit.
        Register-StudyTask
        $task = Get-StudyTask
        if ($task.State -eq 4) {
            for ($i = 0; $i -lt 150 -and $task.State -eq 4; $i++) {
                if (Test-StudyLock $config.database) {
                    & $exe -stop -db $config.database | Out-Host
                    if ($LASTEXITCODE) { throw 'Graceful shutdown failed.' }
                    break
                }
                Start-Sleep -Milliseconds 100
            }
            for ($i = 0; $i -lt 100 -and $task.State -eq 4; $i++) { Start-Sleep -Milliseconds 100 }
            if ($task.State -eq 4) { throw 'Still waiting for the study service to stop.' }
        }
    }
    if (Test-StudyLock $config.database) {
        throw 'The DB is still locked. Verify the owner before manually running study.exe -stop -db <path>.'
    }
}

function Set-StudyFile($from, $to, $expectedHash) {
    $staged = Join-Path $root ([IO.Path]::GetRandomFileName())
    try {
        [IO.File]::Copy($from, $staged)
        if ($expectedHash -and (Get-FileHash -LiteralPath $staged).Hash -ne $expectedHash) {
            throw 'File changed during installation.'
        }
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

function Assert-StudyDictionary($reader, $path) {
    # Opening the dictionary checks its schema even if this ID has no neighbors.
    & $reader -lexicon $path -related __schema_probe__ | Out-Null
    if ($LASTEXITCODE) { throw 'Incompatible dictionary. Check the reader and dictionary versions.' }
}

function Install-Study {
    if (!$Project -or !$Owner) { throw 'Install requires -Project and -Owner.' }
    if ($Fcm -and $Project.StartsWith('demo-')) { throw 'FCM requires a production project.' }
    $null = Get-StudyLink
    $null = Get-StudyTask
    if ($config) {
        if ((Test-StudyWatcher) -or (Test-StudyRunning) -or (Test-StudyLock $config.database)) {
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
        emulator = if ($Project.StartsWith('demo-')) { $env:FIRESTORE_EMULATOR_HOST } else { '' }
    }
    if ($Generate) {
        $data.lexicon = (Resolve-Path -LiteralPath "$PSScriptRoot\..\..\pipeline\data\lexicon.sqlite").Path
        $data.adapter = (Resolve-Path -LiteralPath "$PSScriptRoot\..\acp\node_modules\@agentclientprotocol\codex-acp\dist\index.js").Path
        $data.node = (Get-Command node.exe -CommandType Application -TotalCount 1).Source
        $data.codex = Get-StudyCodex $env:CODEX_PATH
    }
    $installed = Test-Path -LiteralPath $exe
    if ($installed -and !(Get-StudyTask)) {
        # Older failed first installs could leave just a copy of this build.
        if ($config -or (Test-Path -LiteralPath $launcher) -or
            (Get-FileHash -LiteralPath $exe).Hash -ne (Get-FileHash -LiteralPath $source).Hash) {
            throw 'Run Update before reconfiguring the legacy installation.'
        }
    }
    $checker = if ($installed) { $exe } else { $source }
    if ($Generate) { Assert-StudyDictionary $checker $data.lexicon }
    $report = & $checker -db $path -check | Out-String -Stream
    if ($LASTEXITCODE) { throw 'Study DB initialization failed.' }
    if ($Database -and $config.database -ne $path -and $report[0] -notlike 'generation paused after restore*') {
        throw 'Changing the study DB requires a new -restore result with generation still on hold.'
    }
    $report
    if (!$installed) { Set-StudyFile $source $exe }
    Set-StudyFile $PSCommandPath $launcher
    $draft = Join-Path $root ([IO.Path]::GetRandomFileName())
    try {
        [IO.File]::WriteAllText($draft, ($data | ConvertTo-Json))
        Set-StudyFile $draft $settings
    } finally { [IO.File]::Delete($draft) }
    Register-StudyTask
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

function Backup-StudyBeforeUpdate {
    $snapshot = "$($config.database).before-$(Get-Date -Format yyyyMMdd-HHmmss-fff).sqlite"
    & $exe -db $config.database -backup $snapshot | Out-Host
    if ($LASTEXITCODE -or !(Test-Path -LiteralPath $snapshot)) { throw 'Pre-update backup failed.' }
    Write-Output "Pre-update backup: $snapshot"
}

function Remove-OldStudyBackups {
    # A failed update never removes older snapshots. Retry cleanup even on a no-op update.
    & $exe -db $config.database -prune-update-backups | Out-Host
    if ($LASTEXITCODE) { throw 'Update installed but backup retention failed. Retry Update.' }
}

function Update-Study {
    if ($config.generate) { Assert-StudyDictionary $source $config.lexicon }
    if ((Get-StudyTask) -or !$config.signal) {
        Update-StudyFiles
        return
    }
    # Keep the old launcher usable until the scheduled program has started.
    $null = Get-StudyLink
    $null = Get-StudyCredentials $config.project
    Assert-StudyDatabase $config.database
    $wasRunning = Test-StudyWatcher
    $saved = Join-Path $root ([IO.Path]::GetRandomFileName())
    $null = [IO.Directory]::CreateDirectory($saved)
    $files = @($exe, $launcher, $settings)
    if (Test-Path -LiteralPath $shortcut) { $files += $shortcut }
    try {
        foreach ($file in $files) { [IO.File]::Copy($file, (Join-Path $saved (Split-Path $file -Leaf))) }
        Stop-Study
        try {
            if ($config.project.StartsWith('demo-')) {
                $config | Add-Member -Force -NotePropertyName emulator -NotePropertyValue $env:FIRESTORE_EMULATOR_HOST
            }
            if ($config.generate) {
                try { $config.codex = Get-StudyCodex $config.codex } catch { Write-Warning 'Codex unavailable; starting sync only.' }
            }
            $config.PSObject.Properties.Remove('signal')
            $draft = Join-Path $saved 'new.json'
            [IO.File]::WriteAllText($draft, ($config | ConvertTo-Json))
            Set-StudyFile $draft $settings
            Update-StudyFiles
            if ($wasRunning) { Start-Study }
        } catch {
            if (Get-StudyTask) {
                Stop-Study
                $folder.DeleteTask($taskName, 0)
            }
            foreach ($file in $files) { Set-StudyFile (Join-Path $saved (Split-Path $file -Leaf)) $file }
            if ($wasRunning) {
                Start-Process -FilePath $shell -ArgumentList $arguments -WorkingDirectory $root -WindowStyle Hidden
            }
            throw
        }
    } finally {
        foreach ($item in [IO.Directory]::GetFiles($saved)) { [IO.File]::Delete($item) }
        [IO.Directory]::Delete($saved)
    }
}

function Test-StudyResume {
    $task = Get-StudyTask
    # Keep retries armed even if Update lands between a crash and the next
    # tick. Stop re-registers the logon trigger, so older runs do not count.
    $running = $task -and ($task.State -eq 4 -or $task.Definition.Triggers.Count -eq 2)
    if ($task -and !$running -and $task.Definition.RegistrationInfo.Date) {
        $running = $task.LastRunTime -gt [datetime]$task.Definition.RegistrationInfo.Date
    }
    return $running
}

function Update-StudyFiles {
    Assert-StudyDatabase $config.database
    $new = Get-FileHash -LiteralPath $source
    $old = Get-FileHash -LiteralPath $exe
    Publish-StudyRollback $old.Hash
    $null = Get-StudyLink
    $null = Get-StudyCredentials $config.project
    $running = Test-StudyResume
    Stop-Study
    try {
        if (Test-StudyLock $config.database) { throw 'Stop the external study service first.' }
        if ($new.Hash -ne $old.Hash) {
            Backup-StudyBeforeUpdate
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
        Register-StudyTask
        if ($new.Hash -ne $old.Hash) { Publish-StudyRollback $new.Hash }
    } finally { if ($running) { Start-Study } }
    Remove-OldStudyBackups
}

function Show-Study {
    $db = $config.database
    Write-Output "Autostart: $((Get-StudyTask).Enabled)  Task running: $(Test-StudyRunning)  DB locked: $(Test-StudyLock $db)"
    Write-Output "DB: $db  Generation enabled: $($config.generate)  FCM enabled: $(Test-StudyFcm)"
    if (Test-Path -LiteralPath $state) { Get-Content -LiteralPath $state }
    $latest = Get-ChildItem -LiteralPath "$db.backups" -Filter 'study-auto-????-??-??.sqlite' -File -ErrorAction SilentlyContinue |
        Sort-Object Name -Descending | Select-Object -First 1
    if ($latest) { Write-Output "Last daily backup: $($latest.FullName)" }
    $log = "$db.log"
    if (Test-Path -LiteralPath $log) { Get-Content -LiteralPath $log -Tail 5 -Encoding UTF8 }
    Assert-StudyDatabase $db
    if (Test-Path -LiteralPath $exe) {
        & $exe -db $db -check | Out-Host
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
$scheduler = New-Object -ComObject Schedule.Service
$scheduler.Connect()
$folder = $scheduler.GetFolder('\')
$userSid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$taskName = "Language Study - $userSid"
if ($StartupFolder -ne [Environment]::GetFolderPath('Startup')) {
    $taskName += " - $(Split-Path (Split-Path $StartupFolder) -Leaf)"
}
$guard = $null
try {
    if ($Action -ne 'Status') {
        $guard = [IO.File]::Open("$root\management.lock", 'OpenOrCreate', 'ReadWrite', 'None')
    }
    $config = $null
    if (Test-Path -LiteralPath $settings) { $config = [IO.File]::ReadAllText($settings) | ConvertFrom-Json }
    if ($config.lexicon -and $Action -notin 'UpdateLexicon','Status' -and
        (Test-Path -LiteralPath (Join-Path (Split-Path $config.lexicon) 'lexicon.update.json'))) {
        throw 'Finish the interrupted UpdateLexicon first.'
    }
    switch ($Action) {
        'Install'   { Install-Study }
        'Start'     { Start-Study }
        'Stop'      { Stop-Study }
        'Status'    { Show-Study }
        'SendHint'  { Send-StudyHint }
        'Update'    { Update-Study }
        'UpdateLexicon' {
            . "$PSScriptRoot\Lexicon.ps1"
            Update-StudyLexicon
        }
        'Uninstall' {
            $null = Get-StudyLink
            Stop-Study
            if (Get-StudyTask) { $folder.DeleteTask($taskName, 0) }
            [IO.File]::Delete($shortcut)
            [IO.File]::Delete($launcher)
            # Windows can keep a just-exited image mapped briefly.
            for ($retry = 0; ; $retry++) {
                try { [IO.File]::Delete($exe); break } catch [UnauthorizedAccessException] {
                    if ($retry -ge 20) { throw }
                    Start-Sleep -Milliseconds 100
                }
            }
            Write-Output 'Autostart and program removed. Database, backups, settings and credentials retained.'
        }
    }
} finally { if ($guard) { $guard.Dispose() } }
