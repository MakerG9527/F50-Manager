[CmdletBinding()]
param([switch]$PrepareOnly,[switch]$ApplyPending,[string]$Router)
$ErrorActionPreference='Stop'
if($PrepareOnly -and $ApplyPending){ throw 'Choose one mode.' }
$root=(Resolve-Path "$PSScriptRoot/..").Path
$local=Join-Path $root '.local'
$null=New-Item -Path $local -ItemType Directory -Force
$pending=Join-Path $local 'tr3000.pending.dpapi'
$active=Join-Path $local 'tr3000.dpapi'
$auth=Join-Path $local ('reset-'+[guid]::NewGuid().ToString('N')+'.auth')
$previous=$OutputEncoding
$first=$second=$null
try {
 $OutputEncoding=[Text.UTF8Encoding]::new($false)
 if($ApplyPending){
  $first=Get-Content -LiteralPath $pending | ConvertTo-SecureString
 }else{
  if(Test-Path -LiteralPath $pending){throw '已有待应用的口令，请先处理上次换密。'}
  Write-Host 'F50 Manager 网页换密 | 不会修改路由器或原生后台密码'
  Write-Host '至少 8 个字符，建议选择几组易记的词。输入时会隐藏内容。'
  $first=Read-Host '输入新网页口令' -AsSecureString
  $second=Read-Host '再次输入新网页口令' -AsSecureString
  if(![string]::Equals([Net.NetworkCredential]::new('',$first).Password,[Net.NetworkCredential]::new('',$second).Password,[StringComparison]::Ordinal)){ throw '两次输入不一致，未更改密码。' }
 }
 [Net.NetworkCredential]::new('',$first).Password | & "$root/bin/f50.exe" -init-short -auth $auth
 if($LASTEXITCODE -ne 0){throw '无法生成新凭据，未更改密码。'}
 if(!$ApplyPending){ConvertFrom-SecureString $first | Set-Content -LiteralPath $pending -Encoding ascii}
 if($PrepareOnly){Write-Host '已在本机加密暂存，等待应用。';return}
 # Only the salted verifier crosses SSH. Byte values are octal escapes, never shell source from a password.
 $bytes=[IO.File]::ReadAllBytes($auth)
 if($bytes.Length -ne 48){throw 'Invalid credential size'}
 $encoded=($bytes | ForEach-Object {'\'+[Convert]::ToString($_,8).PadLeft(3,'0')}) -join ''
 $digest=(Get-FileHash -LiteralPath $auth).Hash.ToLowerInvariant()
 $remote=@'
set -eu
umask 077
cd /etc/f50-manager
test -s manager.auth
test -x /etc/init.d/f50-manager
test -z "$(pidof gphoto2 || true)" || { echo 'MTP busy'; exit 1; }
work=$(mktemp -d ./reset.XXXXXX)
trap 'rm -f "$work/new" "$work/old"; rmdir "$work"' EXIT
printf '__OCTAL__' > "$work/new"
echo "__DIGEST__  $work/new" | sha256sum -c - >/dev/null
chmod 600 "$work/new"
ln manager.auth "$work/old"
mv -f "$work/new" manager.auth
if /etc/init.d/f50-manager restart && sleep 3 && /etc/init.d/f50-manager running && netstat -lnt | grep -q '127.0.0.1:8090 '; then
 echo F50_RESET_OK
else
 mv -f "$work/old" manager.auth
 /etc/init.d/f50-manager restart
 exit 1
fi
'@
 $Router = & "$PSScriptRoot/router-address.ps1" -Router $Router
 $result=$remote.Replace('__OCTAL__',$encoded).Replace('__DIGEST__',$digest) | ssh.exe -T -F none -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ConnectTimeout=8 -o NumberOfPasswordPrompts=1 "root@$Router" "tr -d '\r' | sh"
 if($LASTEXITCODE -ne 0 -or $result -notcontains 'F50_RESET_OK'){throw '换密未确认，请核对 SSH 与服务状态。保留加密暂存文件，可用 -ApplyPending 重试。'}
 if(Test-Path -LiteralPath $active){[IO.File]::Replace($pending,$active,($auth+".previous"));Remove-Item -LiteralPath ($auth+".previous")}else{[IO.File]::Move($pending,$active)}
 Write-Host 'F50 Manager 网页密码已更新，请重新登录。'
} finally {
 if($first){$first.Dispose()}
 if($second){$second.Dispose()}
 $OutputEncoding=$previous
 if(Test-Path -LiteralPath $auth){Remove-Item -LiteralPath $auth}
}
