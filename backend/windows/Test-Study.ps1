# Requires Python 3 for the shared dictionary fixture. Run after go build -ldflags -H=windowsgui -o bin/study-task.exe ./cmd/server from backend on Windows.
# Both the Startup shortcut and the user profile are isolated. No Firebase
# server, account, credentials or model adapter is required.
[CmdletBinding()]
param(
    [string] $Binary,
    [string] $PreviousBinary
)
$ErrorActionPreference = 'Stop'
& "$PSScriptRoot\Test-Lexicon.ps1"
if (!$Binary) { $Binary = Join-Path $PSScriptRoot '..\bin\study-task.exe' }
$temp = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$folder = Join-Path $temp "Study lifecycle $([guid]::NewGuid())"
$profileRoot = Join-Path $folder 'profile'
$startup = Join-Path $folder 'startup'
$program = Join-Path $folder 'backend\windows\Study.ps1'
$build = Join-Path $folder 'backend\bin\study-task.exe'
$db = Join-Path $profileRoot 'language-study\study.sqlite'
$runtime = Join-Path $profileRoot 'LanguageStudy'
$exe = Join-Path $runtime 'study.exe'
$link = Join-Path $startup 'Language Study.lnk'
$envBefore = $env:LOCALAPPDATA, $env:APPDATA, $env:FIRESTORE_EMULATOR_HOST, $env:Path, $env:CODEX_PATH

function Invoke-TestStudy($action) {
    & $program $action -StartupFolder $startup @args
}

function Assert-Refused([scriptblock] $attempt, [string] $match) {
    try { & $attempt } catch {
        if ($_.Exception.Message -like $match) { return }
        throw
    }
    throw "Expected failure: $match"
}

function Get-TestService {
    Get-Process -Name study -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $exe }
}

try {
    foreach ($dir in 'backend\bin', 'backend\windows', 'profile', 'startup') {
        $null = [IO.Directory]::CreateDirectory((Join-Path $folder $dir))
    }
    Copy-Item -LiteralPath "$PSScriptRoot\Study.ps1" -Destination $program
    Copy-Item -LiteralPath "$PSScriptRoot\Lexicon.ps1" -Destination (Split-Path $program)
    if ($PreviousBinary) { Copy-Item -LiteralPath $PreviousBinary -Destination $build }
    else { Copy-Item -LiteralPath $Binary -Destination $build }
    $env:LOCALAPPDATA = $env:APPDATA = $profileRoot
    $env:FIRESTORE_EMULATOR_HOST = $null
    Assert-Refused { & $program Install -StartupFolder $startup -Project testing-only -Owner test } '*ADC*'
    if (Test-Path -LiteralPath $db) { throw 'Missing ADC created a production DB.' }
    $env:FIRESTORE_EMULATOR_HOST = '127.0.0.1:1'
    $install = @{ StartupFolder=$startup; Project='demo-test'; Owner='study-owner' }
    Assert-Refused { & $program Install @install -Fcm } '*production project*'
    $null = [IO.Directory]::CreateDirectory((Split-Path $db))
    [IO.File]::WriteAllText($db, 'unrelated')
    Assert-Refused { & $program Install @install } '*already exists*'
    Move-Item -LiteralPath $db -Destination "$db.unrelated"
    Assert-Refused { & $program Install @install -Database "$db.unrelated" } '*DB initialization failed*'
    if ([IO.File]::ReadAllText("$db.unrelated") -ne 'unrelated') { throw 'Modified the rejected database.' }
    & $build -db "$db.unrestored" -check | Out-Host
    if ($LASTEXITCODE) { throw 'Failed to prepare a database without a restore hold.' }
    Assert-Refused { & $program Install @install -Database "$db.unrestored" } '*requires a new -restore*'
    if (Test-Path -LiteralPath $exe) { throw 'Failed first install left an executable.' }
    # Retry with the lone executable left by an older installer.
    Copy-Item -LiteralPath $build -Destination $exe
    & $program Install @install
    & $program Install @install
    Assert-Refused { Invoke-TestStudy SendHint } '*Enable FCM*'
    if ((Test-Path -LiteralPath $link) -or !(Test-Path -LiteralPath $db)) { throw 'Old sign-in link remains or DB missing.' }
    if ((Get-Content -LiteralPath "$runtime\settings.json" -Raw | ConvertFrom-Json).generate) {
        throw 'Generation must be opt-in.'
    }
    if ($PreviousBinary) {
        $willReplace = (Get-FileHash $build).Hash -ne (Get-FileHash $Binary).Hash
        Copy-Item -LiteralPath $Binary -Destination $build -Force
        Invoke-TestStudy Update
        $backups = @(Get-ChildItem -LiteralPath (Split-Path $db) -Filter '*.before-*.sqlite')
        if ($backups.Count -ne [int]$willReplace) {
            throw 'Update should back up the database only when replacing the binary.'
        }
    }
    # Exercise an actual binary change even when CI supplies only today's build.
    $previous = Join-Path $runtime 'rollback.zip'
    foreach ($stamp in '20200101-010101-000','20200102-010101-000') {
        & $exe -db $db -backup "$db.before-$stamp.sqlite" | Out-Host
        if ($LASTEXITCODE) { throw 'Test snapshot failed.' }
    }
    # A PE overlay changes the hash without affecting the runnable test executable.
    $stream = [IO.File]::OpenWrite($exe)
    try { $stream.Position = $stream.Length; $stream.WriteByte(1) } finally { $stream.Dispose() }
    $oldHash = (Get-FileHash $exe).Hash
    Add-Content -LiteralPath "$runtime\Study.ps1" -Value '# previous launcher' -Encoding ASCII
    $oldLauncher = (Get-FileHash "$runtime\Study.ps1").Hash
    # Simulate a reader blocking only the publication of the rollback slot.
    $reader = [IO.File]::Open($previous, 'OpenOrCreate', 'ReadWrite', 'Read')
    try {
        $failed = $false
        try { Invoke-TestStudy Update } catch { $failed = $true }
        if (!$failed -or (Get-FileHash $exe).Hash -ne (Get-FileHash $build).Hash -or
            (Get-FileHash "$runtime\Study.ps1").Hash -ne (Get-FileHash $program).Hash) {
            throw 'Expected a pending archive after the executable changed.'
        }
    } finally { $reader.Dispose() }
    Invoke-TestStudy Update
    $expanded = Join-Path $folder 'previous'
    Expand-Archive -LiteralPath $previous -DestinationPath $expanded
    if ((Get-FileHash "$expanded\study.exe").Hash -ne $oldHash -or
        (Get-FileHash "$expanded\Study.ps1").Hash -ne $oldLauncher) {
        throw 'Rollback archive does not contain the previous installation.'
    }
    $pair = @(Get-ChildItem -LiteralPath (Split-Path $db) -Filter '*.before-*.sqlite')
    if ($pair.Count -ne 2 -or (Test-Path -LiteralPath "$db.before-20200101-010101-000.sqlite")) {
        throw 'Update failed to rotate pre-update backups.'
    }
    $archiveHash = (Get-FileHash $previous).Hash
    Invoke-TestStudy Update
    if ((Get-FileHash $previous).Hash -ne $archiveHash -or !(Test-Path -LiteralPath $pair[0].FullName)) {
        throw 'No-op update changed the rollback set.'
    }
    # Multiple installations must resolve to one executable, never a joined
    # command line. Do not launch any of these placeholder dependencies.
    $adapter = 'backend\acp\node_modules\@agentclientprotocol\codex-acp\dist\index.js'
    foreach ($name in 'first\node.exe','second\node.exe','first\codex.exe','second\codex.exe',
        'pipeline\data\lexicon.sqlite',$adapter) {
        $null = New-Item -ItemType File -Path (Join-Path $folder $name) -Force
    }
    $env:Path = "$folder\first;$folder\second;$env:Path"
    $env:CODEX_PATH = $null
    $dictionary = Join-Path $folder 'pipeline\data\lexicon.sqlite'
    $before = (Get-FileHash -LiteralPath "$runtime\settings.json").Hash
    Assert-Refused { & $program Install @install -Generate } '*Incompatible dictionary*'
    if ((Get-FileHash -LiteralPath "$runtime\settings.json").Hash -ne $before) {
        throw 'A rejected dictionary changed the installed settings.'
    }
    [IO.File]::Move($dictionary, "$dictionary.empty")
    $pipeline = (Resolve-Path -LiteralPath "$PSScriptRoot\..\..\pipeline").Path
    $previousPath = $env:PYTHONPATH
    try {
        $env:PYTHONPATH = Join-Path $pipeline 'src'
        & python.exe -X utf8 "$pipeline\tests\relay_fixture.py" $dictionary
        if ($LASTEXITCODE) { throw 'Failed to prepare a temporary dictionary.' }
    } finally { $env:PYTHONPATH = $previousPath }
    & $program Install @install -Generate
    $paths = Get-Content -LiteralPath "$runtime\settings.json" -Raw | ConvertFrom-Json
    if ($paths.adapter -ne (Join-Path $folder $adapter)) { throw 'Expected the backend ACP adapter.' }
    if ($paths.node -isnot [string] -or $paths.node -ne "$folder\first\node.exe" -or
        $paths.codex -isnot [string] -or $paths.codex -ne "$folder\first\codex.exe") {
        throw 'Expected a single Node and Codex executable in PATH order.'
    }
    # A dictionary replaced outside the updater must also pass the new binary's checks.
    [IO.File]::Replace("$dictionary.empty", $dictionary, [NullString]::Value)
    Assert-Refused { Invoke-TestStudy Update } '*Incompatible dictionary*'
    & $program Install @install
    Assert-Refused { Invoke-TestStudy UpdateLexicon } '*configured for generation*'
    Invoke-TestStudy Start
    Invoke-TestStudy Start
    $service = @(Get-TestService)
    if ($service.Count -ne 1) { throw 'Start should run exactly one service.' }
    if ($service[0].MainWindowHandle -ne 0) { throw 'Unexpected service window.' }
    # Only interrupt the child from this temporary installation.
    $service[0].Kill()
    for ($i = 0; $i -lt 700; $i++) {
        Start-Sleep -Milliseconds 150
        $replacement = @(Get-TestService)
        if ($replacement.Count -eq 1 -and $replacement[0].Id -ne $service[0].Id) { break }
    }
    if ($replacement.Count -ne 1 -or $replacement[0].Id -eq $service[0].Id) { throw 'No crash recovery.' }
    if ($replacement[0].MainWindowHandle -ne 0) { throw 'Unexpected replacement window.' }
    # Update in the retry interval must not lose the scheduled restart.
    $replacement[0].Kill()
    if (!$replacement[0].WaitForExit(5000)) { throw 'Test process did not exit.' }
    Invoke-TestStudy Update
    if (@(Get-TestService).Count -ne 1) { throw 'Update left the service stopped.' }
    Invoke-TestStudy Status
    Invoke-TestStudy Stop
    Invoke-TestStudy Stop
    Invoke-TestStudy Update
    Start-Sleep -Seconds 65
    if (Get-TestService) { throw 'Stop left a process running or allowed a retry.' }
    Move-Item -LiteralPath $db -Destination "$db.saved"
    Assert-Refused { Invoke-TestStudy Status } '*missing or empty*'
    Assert-Refused { Invoke-TestStudy Start } '*missing or empty*'
    Assert-Refused { & $program Install @install } '*missing or empty*'
    if (Test-Path -LiteralPath $db) { throw 'Silently recreated a missing DB.' }
    Move-Item -LiteralPath "$db.saved" -Destination $db
    $backup = (Get-ChildItem -LiteralPath "$db.backups" -Filter 'study-auto-*.sqlite' | Select-Object -First 1).FullName
    Assert-Refused { & $program Install @install -Database $backup } '*snapshot directly*'
    $copy = "$db.copy"
    Copy-Item -LiteralPath $backup -Destination $copy
    Assert-Refused { & $program Install @install -Database $copy } '*requires a new -restore*'
    $recovered = "$db.recovered"
    & $exe -restore $backup -db $recovered | Out-Host
    if ($LASTEXITCODE) { throw 'Restore failed.' }
    $lock = [IO.File]::Open("$db.lock", 'Open', 'ReadWrite', 'ReadWrite')
    try {
        $lock.Lock(0, 1)
        Assert-Refused { Invoke-TestStudy Stop } '*still locked*'
        Assert-Refused { & $program Install @install -Database $recovered } '*before reconfiguring*'
    } finally { $lock.Dispose() }
    & $program Install @install -Database $recovered
    if ((Get-Content -LiteralPath "$runtime\settings.json" -Raw | ConvertFrom-Json).database -ne $recovered) {
        throw 'Recovery did not switch to the restored DB.'
    }
    Invoke-TestStudy Uninstall
    Invoke-TestStudy Uninstall
    if ((Test-Path -LiteralPath $link) -or (Test-Path -LiteralPath $exe) -or !(Test-Path -LiteralPath $db)) {
        throw 'Uninstall must remove the login shortcut and program, preserving all study data.'
    }
    # Check configuration only. Never start a service or send to this placeholder project.
    $env:LOCALAPPDATA = $env:APPDATA = Join-Path $profileRoot 'offline-settings'
    $isolated = Join-Path $env:LOCALAPPDATA 'LanguageStudy'
    $null = [IO.Directory]::CreateDirectory("$isolated\gcloud")
    @{
        type = 'impersonated_service_account'
        service_account_impersonation_url = 'https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/study-pc-sync@testing-only.iam.gserviceaccount.com:generateAccessToken'
    } | ConvertTo-Json | Set-Content "$isolated\gcloud\application_default_credentials.json" -Encoding UTF8
    $install.Project = 'testing-only'
    $env:FIRESTORE_EMULATOR_HOST = $null
    & $program Install @install -Fcm
    & $program Install @install
    if (!(Get-Content "$isolated\settings.json" -Raw | ConvertFrom-Json).fcm) { throw 'Reconfiguration lost FCM.' }
    & $program Install @install -Fcm:$false
    Assert-Refused { Invoke-TestStudy SendHint } '*Enable FCM*'
    Invoke-TestStudy Uninstall
    Write-Output 'Windows study lifecycle passed.'
} catch {
    Write-Output $_.ScriptStackTrace
    throw
} finally {
    try {
        if ((Test-Path -LiteralPath $program) -and $env:LOCALAPPDATA -in @($profileRoot, (Join-Path $profileRoot 'offline-settings'))) {
            Invoke-TestStudy Uninstall
        }
    } finally {
        $env:LOCALAPPDATA, $env:APPDATA, $env:FIRESTORE_EMULATOR_HOST, $env:Path, $env:CODEX_PATH = $envBefore
        if ((Test-Path -LiteralPath $folder) -and (Resolve-Path -LiteralPath $folder).Path -eq $folder -and
            $folder.StartsWith($temp) -and !(Get-TestService)) {
            Remove-Item -LiteralPath $folder -Force -Recurse
        }
    }
}
