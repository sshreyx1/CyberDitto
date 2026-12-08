<#
.SYNOPSIS
  CyberDitto requirements check and setup for Windows hosts.

.DESCRIPTION
  Checks everything CyberDitto needs (hardware virtualisation, WSL2,
  Docker with /dev/kvm, toolchains, ports, configuration, the lab golden
  image and the local Copilot model) and prints what is missing with the
  exact fix. With -Fix it also does the safe, repo-local setup steps:
  writes .env with fresh random secrets, enables the commit hooks, starts
  Postgres and runs migrations, builds the lab image, starts the local
  model server and pulls the model.

  It never changes Windows features, BIOS settings, or anything outside
  this repository and Docker; those are printed as instructions instead.
  Downloading the Windows evaluation ISO additionally needs
  -AcceptWindowsEvaluation, because using it means accepting Microsoft's
  evaluation licence (90 days, not for production, no redistribution).

.EXAMPLE
  ./scripts/doctor.ps1                 # check only
  ./scripts/doctor.ps1 -Fix            # check and set up
  ./scripts/doctor.ps1 -Fix -Lab -AcceptWindowsEvaluation   # also build the lab image
#>
[CmdletBinding()]
param(
  [switch]$Fix,
  [switch]$Lab,
  [switch]$AcceptWindowsEvaluation,
  [string]$Model = 'qwen3:4b-instruct-2507-q4_K_M'
)
$ErrorActionPreference = 'Stop'
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

$script:fails = 0; $script:warns = 0
function Pass($m) { Write-Host "  [ok]   $m" -ForegroundColor Green }
function Warn($m, $fix) { $script:warns++; Write-Host "  [warn] $m" -ForegroundColor Yellow; if ($fix) { Write-Host "         -> $fix" -ForegroundColor DarkGray } }
function Fail($m, $fix) { $script:fails++; Write-Host "  [fail] $m" -ForegroundColor Red; if ($fix) { Write-Host "         -> $fix" -ForegroundColor DarkGray } }
function Section($m) { Write-Host ""; Write-Host $m -ForegroundColor Cyan }

# Windows (WinNAT, Hyper-V, WSL) reserves TCP port ranges that nothing can
# bind, Docker included. Returns the reserved range containing $port, if any.
function Get-ReservedRange([int]$port) {
  $lines = netsh interface ipv4 show excludedportrange protocol=tcp 2>$null
  foreach ($l in $lines) {
    if ($l -match '^\s*(\d+)\s+(\d+)') {
      if ($port -ge [int]$Matches[1] -and $port -le [int]$Matches[2]) { return "$($Matches[1])-$($Matches[2])" }
    }
  }
  return $null
}

# A port outside every reserved range, for moving a service's host port.
function Get-FreePort([int]$start) {
  for ($p = $start; $p -lt 65000; $p++) {
    if (-not (Get-ReservedRange $p) -and -not (Get-NetTCPConnection -LocalPort $p -ErrorAction SilentlyContinue)) { return $p }
  }
}

function Set-EnvValue([string]$key, [string]$value) {
  $text = Get-Content .env -Raw
  if ($text -match "(?m)^$key=") { $text = $text -replace "(?m)^$key=.*$", "$key=$value" } else { $text = $text.TrimEnd() + "`n$key=$value`n" }
  [System.IO.File]::WriteAllText((Join-Path $Root '.env'), $text, (New-Object System.Text.UTF8Encoding $false))
}
function Has($cmd) { [bool](Get-Command $cmd -ErrorAction SilentlyContinue) }
function Ver($s) { try { [version](($s -replace '[^\d\.]', '').Trim('.')) } catch { [version]'0.0' } }

# ---------------------------------------------------------------- host
Section 'Host'
$os = Get-CimInstance Win32_OperatingSystem
$cs = Get-CimInstance Win32_ComputerSystem
$ramGB = [math]::Round($cs.TotalPhysicalMemory / 1GB)
$cores = (Get-CimInstance Win32_Processor | Measure-Object NumberOfLogicalProcessors -Sum).Sum
$freeGB = [math]::Round((Get-PSDrive ($env:SystemDrive.TrimEnd(':'))).Free / 1GB)
Pass "$($os.Caption) build $($os.BuildNumber), $cores logical CPUs, $ramGB GB RAM"
if ($ramGB -ge 16) { Pass "RAM $ramGB GB (one twin needs 4 GB; 16 GB runs the full stack)" }
elseif ($ramGB -ge 8) { Warn "RAM $ramGB GB: the console works, but a lab twin will be tight" 'Use LABD_MAX_RUNNING=1 and close other apps while a twin runs' }
else { Fail "RAM $ramGB GB is below the 8 GB minimum" }
if ($freeGB -ge 40) { Pass "$freeGB GB free on $env:SystemDrive" }
elseif ($freeGB -ge 25) { Warn "$freeGB GB free: enough for the app, tight for the lab (ISO 5 GB + golden image ~12 GB + twins)" 'Free disk space or move Docker''s disk image to a larger drive (Docker Desktop > Settings > Resources)' }
else { Fail "$freeGB GB free on $env:SystemDrive; the lab needs about 25 GB" }
if ($cs.HypervisorPresent) { Pass 'Hardware virtualisation is on (a hypervisor is running)' }
else { Fail 'No hypervisor running: virtualisation is off or WSL2 is not installed' 'Enable Intel VT-x / AMD-V in firmware, then run: wsl --install' }
if ($os.Caption -match 'Home') { Pass 'Windows Home: no Hyper-V, which is fine; the lab uses QEMU/KVM inside WSL2/Docker' }

# ---------------------------------------------------------------- tools
Section 'Tools'
if (Has wsl) {
  $wslv = (wsl --version 2>$null | Out-String) -replace "`0", ''
  if ($wslv -match 'WSL[^\d]*([\d\.]+)') { Pass "WSL $($Matches[1])" } else { Pass 'WSL installed' }
} else { Fail 'WSL is not installed' 'Run in an elevated PowerShell: wsl --install, then reboot' }

$dockerOK = $false
if (Has docker) {
  $sv = docker version --format '{{.Server.Version}}' 2>$null
  if ($LASTEXITCODE -eq 0 -and $sv) { $dockerOK = $true; Pass "Docker engine $sv" }
  else {
    Fail 'Docker is installed but the engine is not running' 'Start Docker Desktop (it must use the WSL 2 backend)'
    if ($Fix -and (Test-Path "$env:ProgramFiles\Docker\Docker\Docker Desktop.exe")) {
      Start-Process "$env:ProgramFiles\Docker\Docker\Docker Desktop.exe"
      Write-Host '         started Docker Desktop; re-run doctor in a minute' -ForegroundColor DarkGray
    }
  }
} else { Fail 'Docker is not installed' 'winget install -e --id Docker.DockerDesktop  (then enable the WSL 2 backend)' }

if (Has go) {
  $want = Ver ((Select-String -Path services/api/go.mod -Pattern '^go ').Line -replace 'go ', '')
  $have = Ver ((go env GOVERSION) -replace 'go', '')
  if ($have -ge $want) { Pass "Go $have" } else { Warn "Go $have is older than $want (Go downloads the right toolchain automatically)" }
} else { Fail 'Go is not installed' 'winget install -e --id GoLang.Go' }

if (Has node) {
  $nv = Ver (node --version)
  if ($nv.Major -ge 24) { Pass "Node $nv" } else { Fail "Node $nv; need 24 or newer" 'winget install -e --id OpenJS.NodeJS' }
} else { Fail 'Node.js is not installed' 'winget install -e --id OpenJS.NodeJS' }
$pnpmVer = (Get-Content package.json | ConvertFrom-Json).packageManager -replace 'pnpm@', ''
if (Has pnpm) { Pass "pnpm $(pnpm --version)" }
elseif (Has npx) { Pass "pnpm not on PATH; scripts use: npx pnpm@$pnpmVer" }
if (Has task) { Pass 'Task runner' } else { Warn 'Task (taskfile.dev) not installed; optional' 'winget install -e --id Task.Task' }

# ---------------------------------------------------------------- repo
Section 'Repository'
$hooks = git config --local core.hooksPath 2>$null
if ($hooks -match '(^|[\\/])\.githooks$') { Pass 'commit-msg hook enabled (blocks AI attribution trailers)' }
else {
  Fail 'commit hooks are not enabled' 'git config core.hooksPath .githooks'
  if ($Fix) { git config core.hooksPath .githooks; Write-Host '         fixed' -ForegroundColor DarkGray }
}
$email = git config user.email 2>$null
if ($email -match 'users\.noreply\.github\.com$') { Pass 'commit identity is a GitHub no-reply address' }
else { Warn 'commits would be authored with a personal email address' 'git config --local user.email <id>+<user>@users.noreply.github.com' }

if (-not (Test-Path .env)) {
  if ($Fix) {
    # Get-Random is not a cryptographic generator; secrets come from the OS CSPRNG.
    $rand = {
      $alphabet = [char[]](([char]'0'..[char]'9') + ([char]'A'..[char]'Z') + ([char]'a'..[char]'z'))
      $bytes = New-Object byte[] 48
      [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
      -join ($bytes | ForEach-Object { $alphabet[$_ % $alphabet.Length] })
    }
    $lines = (Get-Content .env.example) `
      -replace '^CD_DATABASE_URL=.*', 'CD_DATABASE_URL=postgres://cyberditto:dev_only_password_change_me@localhost:5432/cyberditto?sslmode=disable' `
      -replace '^CD_APP_DATABASE_URL=.*', 'CD_APP_DATABASE_URL=postgres://cyberditto_app:dev_only_app_password_change_me@localhost:5432/cyberditto?sslmode=disable' `
      -replace '^CD_LAB_TOKEN=.*', "CD_LAB_TOKEN=$(& $rand)"
    # UTF-8 without a BOM: a BOM would corrupt the first key for parsers.
    [System.IO.File]::WriteAllText((Join-Path $Root '.env'), (($lines -join "`n") + "`n"), (New-Object System.Text.UTF8Encoding $false))
    Pass '.env written from .env.example with a fresh random lab token'
  } else { Fail '.env is missing' 'Run with -Fix to generate it from .env.example' }
} else {
  $envText = Get-Content .env -Raw
  if ($envText -cmatch 'CHANGE_ME') { Warn '.env still contains CHANGE_ME placeholders' }
  if ($envText -match '(?m)^CD_LAB_TOKEN=(.{32,})$') { Pass '.env present with a lab token' }
  else { Warn '.env has no CD_LAB_TOKEN of 32+ characters (needed for the real lab)' }
}

# The collector powers "Scan this PC" and is offered to other machines.
$collectorExe = Join-Path $PWD 'bin\collector.exe'
$collectorSrc = Get-ChildItem -Recurse -Filter *.go services/collector | Sort-Object LastWriteTime -Descending | Select-Object -First 1
if ((Test-Path $collectorExe) -and $collectorSrc -and (Get-Item $collectorExe).LastWriteTime -ge $collectorSrc.LastWriteTime) {
  Pass 'collector built (bin\collector.exe)'
} elseif ($Fix -and (Has 'go')) {
  Push-Location services/collector
  $env:GOOS = 'windows'; $env:GOARCH = 'amd64'
  go build -trimpath -o $collectorExe ./cmd/collector
  Remove-Item Env:GOOS, Env:GOARCH
  Pop-Location
  if (Test-Path $collectorExe) { Pass 'collector built (bin\collector.exe)' } else { Fail 'collector build failed' 'task build:collector' }
} else { Warn 'collector not built or out of date: "Scan this PC" is unavailable' 'task build:collector   (or doctor -Fix)' }

# ---------------------------------------------------------------- ports
Section 'Ports'
$ModelPort = 11434
if ((Test-Path .env) -and ((Get-Content .env -Raw) -match '(?m)^CD_AI_HOST_PORT=(\d+)')) { $ModelPort = [int]$Matches[1] }
foreach ($p in @(@{n = 3000; w = 'web console' }, @{n = 8080; w = 'API' }, @{n = 5432; w = 'Postgres' }, @{n = 7070; w = 'lab daemon' }, @{n = $ModelPort; w = 'local model server'; key = 'CD_AI_HOST_PORT' })) {
  $reserved = Get-ReservedRange $p.n
  if ($reserved) {
    if ($p.key -and $Fix -and (Test-Path .env)) {
      $new = Get-FreePort 21434
      Set-EnvValue $p.key $new
      Set-EnvValue 'CD_AI_LOCAL_URL' "http://localhost:$new"
      $script:ModelPort = $new
      Pass "$($p.n) is reserved by Windows ($reserved); moved the $($p.w) to $new in .env"
    } elseif ($p.key) {
      Fail "$($p.n) is reserved by Windows ($reserved); the $($p.w) cannot bind it" "re-run with -Fix, or set $($p.key) and CD_AI_LOCAL_URL in .env to a free port"
    } else {
      Fail "$($p.n) is reserved by Windows ($reserved); the $($p.w) cannot bind it" 'netsh interface ipv4 show excludedportrange protocol=tcp (restarting WinNAT as admin usually frees it)'
    }
    continue
  }
  $c = Get-NetTCPConnection -LocalPort $p.n -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1
  if (-not $c) { Pass "$($p.n) free ($($p.w))" }
  else {
    $proc = (Get-Process -Id $c.OwningProcess -ErrorAction SilentlyContinue).ProcessName
    if ($proc -match 'docker|wslrelay|com.docker|ollama|node|api|go') { Pass "$($p.n) in use by $proc ($($p.w), probably ours)" }
    else { Warn "$($p.n) is used by $proc; the $($p.w) needs it" }
  }
}

# ---------------------------------------------------------------- docker-backed pieces
if ($dockerOK) {
  Section 'Database'
  $pg = docker ps --filter 'name=cyberditto-dev-postgres' --format '{{.Status}}'
  if ($pg -match 'Up') { Pass "Postgres container $pg" }
  elseif ($Fix) {
    docker compose -f deploy/compose/dev.yml up -d --wait postgres | Out-Null
    Pass 'Postgres started'
    $env:MSYS_NO_PATHCONV = '1'
    Push-Location services/api
    $env:CD_DATABASE_URL = 'postgres://cyberditto:dev_only_password_change_me@localhost:5432/cyberditto?sslmode=disable'
    go run ./cmd/migrate up
    Pop-Location
    Pass 'migrations applied'
  } else { Fail 'Postgres is not running' 'docker compose -f deploy/compose/dev.yml up -d postgres' }

  Section 'Lab (real twins)'
  docker run --rm --device /dev/kvm debian:trixie-slim test -c /dev/kvm 2>$null | Out-Null
  if ($LASTEXITCODE -eq 0) { Pass 'KVM is available to containers (/dev/kvm)' }
  else { Fail 'Containers cannot use /dev/kvm, so real twins cannot run' 'Windows 11 enables nested virtualisation for WSL2 by default; update WSL (wsl --update) and Docker Desktop. Without it, CD_LAB_PROVIDER=fake still runs everything except real attacks.' }

  $vol = docker volume ls --filter name=^cyberditto-lab$ --format '{{.Name}}'
  $img = docker image ls cyberditto-lab:dev --format '{{.ID}}'
  if ($img) { Pass 'lab image built (cyberditto-lab:dev)' }
  elseif ($Fix -and $Lab) { docker compose -f deploy/compose/lab.yml build; Pass 'lab image built' }
  else { Warn 'lab image not built' 'docker compose -f deploy/compose/lab.yml build   (or doctor -Fix -Lab)' }

  $iso = $false; $golden = $false
  if ($vol) {
    docker run --rm -v cyberditto-lab:/lab debian:trixie-slim test -s /lab/iso/win11-ltsc-eval.iso; $iso = ($LASTEXITCODE -eq 0)
    docker run --rm -v cyberditto-lab:/lab debian:trixie-slim test -f /lab/golden/.complete; $golden = ($LASTEXITCODE -eq 0)
  }
  if ($golden) { Pass 'golden Windows image built' }
  elseif (docker ps --no-trunc --format '{{.Command}}' | Select-String 'golden-build') { Pass 'golden image build in progress (docker cp <container>:/lab/golden/screen.png . shows its screen)' }
  elseif ($iso) { Warn 'Windows ISO present, golden image not built yet' 'docker run --rm --device /dev/kvm -v cyberditto-lab:/lab --entrypoint golden-build cyberditto-lab:dev   (~30-60 min)' }
  else {
    Warn 'no Windows evaluation ISO in the lab volume' 'Official source: https://www.microsoft.com/evalcenter/download-windows-11-enterprise (Windows 11 Enterprise LTSC, 90-day evaluation)'
    if ($Fix -and $Lab -and $AcceptWindowsEvaluation) {
      $url = 'https://go.microsoft.com/fwlink/?linkid=2289029&clcid=0x409&culture=en-us&country=us'
      Write-Host '         downloading the Windows 11 Enterprise LTSC evaluation ISO (~4.8 GB) from Microsoft into the lab volume...' -ForegroundColor DarkGray
      docker run --rm -v cyberditto-lab:/lab curlimages/curl:8.11.1 -fL --retry 5 -o /lab/iso/win11-ltsc-eval.iso --create-dirs $url
      if ($LASTEXITCODE -eq 0) { Pass 'ISO downloaded; now run the golden-build command above' }
    } elseif ($Fix -and $Lab) {
      Write-Host '         pass -AcceptWindowsEvaluation to download it (you accept Microsoft''s evaluation licence)' -ForegroundColor DarkGray
    }
  }
  $labUp = docker ps --filter 'name=cyberditto-lab-lab' --format '{{.Status}}'
  if ($labUp -match 'Up') { Pass "lab daemon running ($labUp)" } else { Warn 'lab daemon not running' 'docker compose -f deploy/compose/lab.yml --env-file .env up -d' }

  Section 'Ditto Copilot (local model)'
  try {
    $tags = Invoke-RestMethod -TimeoutSec 3 "http://127.0.0.1:$ModelPort/api/tags"
    if ($tags.models.name -contains $Model) { Pass "local model server up with $Model" }
    else {
      Warn "model $Model not pulled"
      if ($Fix) { docker compose -f deploy/compose/dev.yml --env-file .env --profile ai exec ollama ollama pull $Model; Pass "pulled $Model" }
    }
  } catch {
    if ($Fix) {
      docker compose -f deploy/compose/dev.yml --env-file .env --profile ai up -d ollama | Out-Null
      Start-Sleep 5
      docker compose -f deploy/compose/dev.yml --env-file .env --profile ai exec ollama ollama pull $Model
      Pass "local model server started and $Model pulled (no data leaves this machine)"
    } else { Warn 'local model server not running; the Copilot falls back to template answers' 'docker compose -f deploy/compose/dev.yml --env-file .env --profile ai up -d ollama' }
  }
}

# ---------------------------------------------------------------- summary
Write-Host ''
if ($script:fails -eq 0) {
  Write-Host "Ready: $script:warns warning(s). Start with: task dev   (or see README 'Run it locally')" -ForegroundColor Green
  exit 0
}
Write-Host "$script:fails problem(s), $script:warns warning(s). Fix the [fail] items above$(if (-not $Fix) { ' or re-run with -Fix' })." -ForegroundColor Red
exit 1
