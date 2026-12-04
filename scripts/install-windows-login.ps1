$ErrorActionPreference = 'Stop'

$repo = Split-Path $PSScriptRoot -Parent
$exe = Join-Path $repo 'Bifrost.exe'
if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) {
    $exe = Join-Path $repo 'bin\bifrost.exe'
}
if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) {
    throw 'Build bin\bifrost.exe before installing the startup shortcut.'
}

$startup = [Environment]::GetFolderPath('Startup')
$logs = Join-Path $env:LOCALAPPDATA 'Bifrost\Logs'
New-Item -ItemType Directory -Force -Path $logs | Out-Null

# Keep using the same receiver executable path so its firewall rule applies.
$escapedExe = $exe.Replace("'", "''")
$stdout = (Join-Path $logs 'activity.log').Replace("'", "''")
$stderr = (Join-Path $logs 'error.log').Replace("'", "''")
$command = "Start-Process -FilePath '$escapedExe' -ArgumentList 'controls' -WindowStyle Hidden -RedirectStandardOutput '$stdout' -RedirectStandardError '$stderr'"

$shell = New-Object -ComObject WScript.Shell
$shortcut = $shell.CreateShortcut((Join-Path $startup 'Bifrost.lnk'))
$shortcut.TargetPath = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
$shortcut.Arguments = '-NoProfile -NonInteractive -WindowStyle Hidden -Command "' + $command + '"'
$shortcut.WorkingDirectory = $repo
$shortcut.Save()

Write-Output "Bifrost will start at your next Windows sign-in. Logs: $logs"
