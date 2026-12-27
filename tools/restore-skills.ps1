# Run in PowerShell 7. Keep third-party sources outside the tracked project.
[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$project = Split-Path -Parent $PSScriptRoot
$destination = Join-Path $project '.agents/skills'

function Install-ProjectSkills($Repository, $Revision, $License, $Paths) {
    $name = $Repository.Split('/')[-1]
    $clone = Join-Path $project "data/tools/$name"
    if (!(Test-Path -LiteralPath $clone)) {
        git clone --no-checkout "https://github.com/$Repository.git" $clone
        if ($LASTEXITCODE) { throw "Cannot clone $Repository" }
    }
    $url = git -C $clone remote get-url origin
    if ($url -ne "https://github.com/$Repository.git") { throw "Unexpected origin in $clone" }
    $archive = Join-Path ([IO.Path]::GetTempPath()) ("study-skills-" + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $archive | Out-Null
    try {
        git -C $clone archive -o "$archive/source.zip" $Revision -- $License @Paths
        if ($LASTEXITCODE) { throw "Cannot export $Repository at $Revision" }
        Expand-Archive -LiteralPath "$archive/source.zip" -DestinationPath $archive
        foreach ($path in $Paths) {
            $source = Join-Path $archive $path
            $target = Join-Path $destination (Split-Path -Leaf $path)
            Copy-Item -LiteralPath "$archive/$License" -Destination $source
            if (Test-Path -LiteralPath $target) {
                Write-Host "Keeping existing $target"
                continue
            }
            Copy-Item -LiteralPath $source -Destination $target -Recurse
            Write-Host "Installed $target"
        }
    } finally {
        if ((Split-Path -Leaf $archive) -match '^study-skills-[0-9a-f-]{36}$' -and
            (Resolve-Path -LiteralPath $archive).Path -eq [IO.Path]::GetFullPath($archive)) {
            Remove-Item -LiteralPath $archive -Recurse
        }
    }
}

New-Item -ItemType Directory -Path $destination -Force | Out-Null
Install-ProjectSkills 'android/skills' 'c3391a1fd07434c7d4e4b34838cbca26e5f569d0' 'LICENSE.txt' @(
    'jetpack-compose/adaptive', 'jetpack-compose/jetpack-compose-performance',
    'navigation/navigation-3', 'performance/anr-audit-and-fix', 'system/edge-to-edge',
    'testing/testing-setup'
)
Install-ProjectSkills 'heydamir/unslop' '7b01aa91a3f0074dadc00d6d4b3d098ab12dcbfd' 'LICENSE' @('skills/unslop')
