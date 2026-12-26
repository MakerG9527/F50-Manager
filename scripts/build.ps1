param([switch]$Arm64,[switch]$Offline)
$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot/.."
$oldPath=$env:Path
$oldOS=$env:GOOS
$oldArch=$env:GOARCH
$oldCGO=$env:CGO_ENABLED
function Assert-BuildResult { if ($LASTEXITCODE -ne 0) {throw "Build failed ($LASTEXITCODE)"} }
try {
 if (!(Get-Command go -ErrorAction SilentlyContinue) -and (Test-Path .tools/stable/go/bin/go.exe)) {$env:Path="$PWD\.tools\stable\go\bin;$env:Path"}
 if (!$Offline) {npm.cmd --prefix web ci --no-audit --no-fund; Assert-BuildResult}
 npm.cmd --prefix web run build; Assert-BuildResult
 $env:CGO_ENABLED='0'
 go test -buildvcs=false ./...; Assert-BuildResult
 go vet -buildvcs=false ./...; Assert-BuildResult
 $out='bin/f50.exe'
 if($Arm64){$env:GOOS='linux';$env:GOARCH='arm64';$out='bin/f50-manager'}
 go build -buildvcs=false -trimpath -ldflags '-s -w' -o $out .; Assert-BuildResult
 Get-FileHash $out
} finally {
 $env:Path=$oldPath;$env:GOOS=$oldOS;$env:GOARCH=$oldArch;$env:CGO_ENABLED=$oldCGO
 Pop-Location
}
