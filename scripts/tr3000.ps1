# Connect to the installed procd service. No router configuration changes.
param([switch]$ShowPassword,[string]$Router,[ipaddress]$NativeAddress="192.168.0.1")
$ErrorActionPreference='Stop'
if ($ShowPassword) {
 $path=Join-Path $PSScriptRoot '../.local/tr3000.dpapi'
 $key=Get-Content -LiteralPath $path | ConvertTo-SecureString
 try { Write-Host ([Net.NetworkCredential]::new('', $key).Password) }
 finally { $key.Dispose() }
 return
}
$Router = & "$PSScriptRoot/router-address.ps1" -Router $Router
Write-Host 'F50 Manager: http://127.0.0.1:8090/  (keep this window open)'
Write-Host 'F50 native UI: http://127.0.0.1:8088/index.html'
ssh.exe -F none -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ExitOnForwardFailure=yes -o ConnectTimeout=8 -o ServerAliveInterval=30 -o ServerAliveCountMax=3 -N -L 127.0.0.1:8090:127.0.0.1:8090 -L "127.0.0.1:8088:${NativeAddress}:80" "root@$Router"
if ($LASTEXITCODE -ne 0) {Write-Warning 'Tunnel ended. Check SSH and local ports 8088/8090.'}
