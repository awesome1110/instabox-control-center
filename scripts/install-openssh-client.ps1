$ErrorActionPreference = 'Stop'
$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run PowerShell as Administrator to install the Windows OpenSSH Client capability.'
}
$capability = Get-WindowsCapability -Online | Where-Object Name -like 'OpenSSH.Client*' | Select-Object -First 1
if (-not $capability) { throw 'OpenSSH Client capability was not found on this Windows image.' }
if ($capability.State -ne 'Installed') {
    Add-WindowsCapability -Online -Name $capability.Name
}
Write-Host 'Windows OpenSSH Client is installed. Reopen PowerShell and verify with: ssh -V' -ForegroundColor Green
