$cfg = Get-Content '.\tools\config.json' -Raw -Encoding utf8 | ConvertFrom-Json
$actions = @($cfg.profiles.wen.work_mode.actions + $cfg.profiles.wen.offwork_mode.actions) | Where-Object { $_.kind -eq 'start' -and $_.enabled -eq $true }
$uniq = @{}
foreach($a in $actions){ if(-not $uniq.ContainsKey($a.name)){ $uniq[$a.name] = $a } }
$results = @()
foreach($k in ($uniq.Keys | Sort-Object)){
  $a = $uniq[$k]
  $name = [string]$a.name
  $proc = [string]$a.process_name
  $path = [Environment]::ExpandEnvironmentVariables([string]$a.exec_path)
  $args = @(); if($a.PSObject.Properties.Name -contains 'args' -and $a.args){ $args=@($a.args) }

  if($name -eq 'vscode' -or $proc -eq 'Code'){
    $results += [PSCustomObject]@{App=$name; Start='SKIPPED'; Stop='SKIPPED'; Note='skip VSCode to avoid IDE interruption'}
    continue
  }
  if(-not (Test-Path -LiteralPath $path)){
    $results += [PSCustomObject]@{App=$name; Start='FAIL'; Stop='N/A'; Note='path not found'}
    continue
  }

  taskkill /IM ("{0}.exe" -f $proc) /T /F *> $null
  if($args.Count -gt 0){ Start-Process -FilePath $path -ArgumentList $args -WindowStyle Hidden | Out-Null } else { Start-Process -FilePath $path -WindowStyle Hidden | Out-Null }

  $sw=[Diagnostics.Stopwatch]::StartNew(); $startOk=$false
  while($sw.Elapsed.TotalSeconds -lt 8){ if(@(Get-Process -Name $proc -ErrorAction SilentlyContinue).Count -gt 0){ $startOk=$true; break } }

  taskkill /IM ("{0}.exe" -f $proc) /T /F *> $null
  $sw2=[Diagnostics.Stopwatch]::StartNew(); $stopOk=$false
  while($sw2.Elapsed.TotalSeconds -lt 8){ if(@(Get-Process -Name $proc -ErrorAction SilentlyContinue).Count -eq 0){ $stopOk=$true; break } }

  $note=''
  if($name -eq 'dangdang-reader' -and -not $stopOk){
    $note='Androws family may auto-respawn (AndrowsVm/Store/Assistant/Svr), need dedicated stop strategy.'
  }
  $results += [PSCustomObject]@{App=$name; Start=($(if($startOk){'PASS'}else{'FAIL'})); Stop=($(if($stopOk){'PASS'}else{'FAIL'})); Note=$note}
}
$results | Format-Table -AutoSize | Out-String | Write-Output
