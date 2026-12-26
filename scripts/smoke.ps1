$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot/.."
$id=[Guid]::NewGuid().ToString('N')
$file="$PWD\bin\$id.auth"
$server=$null
$oldTemp=$env:TEMP
$oldTmp=$env:TMP
$scratch=New-Item -ItemType Directory -Path "$PWD/bin/smoke-$id"
try {
 $env:TEMP=$scratch.FullName
 $env:TMP=$scratch.FullName
 $id | & .\bin\f50.exe -init -auth $file
 if($LASTEXITCODE -ne 0){throw 'init failed'}
 $server=Start-Process -FilePath .\bin\f50.exe -ArgumentList "-mock -auth bin/$id.auth -listen 127.0.0.1:18090" -WindowStyle Hidden -PassThru
 Start-Sleep -Seconds 1
 if($server.HasExited){throw 'port in use'}
 $url='http://127.0.0.1:18090'
 $headers=@{'X-F50'='1'}
 $null=Invoke-WebRequest "$url/api/login" -Method Post -Headers $headers -Body $id -SessionVariable session -UseBasicParsing
 $options=@{Headers=$headers;WebSession=$session;Method='Post';UseBasicParsing=$true}
 $status=(Invoke-WebRequest "$url/api/status" @options).Content | ConvertFrom-Json
 if(!$status.mock -or $status.device.Volumes.Count -ne 2){throw 'status failed'}
 $path=$status.device.Volumes[1].Root+'/F50-Manager'
 $query="?path=$path&name=smoke.bin"
 $data=[byte[]]::new(1048576)
 [Random]::new().NextBytes($data)
 $null=Invoke-WebRequest "$url/api/upload$query" @options -ContentType application/octet-stream -Body $data
 $items=((Invoke-WebRequest "$url/api/list?path=$path" @options).Content | ConvertFrom-Json).items
 $version=($items | Where-Object Name -eq smoke.bin).Version
 $copy=(Invoke-WebRequest "$url/api/download$query&version=$version" @options).Content
 $sha=[Security.Cryptography.SHA256]::Create()
 if([Convert]::ToBase64String($sha.ComputeHash($copy)) -ne [Convert]::ToBase64String($sha.ComputeHash($data))){throw 'SHA256 failed'}
 Start-Sleep -Seconds 5
 $server.Refresh()
 "1 MiB SHA256 OK, idle working set: {0:N2} MiB" -f ($server.WorkingSet64/1MB)
} finally {
 $env:TEMP=$oldTemp
 $env:TMP=$oldTmp
 if($server -and !$server.HasExited){Stop-Process -Id $server.Id; $server.WaitForExit()}
 if((Resolve-Path -LiteralPath $scratch.FullName).Path -eq (Join-Path (Resolve-Path bin).Path "smoke-$id")){
  Remove-Item -LiteralPath $scratch.FullName -Recurse -Force
 }
 if(Test-Path -LiteralPath $file){Remove-Item -LiteralPath $file}
 Pop-Location
}
