# CyberDitto agent launcher (runs as SYSTEM at every boot of a twin).
# labd attaches a "guest tools" CD to every twin; if it carries an agent,
# that copy is installed first, so the agent can be updated without
# rebuilding the golden image. Then the agent runs in the foreground; the
# scheduled task restarts it if it exits.
$ErrorActionPreference = 'Stop'
$root = 'C:\CyberDitto'
foreach ($d in Get-PSDrive -PSProvider FileSystem) {
    $src = Join-Path $d.Root 'cyberditto\guest'
    if (Test-Path (Join-Path $src 'agent.exe')) {
        foreach ($f in 'agent.exe', 'collector.exe', 'agent.json') {
            $p = Join-Path $src $f
            if (Test-Path $p) { Copy-Item -Force $p $root }
        }
        break
    }
}
if (-not (Test-Path "$root\agent.exe")) { Start-Sleep -Seconds 30; exit 1 }
& "$root\agent.exe" -config "$root\agent.json"
exit $LASTEXITCODE
