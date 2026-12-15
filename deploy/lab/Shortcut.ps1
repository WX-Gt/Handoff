$ErrorActionPreference='Stop'
$desktop=[Environment]::GetFolderPath('DesktopDirectory')
$previous=Join-Path $desktop (-join [char[]](0x534f,0x4f5c,0x5de5,0x4f5c,0x53f0))
$previous+='.lnk'
$target=Join-Path $desktop 'Handoff.lnk'
$link=(New-Object -ComObject WScript.Shell).CreateShortcut($target)
$app=Join-Path $PSScriptRoot 'Workspace.Desktop.exe'
if(!(Test-Path -LiteralPath $app)){throw 'Build and install Workspace.Desktop.exe first'}
if((Test-Path -LiteralPath $target) -and $link.TargetPath -ne $app){throw 'Another shortcut already uses this name'}
$link.TargetPath=$app
$link.Arguments=''
$link.WindowStyle=1
$link.WorkingDirectory=$PSScriptRoot
$icon=Join-Path $PSScriptRoot 'Handoff.ico'
if(!(Test-Path -LiteralPath $icon)){$icon=$app}
$link.IconLocation="$icon,0"
$link.Description='Handoff'
$link.Save()
if(Test-Path -LiteralPath $previous){
    $old=(New-Object -ComObject WScript.Shell).CreateShortcut($previous)
    if($old.TargetPath -eq $app -and (Test-Path -LiteralPath $target)){
        $archive=Join-Path $PSScriptRoot ('Shortcut-before-Handoff-'+[Guid]::NewGuid().ToString('N')+'.lnk')
        Move-Item -LiteralPath $previous -Destination $archive
    }
}
$target
