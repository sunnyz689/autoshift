$root = Split-Path -Parent $MyInvocation.MyCommand.Path
$target = Join-Path $root ".\wen-autoshift\tools\build-tray-exe.ps1"
$target = (Resolve-Path $target).Path

powershell -ExecutionPolicy Bypass -File $target @args
