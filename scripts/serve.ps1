# Run on the Windows host. Ctrl+C stops this foreground share.
$ErrorActionPreference = 'Stop'
$upstream = 'http://127.0.0.1:8080'
$health = Invoke-RestMethod -Uri "$upstream/api/health" -TimeoutSec 5
if ($health.status -ne 'ok') {
    throw "Mahjong Score health check failed at $upstream/api/health"
}
tailscale serve --https=8443 $upstream
exit $LASTEXITCODE
