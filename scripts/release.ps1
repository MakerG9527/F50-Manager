# Build release assets from the current source tree. Never upload the whole bin directory.
param([switch]$Offline)
$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot/.."
try {
 $version='v0.2.0'
 node deploy/gl-menu/test.mjs
 if($LASTEXITCODE){throw 'Menu tests failed'}
 & ./scripts/build.ps1 -Offline:$Offline
 & ./scripts/smoke.ps1
 & ./scripts/build.ps1 -Offline -Arm64
 & ./scripts/package.ps1
 $dest="bin/release/$version"
 New-Item -ItemType Directory -Force -Path $dest | Out-Null
 $linux="f50-manager-$version-linux-arm64.tar.gz"
 $windows="f50-manager-$version-windows-amd64.zip"
 Copy-Item -LiteralPath bin/f50-manager-linux-arm64.tar.gz -Destination "$dest/$linux"
 tar.exe -a -cf "$dest/$windows" bin/f50.exe scripts/mock.ps1 scripts/smoke.ps1 scripts/router-address.ps1 scripts/tr3000.ps1 scripts/reset-password.ps1 LICENSE THIRD_PARTY_NOTICES.md README.md HARDWARE.md ARCHITECTURE.md CHANGELOG.md ROADMAP.md
 if($LASTEXITCODE){throw 'Could not create the Windows package'}
 $sums=foreach($name in $linux,$windows){
  (Get-FileHash -LiteralPath "$dest/$name").Hash.ToLowerInvariant()+'  '+$name
 }
 [IO.File]::WriteAllText("$((Resolve-Path $dest).Path)/SHA256SUMS",($sums -join "`n")+"`n",[Text.Encoding]::ASCII)
 $sums
}finally{Pop-Location}
