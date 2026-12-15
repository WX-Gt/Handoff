param([string]$Enroll,[switch]$Open,[switch]$Desktop)
$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
Set-Location -LiteralPath $PSScriptRoot
$server=$env:HANDOFF_CLUSTER_URL
$localConfig=Join-Path $PSScriptRoot 'server.local.txt'
if(!$server -and (Test-Path -LiteralPath $localConfig)){$server=(Get-Content -LiteralPath $localConfig -Raw).Trim()}
if(!$server -or $server -notmatch '^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?$'){throw 'Set HANDOFF_CLUSTER_URL or server.local.txt to the HTTPS server origin.'}
$base='http://127.0.0.1:8771'
if(Test-Path -LiteralPath "$PSScriptRoot\MinGit\cmd\git.exe"){$env:Path="$PSScriptRoot\MinGit\cmd;$env:Path"}
$exe=Join-Path $PSScriptRoot 'handoff-client.exe'
$utf8=[Text.UTF8Encoding]::new($false)
$session=New-Object Microsoft.PowerShell.Commands.WebRequestSession
function Invoke-Handoff([string]$Path,$Payload=$null,[string]$OutFile='') {
    $request=@{UseBasicParsing=$true;Uri=$base+$Path;WebSession=$session;TimeoutSec=30;MaximumRedirection=0}
    if($Payload){
        $request.Method='Post'
        $request.ContentType='application/json'
        $request.Body=$utf8.GetBytes(($Payload | ConvertTo-Json -Compress -Depth 3))
    }
    if($OutFile){Invoke-WebRequest @request -OutFile $OutFile;return}
    $result=Invoke-WebRequest @request
    $utf8.GetString($result.RawContentStream.ToArray()) | ConvertFrom-Json
}
try {
    $running=Get-Process -Name handoff-client -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq $exe}
    if(!$running){
        # The long-lived proxy must not inherit the desktop sign-in pipe.
        $running=Start-Process -FilePath $exe -WorkingDirectory $PSScriptRoot -ArgumentList @('-server',$server) -WindowStyle Hidden -PassThru -RedirectStandardOutput "$PSScriptRoot\client.out.log" -RedirectStandardError "$PSScriptRoot\client.log"
        # Continue as soon as this instance is listening, including on slow boots.
        $deadline=[DateTime]::UtcNow.AddSeconds(6)
        do {
            Start-Sleep -Milliseconds 60
            if($running.HasExited){throw 'Client could not start. Check client.log and port 8771.'}
            $ready=[Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners() |
                Where-Object {$_.Address.Equals([Net.IPAddress]::Loopback) -and $_.Port -eq 8771}
        } until($ready -or [DateTime]::UtcNow -gt $deadline)
        if(!$ready){throw 'Client startup timed out.'}
    }
    if($running.HasExited){throw 'Client could not start. Check client.log and port 8771.'}
    if(!$Desktop){
        $probe=Invoke-Handoff '/api/me'
        if($probe.creatorReview -ne 'true'){throw 'Unexpected team instance'}
    }
    $account=Join-Path $PSScriptRoot 'account.xml'
    if(!(Test-Path $account)){
        if(!$Enroll){throw 'Enroll this device first.'}
        $pw=[guid]::NewGuid().ToString('N')+[guid]::NewGuid().ToString('N')
        $record=[PSCredential]::new($Enroll,(ConvertTo-SecureString $pw -AsPlainText -Force))
        $record | Export-Clixml -LiteralPath $account -NoClobber
        Invoke-Handoff '/api/register' @{name=$Enroll;password=$pw} | Out-Null
    }
    $record=Import-Clixml -LiteralPath $account
    $auth=@{name=$record.UserName;password=$record.GetNetworkCredential().Password}
    if($Desktop){
        if(![Console]::IsOutputRedirected){throw 'Start the desktop application instead.'}
        $login=Invoke-Handoff '/api/login' $auth
        if($login.user -ne $record.UserName){throw 'Account mismatch'}
        $cookie=$session.Cookies.GetCookies([Uri]$base)['handoff_cluster']
        if(!$cookie -or $cookie.Value -notmatch '^[a-f0-9]{64}$'){throw 'No valid session.'}
        "Signed in: $($login.user) on $env:COMPUTERNAME" | Set-Content -Encoding utf8 'login.txt'
        # Only a DPAPI-protected session passes to the desktop host over its private pipe.
        $clear=[Text.Encoding]::Unicode.GetBytes($cookie.Value)
        try{
            $sealed=[Security.Cryptography.ProtectedData]::Protect($clear,$null,[Security.Cryptography.DataProtectionScope]::CurrentUser)
            [Console]::WriteLine([Convert]::ToBase64String($sealed))
        }finally{[Array]::Clear($clear,0,$clear.Length)}
    }elseif($Open){
        $OutputEncoding=$utf8
        ($auth | ConvertTo-Json -Compress) | & $exe -server $server -open
        if($LASTEXITCODE){throw 'Browser sign-in failed.'}
    }else{
        $null=Invoke-Handoff '/api/login' $auth
        $identity=(Invoke-Handoff '/api/me').user
        if($identity -ne $record.UserName){throw 'Account mismatch'}
        "Signed in: $identity on $env:COMPUTERNAME" | Set-Content -Encoding utf8 'login.txt'
    }
} catch {
    $_.Exception.Message | Set-Content -Encoding utf8 'login.txt'
    throw
}
