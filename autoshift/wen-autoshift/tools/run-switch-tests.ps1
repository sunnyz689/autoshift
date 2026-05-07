param(
  [int]$SettleSeconds = 12,
  [int]$StartTimeoutMs = 10000,
  [int]$StopTimeoutMs = 10000
)

$cfg = Get-Content '.\tools\config.json' -Raw -Encoding utf8 | ConvertFrom-Json
$actions = @($cfg.profiles.wen.work_mode.actions + $cfg.profiles.wen.offwork_mode.actions) | Where-Object { $_.enabled -eq $true }

$apps = @{}
foreach ($a in $actions) {
  $name = [string]$a.name
  if (-not $apps.ContainsKey($name)) {
    $apps[$name] = [ordered]@{
      Name = $name
      StartAction = $null
      StopProcesses = New-Object System.Collections.ArrayList
      StartStatus = 'N/A'
      StopStatus = 'N/A'
      NoteParts = New-Object System.Collections.ArrayList
      Skipped = $false
    }
  }

  if ($a.kind -eq 'start' -and -not $apps[$name].StartAction) {
    $apps[$name].StartAction = $a
  }

  if (($a.kind -eq 'stop' -or $a.kind -eq 'save_stop') -and $a.process_name) {
    if (-not ($apps[$name].StopProcesses -contains [string]$a.process_name)) {
      [void]$apps[$name].StopProcesses.Add([string]$a.process_name)
    }
  }
}

function Wait-ProcessState {
  param(
    [string]$Name,
    [bool]$ShouldExist,
    [int]$TimeoutMs
  )

  $sw = [Diagnostics.Stopwatch]::StartNew()
  while ($sw.ElapsedMilliseconds -lt $TimeoutMs) {
    $exists = @(Get-Process -Name $Name -ErrorAction SilentlyContinue).Count -gt 0
    if ($exists -eq $ShouldExist) {
      return $true
    }
    Start-Sleep -Milliseconds 200
  }
  return $false
}

function Kill-ProcessTree {
  param([string]$ProcessName)
  if (-not $ProcessName) {
    return [PSCustomObject]@{ Success=$true; Message='empty process name' }
  }

  $result = taskkill /IM ("{0}.exe" -f $ProcessName) /T /F 2>&1 | Out-String
  if ($LASTEXITCODE -eq 0) {
    return [PSCustomObject]@{ Success=$true; Message='killed' }
  }
  if ($result -match '没有找到|not found|No instance') {
    return [PSCustomObject]@{ Success=$true; Message='not running' }
  }
  if ($result -match '拒绝访问|Access is denied') {
    return [PSCustomObject]@{ Success=$false; Message='access denied (need admin)' }
  }
  return [PSCustomObject]@{ Success=$false; Message=($result.Trim()) }
}

function Start-AppForTest {
  param($Action)

  $path = [Environment]::ExpandEnvironmentVariables([string]$Action.exec_path)
  $args = @()
  if ($Action.PSObject.Properties.Name -contains 'args' -and $Action.args) {
    $args = @($Action.args)
  }

  $runAsAdmin = $true
  if ($Action.PSObject.Properties.Name -contains 'run_as_admin') {
    $runAsAdmin = [bool]$Action.run_as_admin
  }

  if (-not $runAsAdmin) {
    if ($args.Count -gt 0) {
      return [PSCustomObject]@{ Success=$false; Message='run_as_admin=false with args is not supported in test launcher yet' }
    }

    # explorer.exe runs in the shell user context, which helps apps like OneDrive avoid elevated launch.
    Start-Process -FilePath 'explorer.exe' -ArgumentList @($path) | Out-Null
    return [PSCustomObject]@{ Success=$true; Message='started unelevated via explorer' }
  }

  if ($args.Count -gt 0) {
    Start-Process -FilePath $path -ArgumentList $args | Out-Null
  } else {
    Start-Process -FilePath $path | Out-Null
  }
  return [PSCustomObject]@{ Success=$true; Message='started normally' }
}

Write-Output ("=== Phase 1/3: Start all apps and verify appearance (timeout={0}ms) ===" -f $StartTimeoutMs)
foreach ($entry in ($apps.GetEnumerator() | Sort-Object Name)) {
  $app = $entry.Value
  $name = [string]$app.Name
  $start = $app.StartAction

  if ($name -eq 'vscode' -or ($start -and [string]$start.process_name -eq 'Code')) {
    $app.StartStatus = 'SKIPPED'
    $app.StopStatus = 'SKIPPED'
    $app.Skipped = $true
    [void]$app.NoteParts.Add('Skipped VSCode to avoid interrupting IDE/chat session.')
    continue
  }

  if (-not $start) {
    $app.StartStatus = 'N/A'
    continue
  }

  $proc = [string]$start.process_name
  $path = [Environment]::ExpandEnvironmentVariables([string]$start.exec_path)

  if (-not (Test-Path -LiteralPath $path)) {
    $app.StartStatus = 'FAIL'
    [void]$app.NoteParts.Add(("start path missing: {0}" -f $path))
    continue
  }

  if ($proc) { [void](Kill-ProcessTree -ProcessName $proc) }

  $started = Start-AppForTest -Action $start
  if (-not $started.Success) {
    $app.StartStatus = 'FAIL'
    [void]$app.NoteParts.Add(("start failed: {0}" -f $started.Message))
    continue
  }
  if ($started.Message -match 'unelevated') {
    [void]$app.NoteParts.Add($started.Message)
  }

  if ($proc) {
    $appeared = Wait-ProcessState -Name $proc -ShouldExist $true -TimeoutMs $StartTimeoutMs
    $app.StartStatus = if ($appeared) { 'PASS' } else { 'FAIL' }
    if (-not $appeared) {
      [void]$app.NoteParts.Add('process did not appear in start timeout')
    }
  } else {
    $app.StartStatus = 'PASS'
    [void]$app.NoteParts.Add('no process_name set; start assumed success')
  }
}

Write-Output ("=== Phase 2/3: Settle wait {0}s before stop verification ===" -f $SettleSeconds)
Start-Sleep -Seconds $SettleSeconds

Write-Output ("=== Phase 3/3: Stop verification (timeout={0}ms) ===" -f $StopTimeoutMs)
foreach ($entry in ($apps.GetEnumerator() | Sort-Object Name)) {
  $app = $entry.Value
  if ($app.Skipped) {
    continue
  }

  $start = $app.StartAction
  $stopProcesses = @($app.StopProcesses)
  if ($stopProcesses.Count -eq 0 -and $start -and $start.process_name) {
    $stopProcesses = @([string]$start.process_name)
  }

  if ($stopProcesses.Count -eq 0) {
    $app.StopStatus = 'N/A'
    continue
  }

  $allStopped = $true
  foreach ($p in $stopProcesses) {
    $kill = Kill-ProcessTree -ProcessName $p
    if (-not $kill.Success) {
      $allStopped = $false
      [void]$app.NoteParts.Add(("{0}: {1}" -f $p, $kill.Message))
    }

    if (-not (Wait-ProcessState -Name $p -ShouldExist $false -TimeoutMs $StopTimeoutMs)) {
      $allStopped = $false
      [void]$app.NoteParts.Add(("{0}: still running after stop" -f $p))
    }
  }
  $app.StopStatus = if ($allStopped) { 'PASS' } else { 'FAIL' }
}

$results = @()
foreach ($entry in ($apps.GetEnumerator() | Sort-Object Name)) {
  $app = $entry.Value
  $results += [PSCustomObject]@{
    App = [string]$app.Name
    Start = [string]$app.StartStatus
    Stop = [string]$app.StopStatus
    Note = ([string]($app.NoteParts -join '; '))
  }
}

$results | Format-Table -AutoSize | Out-String | Write-Output
