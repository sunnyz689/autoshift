$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$projectDir = Resolve-Path (Join-Path $scriptDir "..")

$command = "Set-Location '$projectDir'; go run . -config .\tools\config.json"
Start-Process -FilePath "powershell.exe" -Verb RunAs -WindowStyle Hidden -ArgumentList @("-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", $command)

Write-Host "AutoShift launched in background (elevated + hidden window)."
