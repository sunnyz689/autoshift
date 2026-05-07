$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$projectDir = Resolve-Path (Join-Path $scriptDir "..")
$outputDir = Join-Path $projectDir "release"
$outputExe = Join-Path $outputDir "AutoShift.exe"

if (-not (Test-Path $outputDir)) {
  New-Item -ItemType Directory -Path $outputDir | Out-Null
}

Set-Location $projectDir

# -H=windowsgui removes the console window for double-click launches.
go build -ldflags "-H=windowsgui -s -w" -o $outputExe .
if ($LASTEXITCODE -ne 0) {
  Write-Error "build failed"
  exit $LASTEXITCODE
}

Write-Host "Build success: $outputExe"
Write-Host "Double-click AutoShift.exe and you should only see a tray icon in the notification area."
Write-Host "If no icon is visible, check hidden tray icons and AutoShift logs in tools/autoshift.log."
