# CyberDitto golden-image provisioning. Runs once, at the first logon after
# Windows setup (autounattend.xml FirstLogonCommands), inside the lab VM only.
#
# It does not change any security setting: a twin starts from stock Windows
# and gets the source machine's configuration applied later by the agent's
# signed apply_config job. All this does is install the agent launcher,
# trim disk use, and power off so labd knows the golden image is finished.
$ErrorActionPreference = 'Stop'
$root = 'C:\CyberDitto'
New-Item -ItemType Directory -Force -Path $root | Out-Null
Copy-Item -Force (Join-Path $PSScriptRoot 'bootstrap.ps1') $root

# Only SYSTEM and Administrators may touch the agent directory.
icacls $root /inheritance:r /grant:r 'SYSTEM:(OI)(CI)F' 'Administrators:(OI)(CI)F' | Out-Null

# The agent runs as SYSTEM at every boot. It is started by a task rather
# than a service so a newer agent on the guest-tools CD can replace it
# without a service reinstall.
$action = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -ExecutionPolicy Bypass -File $root\bootstrap.ps1"
$trigger = New-ScheduledTaskTrigger -AtStartup
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
Register-ScheduledTask -TaskName 'CyberDittoAgent' -Action $action -Trigger $trigger -Settings $settings -User 'SYSTEM' -RunLevel Highest -Force | Out-Null

# Disk and power: the lab host is small, and a twin must never sleep mid-run.
powercfg /hibernate off
powercfg /change standby-timeout-ac 0
powercfg /change monitor-timeout-ac 0
$cs = Get-CimInstance Win32_ComputerSystem
if ($cs.AutomaticManagedPagefile) { Set-CimInstance -InputObject $cs -Property @{ AutomaticManagedPagefile = $false } }
Get-CimInstance Win32_PageFileSetting | Remove-CimInstance -ErrorAction SilentlyContinue
New-CimInstance -ClassName Win32_PageFileSetting -Property @{ Name = 'C:\pagefile.sys'; InitialSize = [uint32]1024; MaximumSize = [uint32]1024 } | Out-Null

# Marker labd reads back through the agent to confirm provisioning ran.
Set-Content -Path (Join-Path $root 'provisioned.txt') -Value (Get-Date).ToUniversalTime().ToString('o')

shutdown.exe /s /t 10 /c "CyberDitto golden image provisioned"
