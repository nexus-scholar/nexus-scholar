$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

. .\toolchain.ps1
& go.exe test ./...
if ($LASTEXITCODE -ne 0) { throw 'Go unit verification failed.' }
& go.exe build -o nexus-app.exe .
if ($LASTEXITCODE -ne 0) { throw 'Local app build failed.' }

$runSuffix = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(4)).ToLowerInvariant()
$state = ".test-runs/workspace-bundle-$runSuffix"
$socket=[System.Net.Sockets.TcpListener]::new([System.Net.IPAddress]::Loopback,0)
$socket.Start()
try { $port=$socket.LocalEndpoint.Port } finally { $socket.Stop() }
$env:APP_KEY = 'base64:' + [Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:SERVER_HOST = '127.0.0.1'
$env:SERVER_PORT = $port
$env:APP_URL = "http://127.0.0.1:$($port)"
$env:DATABASE_URL = "sqlite:$($state)/audit.sqlite"
$env:SESSION_DRIVER = 'database'
$env:CACHE_STORE = 'memory'
$env:QUEUE_CONNECTION = 'sync'
$env:APP_ENV = 'local'
$env:APP_DEBUG = 'false'
$env:OTEL_SDK_DISABLED = 'true'
$env:INERTIA_SSR = 'false'
$origin = "http://127.0.0.1:$port"
$testState = Join-Path $PSScriptRoot $state
New-Item -ItemType Directory -Force -Path $testState | Out-Null
$ErrorActionPreference = 'Continue'
& .\nexus-app.exe migrate --force
if ($LASTEXITCODE -ne 0) { throw 'Test database migrations failed.' }
& .\nexus-app.exe db:seed --force
if ($LASTEXITCODE -ne 0) { throw 'Synthetic test account seeding failed.' }
$ErrorActionPreference = 'Stop'
$stdout = Join-Path $testState 'server.log'
$stderr = Join-Path $testState 'server-error.log'
$process = Start-Process -FilePath (Join-Path $PSScriptRoot 'nexus-app.exe') -ArgumentList 'serve' -PassThru -WindowStyle Hidden -RedirectStandardOutput $stdout -RedirectStandardError $stderr
try {
    $ready = $false
    for ($attempt = 0; $attempt -lt 80; $attempt++) {
        if ($process.HasExited) { throw "App exited with code $($process.ExitCode)." }
        try { $null = Invoke-WebRequest "$origin/login" -TimeoutSec 2; $ready = $true; break } catch { Start-Sleep -Milliseconds 250 }
    }
    if (-not $ready) { throw "Local app did not become ready. stdout: $(Get-Content -Raw $stdout -ErrorAction SilentlyContinue) stderr: $(Get-Content -Raw $stderr -ErrorAction SilentlyContinue)" }

    foreach ($route in '/up','/api/version','/framework') {
        $response=Invoke-WebRequest "$origin$route"
        if ($response.StatusCode -ne 200) { throw "Framework route $route is not available." }
    }
    function New-LoginSession([string]$email, [string]$password) {
        $session = [Microsoft.PowerShell.Commands.WebRequestSession]::new()
        $page = (Invoke-WebRequest "$origin/login" -WebSession $session).Content
        $token = [regex]::Match($page, 'name="_token" value="([^"]+)"').Groups[1].Value
        if (-not $token) { throw 'Login form CSRF token was missing.' }
        $null = Invoke-WebRequest -Uri "$origin/login" -Method Post -WebSession $session -Body @{_token=$token;email=$email;password=$password}
        $homeResponse = Invoke-WebRequest "$origin/" -WebSession $session -SkipHttpErrorCheck
        if ($homeResponse.StatusCode -ne 200 -or $homeResponse.Content -notmatch 'Sign out') { throw "Sign-in did not establish a workspace session for $email." }
        return $session
    }
    function Get-Token([Microsoft.PowerShell.Commands.WebRequestSession]$session, [string]$path) {
        $page = Invoke-WebRequest "$origin$path" -WebSession $session
        return [regex]::Match($page.Content, 'name="_token" value="([^"]+)"').Groups[1].Value
    }
    function Post-Form([Microsoft.PowerShell.Commands.WebRequestSession]$session, [string]$path, [hashtable]$fields) {
        return Invoke-WebRequest -Uri "$origin$path" -Method Post -WebSession $session -Body $fields -SkipHttpErrorCheck
    }

    $owner = New-LoginSession 'owner@nexus.local' 'nexus-owner-demo'
    $risCopy = Join-Path $testState 'example.ris'
    $protocolCopy = Join-Path $testState 'protocol.json'
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'nexus\example.ris') -Destination $risCopy
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'nexus\protocol.json') -Destination $protocolCopy
    $token = Get-Token $owner '/'
    $risReplay = Invoke-WebRequest -Uri "$origin/imports" -Method Post -WebSession $owner -Form @{_token=$token;ris=(Get-Item $risCopy);protocol=(Get-Item $protocolCopy)}
    if ($risReplay.Content -notmatch 'Import verified' -or $risReplay.Content -notmatch 'Source bytes match SHA-256') { throw 'The existing RIS upload and replay flow stopped working.' }
    $projectPage = Invoke-WebRequest "$origin/projects/imports" -WebSession $owner
    $bundlePath = Join-Path $PSScriptRoot 'nexus\fixtures\native-open-project.nexus.json'
    $firstUpload = Join-Path $testState 'valid-first.json'
    $retryUpload = Join-Path $testState 'valid-retry.json'
    Copy-Item -LiteralPath $bundlePath -Destination $firstUpload
    Copy-Item -LiteralPath $bundlePath -Destination $retryUpload
    $token = [regex]::Match($projectPage.Content, 'name="_token" value="([^"]+)"').Groups[1].Value
    $first = Invoke-WebRequest -Uri "$origin/projects/imports" -Method Post -WebSession $owner -Form @{_token=$token;bundle=(Get-Item $firstUpload)}
    $targetId = [regex]::Match($first.Content, '<p>Import: ([A-Za-z0-9-]+)</p>').Groups[1].Value
    if (-not $targetId) { throw "Import failed (HTTP $($first.StatusCode)): $($first.Content)" }
    $importPath = "/projects/imports/$targetId"
    if ($first.StatusCode -ne 200 -or $first.Content -notmatch 'Preserved files and lineage') { throw 'Initial bundle import did not produce a verified read-only import.' }
    $token = Get-Token $owner '/projects/imports'
    $retry = Invoke-WebRequest -Uri "$origin/projects/imports" -Method Post -WebSession $owner -Form @{_token=$token;bundle=(Get-Item $retryUpload)}
    $retryId = [regex]::Match($retry.Content, '<p>Import: ([A-Za-z0-9-]+)</p>').Groups[1].Value
    if ($retryId -ne $targetId) { throw 'Exact import retry created a second import.' }

    $tampered = Join-Path $testState 'tampered.json'
    $bundle = Get-Content -Raw $bundlePath | ConvertFrom-Json
    $firstFile = $bundle.files.PSObject.Properties | Select-Object -First 1
    $encoded = $firstFile.Value
    $firstFile.Value = $(if ($encoded[0] -eq 'A') { 'B' + $encoded.Substring(1) } else { 'A' + $encoded.Substring(1) })
    $bundle | ConvertTo-Json -Compress -Depth 100 | Set-Content -Encoding utf8 $tampered
    $token = Get-Token $owner '/projects/imports'
    $bad = Invoke-WebRequest -Uri "$origin/projects/imports" -Method Post -WebSession $owner -Form @{_token=$token;bundle=(Get-Item $tampered)} -SkipHttpErrorCheck
    if ($bad.StatusCode -ne 422) { throw "Tampered bundle should be rejected with 422, received $($bad.StatusCode)." }

    $member = New-LoginSession 'member@nexus.local' 'nexus-member-demo'
    $cross = Invoke-WebRequest "$origin$importPath" -WebSession $member -SkipHttpErrorCheck
    if ($cross.StatusCode -ne 404) { throw "Cross-workspace project read should be 404, received $($cross.StatusCode)." }
    $token = Get-Token $member '/'
    $switch = Post-Form $member '/workspaces/switch' @{_token=$token;workspace_id='WSP-owner'}
    if ($switch.StatusCode -ne 403) { throw 'A non-member switched into another workspace.' }

    $token = Get-Token $owner '/'
    $created = Post-Form $owner '/workspaces' @{_token=$token;name='Verification workspace'}
    $createdId = [regex]::Match($created.Content, '<option value="(WSP-[a-f0-9]+)" selected').Groups[1].Value
    if (-not $createdId -or $created.Content -notmatch 'Verification workspace') { throw 'Owner could not create and switch to a workspace.' }
    $token = Get-Token $owner '/'
    $null = Post-Form $owner '/workspaces/switch' @{_token=$token;workspace_id='WSP-owner'}

    $token = Get-Token $owner '/'
    $null = Post-Form $owner '/workspaces/members' @{_token=$token;email='member@nexus.local';action='add'}
    $token = Get-Token $member '/'
    $null = Post-Form $member '/workspaces/switch' @{_token=$token;workspace_id='WSP-owner'}
    $joined = Invoke-WebRequest "$origin$importPath" -WebSession $member
    if ($joined.StatusCode -ne 200) { throw 'A workspace member could not read the shared workspace import.' }
    $token = Get-Token $owner '/'
    $null = Post-Form $owner '/workspaces/members' @{_token=$token;email='member@nexus.local';action='remove'}
    $revoked = Invoke-WebRequest "$origin$importPath" -WebSession $member -SkipHttpErrorCheck
    if ($revoked.StatusCode -ne 404) { throw 'Removed workspace member retained access to the import.' }

    $catalog = Invoke-WebRequest "$origin/api/v1/inception/templates" -WebSession $owner
    if (((($catalog.Content | ConvertFrom-Json).items | ForEach-Object id) -join ',') -ne 'PRISMA_SLR,SCOPING_REVIEW,RAPID_EVIDENCE') { throw 'Inception catalog changed.' }
    $anonymous = Invoke-WebRequest "$origin/api/v1/inception/templates" -SkipHttpErrorCheck
    if ($anonymous.StatusCode -ne 401) { throw 'Inception recipe catalog is not guarded by sign-in.' }
    $previewToken = Get-Token $owner '/'
    $fixture = 'internal/inception/testdata/advanced'
    $request = @{Uri="$origin/api/v1/inception/preview"; Method='Post'; WebSession=$owner; ContentType='application/json'; Headers=@{'X-CSRF-TOKEN'=$previewToken}; SkipHttpErrorCheck=$true}
    $preview = Invoke-WebRequest @request -InFile "$fixture.intent.json"
    if ($preview.StatusCode -ne 200) { throw "Preview failed with HTTP $($preview.StatusCode) ${preview}" }
    $previewData = $preview.Content | ConvertFrom-Json
    if ($previewData.protocol_fingerprint -ne (Get-Content -Raw "$fixture.sha256").Trim() -or $previewData.canonical_protocol -cne (Get-Content -Raw "$fixture.protocol.json") -or $previewData.written.Count -ne 0) { throw 'Preview drifted from Python or reported a write.' }
    $invalidPreview = Invoke-WebRequest @request -Body '{"unexpected":true}'
    if ($invalidPreview.StatusCode -ne 422) { throw 'Preview allowed invalid intent.' }
    'PASS: Inception catalog, authenticated read-only preview, exact Python bytes and hash, invalid intent refusal.'
    if ($env:NEXUS_PLAYWRIGHT_MODULE) {
        & node .\browser-check.cjs $origin
        if ($LASTEXITCODE -ne 0) { throw 'Browser verification failed.' }
    }
    'PASS: seeded RIS upload and replay; sign-in for both accounts; workspace creation and switching; owner/member add and remove; membership-gated reads and cross-workspace denial; exact native import retry; tampered bundle rejection; source file hashes retained.'
}
finally {
    if (-not $process.HasExited) { Stop-Process -Id $process.Id -Force }
}
