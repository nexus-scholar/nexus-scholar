# Optional existing SDK/cache for this Windows PC. Standard Go also works.
$env:GOTELEMETRY='off'
$env:GOWORK='off'
$env:CGO_ENABLED='0'
$cache=Join-Path $HOME 'Documents\nexus-web-sync-lab-20261208\tools'
if (Test-Path -LiteralPath "$cache\go\bin\go.exe") {
    $env:GOROOT="$cache\go"
    $env:GOMODCACHE="$cache\gopath\pkg\mod"
    $env:GOCACHE="$cache\buildcache"
    $env:Path="$env:GOROOT\bin;$env:Path"
    $env:GOTOOLCHAIN='local'
}
