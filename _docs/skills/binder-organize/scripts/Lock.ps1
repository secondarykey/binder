<#
.SYNOPSIS
    書き込みを始める直前に、Binder アプリと同じ「開いている」ロックを取る。
.DESCRIPTION
    binder-organize スキルのステップ 4（計画の承認のあと、最初の書き込みの前）で必ず実行する。
    ロックを持っている間に Binder でこのバインダーを開こうとすると「binder-organize が編集しています」になり、
    読み取り専用でだけ開ける（書きかけの状態を Doctor が「修復」してしまうのを防ぐ）。

    ロックは裏で起動する常駐側（LockHolder.ps1）が持ち続ける。外すのは Unlock.ps1。
    止め忘れても、期限（既定 60 分）が来たら常駐側が自分で外す。
    すでに持っているときにもう一度呼ぶと、期限をそこから延ばす。

    取ったあと、ワークツリーがクリーンで、HEAD が Preflight のときから変わっていないことを確かめる
    （計画は Preflight の時点の中身で立てたため）。変わっていればロックを外して exit 1。

    最後の行が BINDER_LOCK=held なら書き込んでよい。それ以外（busy / changed / error）は書き込んではならない。
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File Lock.ps1 -Path . -ExpectHead <Preflight の HEAD=>
#>
param(
    [string]$Path = '.',
    [string]$ExpectHead = '',
    [int]$Minutes = 60
)

$ErrorActionPreference = 'Stop'
try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch {}
. (Join-Path $PSScriptRoot 'OpenMarker.ps1')

$root = (Resolve-Path $Path).Path
if (-not (Test-Path (Join-Path $root '.git'))) {
    Write-Output "ERROR: .git が無い。バインダーではない"
    Write-Output "BINDER_LOCK=error"
    exit 1
}

# --- すでに持っていれば延ばす ---
$hold = Get-BinderOrganizeHold $root
if ($hold -and $hold.Alive) {
    Write-BinderOrganizeHold $root $hold.Pid $Minutes
    $hold = Get-BinderOrganizeHold $root
    Write-Output "OK   : ロックを持っている。期限を延ばした (pid=$($hold.Pid) 期限=$($hold.Deadline))"
    Write-Output "BINDER_LOCK=held"
    exit 0
}
if ($hold) {
    # 前の常駐側が落ちて残ったもの
    [void](Stop-BinderOrganizeHold $root)
}

# --- Binder が開いていないか ---
$open = Get-BinderOpenState $root
if ($open.State -eq 'live') {
    if ($open.Tool) {
        Write-Output "ERROR: $($open.Tool) の別の作業がロックを持っている。その作業が終わるのを待つこと ($($open.Detail))"
    } else {
        Write-Output "ERROR: Binder アプリがこのバインダーを開いている。アプリでバインダーを閉じてもらってから再実行すること ($($open.Detail))"
    }
    Write-Output "BINDER_LOCK=busy"
    exit 1
}

# --- 常駐側を起動して、取れたかを待つ ---
$holder = Join-Path $PSScriptRoot 'LockHolder.ps1'
$holderArgs = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-WindowStyle', 'Hidden',
    '-File', "`"$holder`"", '-Root', "`"$root`"", '-Minutes', "$Minutes")
$proc = Start-Process -FilePath 'powershell.exe' -ArgumentList $holderArgs -WindowStyle Hidden -PassThru

$held = $false
$limit = (Get-Date).AddSeconds(15)
while ((Get-Date) -lt $limit) {
    Start-Sleep -Milliseconds 200
    $h = Get-BinderOrganizeHold $root
    if ($h -and $h.Pid -eq $proc.Id) { $held = $true; break }
    if ($proc.HasExited) { break }
}

if (-not $held) {
    if ($proc.HasExited -and $proc.ExitCode -eq 3) {
        Write-Output "ERROR: ロックが取れない。Binder アプリがちょうど開いた可能性がある。閉じてもらってから再実行すること"
        Write-Output "BINDER_LOCK=busy"
    } else {
        if (-not $proc.HasExited) { Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue }
        Write-Output "ERROR: ロックを取る常駐側が起動しなかった (exit=$(if ($proc.HasExited) { $proc.ExitCode } else { 'timeout' }))"
        Write-Output "BINDER_LOCK=error"
    }
    exit 1
}

# --- Preflight のときから変わっていないか ---
$changed = New-Object System.Collections.ArrayList
Push-Location $root
try {
    $st = & git status --porcelain 2>&1
    if ($LASTEXITCODE -ne 0) {
        [void]$changed.Add("git status が失敗した: $st")
    } elseif (-not [string]::IsNullOrWhiteSpace(($st | Out-String))) {
        [void]$changed.Add("未コミットの変更がある（書き込みはロックを取ってから行う）:")
        $st | ForEach-Object { [void]$changed.Add("       $_") }
    }
    $head = (& git rev-parse HEAD 2>$null | Out-String).Trim()
    if ($ExpectHead) {
        if (-not $head -or -not $head.StartsWith($ExpectHead.Trim())) {
            [void]$changed.Add("HEAD が Preflight のときから変わっている（$ExpectHead → $head）。Binder で記録されたなど")
        }
    } else {
        Write-Output "WARN : -ExpectHead が無いので、Preflight のあとの記録を確かめていない"
    }
} finally {
    Pop-Location
}

if ($changed.Count -gt 0) {
    [void](Stop-BinderOrganizeHold $root)
    foreach ($c in $changed) { Write-Output "ERROR: $c" }
    Write-Output "ロックは外した。読み込み（ステップ 1）からやり直すこと"
    Write-Output "BINDER_LOCK=changed"
    exit 1
}

$h = Get-BinderOrganizeHold $root
Write-Output "OK   : ロックを取った (pid=$($h.Pid) 期限=$($h.Deadline))。記録のあとで Unlock.ps1 を実行すること"
Write-Output "BINDER_LOCK=held"
exit 0
