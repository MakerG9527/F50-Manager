$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot/.."
$previous=$OutputEncoding
try {
 if(!(Test-Path bin/f50.exe)){& ./scripts/build.ps1}
 if(!(Test-Path manager.auth)){
  $secure=Read-Host 'New local admin password (12+ bytes)' -AsSecureString
  $OutputEncoding=[Text.UTF8Encoding]::new($false)
  [Net.NetworkCredential]::new('', $secure).Password | & ./bin/f50.exe -init
  $secure.Dispose()
  if($LASTEXITCODE -ne 0){throw 'Initialization failed'}
 }
 & ./bin/f50.exe -mock
} finally {
 $OutputEncoding=$previous
 Pop-Location
}
