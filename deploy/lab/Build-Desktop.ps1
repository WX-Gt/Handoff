param([string]$OutputDirectory)
$ErrorActionPreference='Stop'
$project=[IO.Path]::GetFullPath("$PSScriptRoot\..\..")
$work="$project\.tools\desktop"
if(!$OutputDirectory){$OutputDirectory="$work\general"}
New-Item -ItemType Directory -Path $work,$OutputDirectory -Force | Out-Null
$package="$work\webview2.zip"
$expected='EF128016DD1E51C59178C827ED5B8AA3322C57AFA8675D930F8109505542AD74'
if(!(Test-Path $package) -or (Get-FileHash $package).Hash -ne $expected){
    Invoke-WebRequest -UseBasicParsing -Uri 'https://api.nuget.org/v3-flatcontainer/microsoft.web.webview2/1.0.2903.40/microsoft.web.webview2.1.0.2903.40.nupkg' -OutFile $package
}
if((Get-FileHash $package).Hash -ne $expected){throw 'Unexpected WebView2 package hash'}
Expand-Archive $package "$work\sdk" -Force
foreach($name in 'Microsoft.Web.WebView2.Core.dll','Microsoft.Web.WebView2.WinForms.dll'){
    Copy-Item "$work\sdk\lib\net462\$name" $OutputDirectory
}
Copy-Item "$work\sdk\runtimes\win-x64\native\WebView2Loader.dll" $OutputDirectory
Copy-Item "$work\sdk\LICENSE.txt" "$OutputDirectory\WebView2-LICENSE.txt"
Copy-Item "$work\sdk\NOTICE.txt" "$OutputDirectory\WebView2-NOTICE.txt"
$ico="$project\public\favicon.ico"
Copy-Item -LiteralPath $ico -Destination "$OutputDirectory\Handoff.ico"
# Last frame of the generated ICO is the 256px PNG used in the startup view.
$bytes=[IO.File]::ReadAllBytes($ico)
$frame=6+16*([BitConverter]::ToUInt16($bytes,4)-1)
$offset=[BitConverter]::ToUInt32($bytes,$frame+12)
[IO.File]::WriteAllBytes("$work\mark.png",$bytes[$offset..($bytes.Length-1)])
& "$env:WINDIR\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /target:winexe /platform:x64 /optimize+ /codepage:65001 "/win32icon:$ico" "/resource:$work\mark.png,mark.png" "/out:$OutputDirectory\Workspace.Desktop.exe" /r:System.Drawing.dll /r:System.Windows.Forms.dll /r:System.Security.dll "/r:$OutputDirectory\Microsoft.Web.WebView2.Core.dll" "/r:$OutputDirectory\Microsoft.Web.WebView2.WinForms.dll" "$PSScriptRoot\Workspace.cs"
if($LASTEXITCODE){throw 'Desktop build failed'}
Copy-Item "$PSScriptRoot\Connect.ps1","$PSScriptRoot\Shortcut.ps1" $OutputDirectory
if(Test-Path -LiteralPath "$PSScriptRoot\server.local.txt"){
    Copy-Item -LiteralPath "$PSScriptRoot\server.local.txt" -Destination $OutputDirectory
}
