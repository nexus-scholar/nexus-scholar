$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

. .\toolchain.ps1
& go.exe test ./...
if ($LASTEXITCODE -ne 0) { throw 'Go verification failed.' }
& go.exe vet ./...
if ($LASTEXITCODE -ne 0) { throw 'Go vet failed.' }

$random = New-Object byte[] 4
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try { $rng.GetBytes($random) } finally { $rng.Dispose() }
$runSuffix = -join ($random | ForEach-Object { $_.ToString('x2') })
$state = ".test-runs/local-$runSuffix"
$statePath = Join-Path $PSScriptRoot $state
New-Item -ItemType Directory -Force -Path $statePath | Out-Null
$exe = Join-Path $statePath 'nexus.exe'
& go.exe build -o $exe .
if ($LASTEXITCODE -ne 0) { throw 'Local app build failed.' }

$socket = [System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback, 0)
$socket.Start()
try { $port = $socket.LocalEndpoint.Port } finally { $socket.Stop() }

$env:NEXUS_DATA_ROOT = Join-Path $statePath 'data'
$env:NEXUS_RESEARCH_PORT = "$port"
$origin = "http://127.0.0.1:$port"
$stdout = Join-Path $statePath 'server.log'
$stderr = Join-Path $statePath 'server-error.log'
$process = Start-Process -FilePath $exe -ArgumentList 'research:serve' -PassThru -WindowStyle Hidden -RedirectStandardOutput $stdout -RedirectStandardError $stderr
try {
    $ready = $false
    for ($attempt = 0; $attempt -lt 80; $attempt++) {
        if ($process.HasExited) { throw "App exited with code $($process.ExitCode)." }
        try { $null = Invoke-WebRequest "$origin/research/launch" -UseBasicParsing -TimeoutSec 2; $ready = $true; break } catch { Start-Sleep -Milliseconds 250 }
    }
    if (-not $ready) { throw "Local app did not become ready. stdout: $(Get-Content -Raw $stdout -ErrorAction SilentlyContinue) stderr: $(Get-Content -Raw $stderr -ErrorAction SilentlyContinue)" }

    $launch = Invoke-WebRequest "$origin/research/launch" -UseBasicParsing
    if ($launch.StatusCode -ne 200 -or $launch.Content -notmatch 'Opening Nexus') { throw 'Launch page did not render.' }
    foreach ($route in '/up', '/api/version') {
        $response = Invoke-WebRequest "$origin$route" -UseBasicParsing
        if ($response.StatusCode -ne 200) { throw "Framework route $route is not available." }
    }
    'PASS: Go tests and vet; research server starts on loopback; launch page and framework routes respond.'
}
finally {
    if (-not $process.HasExited) { Stop-Process -Id $process.Id -Force }
}
