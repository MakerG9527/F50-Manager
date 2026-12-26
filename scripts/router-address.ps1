param([string]$Router)
$ErrorActionPreference='Stop'
$file=Join-Path $PSScriptRoot '../.local/router.txt'
if(!$Router -and (Test-Path -LiteralPath $file)){$Router=(Get-Content -Raw -LiteralPath $file).Trim()}
if(!$Router -or $Router -notmatch '^\d{1,3}(\.\d{1,3}){3}$' -or ([ipaddress]$Router).IPAddressToString -ne $Router){
 throw 'Specify -Router with the verified IPv4 address of your OpenWrt host.'
}
$Router
