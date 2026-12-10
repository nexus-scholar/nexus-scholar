param([ValidateSet('build','init','serve','test')][string]$Action='serve')
$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
. .\toolchain.ps1
if ($Action -eq 'test') {
    & .\verify-local.ps1
    exit
}
if ($Action -eq 'build') {
    & go build -o nexus-app.exe .
    exit $LASTEXITCODE
}
if (!(Test-Path -LiteralPath .\nexus-app.exe)) { throw 'Run .\nexus.ps1 build first.' }
$env:SERVER_HOST='127.0.0.1'
$env:SERVER_PORT='18748'
$env:APP_URL="http://127.0.0.1:$env:SERVER_PORT"
$env:APP_NAME='Nexus Scholar'
$env:APP_ENV='local'
$env:APP_DEBUG='false'
$env:DATABASE_URL='sqlite:.local/nexus.sqlite'
$env:SESSION_DRIVER='database'
$env:CACHE_STORE='memory'
$env:QUEUE_CONNECTION='sync'
$env:INERTIA_SSR='false'
$env:OTEL_SDK_DISABLED='true'
New-Item -ItemType Directory -Force -Path .local | Out-Null
$keyPath=Join-Path $PSScriptRoot '.local\app-key'
if (!(Test-Path -LiteralPath $keyPath)) {
    'base64:' + [Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)) | Set-Content -LiteralPath $keyPath -NoNewline
}
$env:APP_KEY=(Get-Content -LiteralPath $keyPath -Raw).Trim()
if ($Action -eq 'init') {
    & .\nexus-app.exe migrate --force
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    & .\nexus-app.exe db:seed --force
} else {
    & .\nexus-app.exe serve
}
exit $LASTEXITCODE
