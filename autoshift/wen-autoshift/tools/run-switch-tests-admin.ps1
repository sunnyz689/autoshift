$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$projectDir = Resolve-Path (Join-Path $scriptDir "..")
$testScript = Join-Path $scriptDir "run-switch-tests.ps1"

$reportDir = Join-Path $scriptDir "reports"
if (-not (Test-Path $reportDir)) {
	New-Item -ItemType Directory -Path $reportDir | Out-Null
}

$timestamp = Get-Date -Format "yyyyMMdd-HHmmss"
$reportFile = Join-Path $reportDir ("switch-test-{0}.log" -f $timestamp)

$extraArgs = @()
if ($args.Count -gt 0) {
	$extraArgs = $args
}

$argText = ''
if ($extraArgs.Count -gt 0) {
	$argText = ' ' + (($extraArgs | ForEach-Object { '"' + ($_ -replace '"', '\\"') + '"' }) -join ' ')
}

$command = "Set-Location '$projectDir'; powershell -ExecutionPolicy Bypass -File '$testScript'$argText 2>&1 | Tee-Object -FilePath '$reportFile'; Write-Host ''; Write-Host 'Report saved to: $reportFile'; Write-Host 'Close this window when done.'"
Start-Process -FilePath "powershell.exe" -Verb RunAs -ArgumentList @("-NoExit", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", $command)

Write-Host ("Launched elevated test. Report will be saved to: {0}" -f $reportFile)
