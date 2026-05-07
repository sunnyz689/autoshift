$cfg = Get-Content '.\tools\config.json' -Raw -Encoding utf8 | ConvertFrom-Json
$workActions = @($cfg.profiles.wen.work_mode.actions)
$targets = @('dangdang-reader','appbao-assistant','appbao-download-service','appbao-store','appbao-service','appbao-vm')
$targetActions = $workActions | Where-Object { $targets -contains $_.name }

$starter = ($cfg.profiles.wen.offwork_mode.actions | Where-Object { $_.name -eq 'dangdang-reader' } | Select-Object -First 1)
$startPath = [Environment]::ExpandEnvironmentVariables([string]$starter.exec_path)
$startArgs = @(); if($starter.PSObject.Properties.Name -contains 'args' -and $starter.args){ $startArgs=@($starter.args) }

if(Test-Path -LiteralPath $startPath){
  Start-Process -FilePath $startPath -ArgumentList $startArgs -WindowStyle Hidden | Out-Null
}

$group = @('Androws','AndrowsAssistant','AndrowsDlSvr','AndrowsStore','AndrowsSvr','AndrowsVm')
$before = foreach($p in $group){ [PSCustomObject]@{Process=$p; Running=(@(Get-Process -Name $p -ErrorAction SilentlyContinue).Count -gt 0)} }

foreach($a in $targetActions){
  $proc = [string]$a.process_name
  if(-not $proc){ continue }
  taskkill /IM ("{0}.exe" -f $proc) /T /F *> $null
}

$after = foreach($p in $group){ [PSCustomObject]@{Process=$p; Running=(@(Get-Process -Name $p -ErrorAction SilentlyContinue).Count -gt 0)} }

'=== Before Stop ==='
$before | Format-Table -AutoSize | Out-String | Write-Output
'=== After Stop ==='
$after | Format-Table -AutoSize | Out-String | Write-Output
