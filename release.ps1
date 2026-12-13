# Builds a stamped release binary and, when Inno Setup is installed, the
# Windows installer. Run from anywhere; it works in the repository root.
[CmdletBinding()]
param(
    [ValidatePattern('^\d+\.\d+\.\d+')]
    [string]$Version = '0.1.0',
    [switch]$SkipTests,
    [switch]$SkipDependencies,
    [switch]$SkipInstaller
)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

if (-not $SkipTests) {
    & .\verify-local.ps1
}

if (-not $SkipDependencies) {
    & npm.cmd ci
    if ($LASTEXITCODE -ne 0) { throw 'npm ci failed.' }
}
& npm.cmd run build
if ($LASTEXITCODE -ne 0) { throw 'Frontend build failed.' }

New-Item -ItemType Directory -Force -Path dist | Out-Null
$commit = (& git.exe rev-parse --short HEAD).Trim()
$builtAt = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
$ldflags = "-s -w -X app/internal/version.Version=$Version -X app/internal/version.Commit=$commit -X app/internal/version.BuiltAt=$builtAt"
& go.exe build -trimpath -ldflags $ldflags -o dist\nexus.exe .
if ($LASTEXITCODE -ne 0) { throw 'Go build failed.' }

Write-Host "Built dist\nexus.exe (version $Version, commit $commit)."

if ($SkipInstaller) { return }
$iscc = Get-Command iscc.exe -ErrorAction SilentlyContinue
$isccPath = if ($iscc) { $iscc.Source } else { $null }
if (-not $isccPath) {
    $candidates = @(
        (Join-Path $env:LOCALAPPDATA 'Programs\Inno Setup 6\ISCC.exe'),
        (Join-Path ${env:ProgramFiles(x86)} 'Inno Setup 6\ISCC.exe'),
        (Join-Path $env:ProgramFiles 'Inno Setup 6\ISCC.exe')
    )
    $isccPath = $candidates | Where-Object { Test-Path $_ } | Select-Object -First 1
}
if (-not $isccPath) {
    Write-Warning 'Inno Setup (iscc.exe) not found; skipped the installer. Install Inno Setup 6 to produce dist\NexusScholar-*-setup.exe.'
    return
}
& $isccPath "/DAppVersion=$Version" packaging\nexus-scholar.iss
if ($LASTEXITCODE -ne 0) { throw 'Installer build failed.' }
Write-Host "Built dist\NexusScholar-$Version-setup.exe."
