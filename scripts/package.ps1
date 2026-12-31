$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot/.."
try {
 $files=@('bin/f50-manager','deploy/manage.sh','deploy/f50-manager.init','deploy/f50-manager.service','deploy/gl-menu/README.md','deploy/gl-menu/manage.sh','deploy/gl-menu/view.js','deploy/gl-menu/f50manager.json','deploy/gl-menu/return.js','deploy/gl-menu/test.mjs','README.md','HARDWARE.md','ARCHITECTURE.md','ROADMAP.md','LICENSE','THIRD_PARTY_NOTICES.md','CHANGELOG.md')
 $elf=[IO.File]::ReadAllBytes((Resolve-Path bin/f50-manager))
 if([BitConverter]::ToUInt32($elf,0) -ne 0x464C457F -or $elf[4] -ne 2 -or [BitConverter]::ToUInt16($elf,18) -ne 183){throw 'Expected ARM64 ELF'}
 $files | ForEach-Object { (Get-FileHash $_).Hash.ToLowerInvariant()+'  '+$_ } | Set-Content -Encoding ascii bin/SHA256SUMS
 $manifest=(Resolve-Path bin/SHA256SUMS).Path
 [IO.File]::WriteAllText($manifest,[IO.File]::ReadAllText($manifest).Replace("`r`n","`n"),[Text.Encoding]::ASCII)
 tar.exe -czf bin/f50-manager-linux-arm64.tar.gz @files -C bin SHA256SUMS
 if($LASTEXITCODE){throw 'Packaging failed'}
 Get-FileHash bin/f50-manager-linux-arm64.tar.gz
} finally {Pop-Location}
