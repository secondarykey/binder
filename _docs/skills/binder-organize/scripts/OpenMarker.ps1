<#
.SYNOPSIS
    Binder アプリがこのバインダーを開いているかを判定する（Preflight.ps1 / Validate.ps1 から読み込む）。
.DESCRIPTION
    Binder はバインダーを開いている間、.git/ に次の 2 つを置く（アプリの fs/openmark.go）:
      binder-open.lock  OS のファイルロックを掛けたまま開いている。判定の正
      binder-open.json  誰が開いているか（pid / host / app / openedAt）。表示用
    ロックファイルを排他（FileShare None）で開けなければ、アプリが開いている。
    アプリが落ちると OS がロックを外すので、残ったファイルは「古い印」になる。

    State の値:
      live        このPCの Binder が開いている。編集してはならない
      other-host  印は残っているが別のPCのもの（同期フォルダ等）。ここからは判定できない
      stale       印は残っているがロックされていない（前回 Binder が正しく閉じなかった）。開いていない
      none        印が無い。印を出す Binder なら開いていない
      unknown     ロックファイルを確かめられなかった（権限等）
#>

# binder.json の minAppVersion がこの版以上なら、そのバインダーを開ける Binder はすべて「開いている」印を出す
# （アプリの MinRequiredAppVersion。印とロックを見る最小の版）
$script:BinderOpenMarkerMinApp = [version]'0.17.4'

# --- このスキルが書いている間だけ、アプリと同じロックを持つ（Lock.ps1 / LockHolder.ps1 / Unlock.ps1） ---
# ロックの範囲はアプリ（fs/openmark_windows.go）と同じ、遠い位置（OffsetHigh = 0x7FFFFFFF）の 1 バイト。
# 同じ範囲なら、持っている間に Binder で開こうとすると「binder-organize が編集しています」になり、
# 読み取り専用でだけ開ける。FileShare.None で開いて握るのは不可（Binder が汎用のエラーになる）
$script:BinderOrganizeTool = 'binder-organize'
$script:BinderLockStart    = [long]0x7FFFFFFF * 4294967296
$script:BinderOrganizeHold = 'binder-organize.hold'  # .git/ の中。常駐側の pid と期限。消すと常駐側が外す

function Get-NowUnix { return [DateTimeOffset]::UtcNow.ToUnixTimeSeconds() }

# 期限を書く。常駐側が毎秒読むので、書きかけを読ませないよう一時ファイルから置き換える
function Write-BinderOrganizeHold([string]$Root, [int]$HolderPid, [int]$Minutes) {
    $git  = Join-Path $Root '.git'
    $path = Join-Path $git $script:BinderOrganizeHold
    $deadline = (Get-NowUnix) + [long]$Minutes * 60
    $json = [ordered]@{
        pid          = $HolderPid
        deadlineUnix = $deadline
        deadline     = [DateTimeOffset]::FromUnixTimeSeconds($deadline).ToLocalTime().ToString('yyyy-MM-dd HH:mm:ss')
    } | ConvertTo-Json
    $utf8 = New-Object System.Text.UTF8Encoding $false
    if (Test-Path $path) {
        $tmp = "$path.tmp"
        [System.IO.File]::WriteAllText($tmp, $json, $utf8)
        # $null は PowerShell 5.1 が空文字にして渡す（「パスの形式が無効」になる）ので NullString を使う
        [System.IO.File]::Replace($tmp, $path, [NullString]::Value)
    } else {
        [System.IO.File]::WriteAllText($path, $json, $utf8)
    }
}

# 常駐側の様子。無ければ $null。Alive は pid の PowerShell が生きているか
function Get-BinderOrganizeHold([string]$Root) {
    $path = Join-Path (Join-Path $Root '.git') $script:BinderOrganizeHold
    if (-not (Test-Path $path)) { return $null }
    $holdPid = 0
    $deadline = ''
    try {
        $h = Get-Content $path -Raw -Encoding UTF8 | ConvertFrom-Json
        $holdPid = [int]$h.pid
        $deadline = [string]$h.deadline
    } catch {}
    $alive = $false
    if ($holdPid -gt 0) {
        $p = Get-Process -Id $holdPid -ErrorAction SilentlyContinue
        if ($p -and $p.ProcessName -match '^(powershell|pwsh)$') { $alive = $true }
    }
    return [pscustomobject]@{ Path = $path; Pid = $holdPid; Deadline = $deadline; Alive = $alive }
}

# ロックを持っているのがこのスキルの常駐側か（binder-open.json の pid が常駐側の pid）
function Test-BinderOrganizeOwnsLock([string]$Root) {
    $hold = Get-BinderOrganizeHold $Root
    if (-not $hold -or -not $hold.Alive) { return $false }
    $open = Get-BinderOpenState $Root
    return ($open.State -eq 'live' -and $open.Pid -eq $hold.Pid)
}

# 常駐側に外させる。戻り値: none（持っていない）/ released / killed（終わらなかったので止めた）
function Stop-BinderOrganizeHold([string]$Root, [int]$TimeoutSec = 15) {
    $hold = Get-BinderOrganizeHold $Root
    if (-not $hold) { return 'none' }
    Remove-Item $hold.Path -Force -ErrorAction SilentlyContinue
    $result = 'released'
    if ($hold.Alive) {
        $p = Get-Process -Id $hold.Pid -ErrorAction SilentlyContinue
        if ($p -and -not $p.WaitForExit($TimeoutSec * 1000)) {
            Stop-Process -Id $hold.Pid -Force -ErrorAction SilentlyContinue
            $result = 'killed'
        }
    }
    # 常駐側が片付けられなかったとき（止めた・落ちていた）の印。ロックは OS が外している
    $infoPath = Join-Path (Join-Path $Root '.git') 'binder-open.json'
    try {
        $info = Get-Content $infoPath -Raw -Encoding UTF8 -ErrorAction Stop | ConvertFrom-Json
        if ([int]$info.pid -eq $hold.Pid) { Remove-Item $infoPath -Force -ErrorAction SilentlyContinue }
    } catch {}
    return $result
}

function Get-BinderOpenState([string]$Root) {
    $git      = Join-Path $Root '.git'
    $lockPath = Join-Path $git 'binder-open.lock'
    $infoPath = Join-Path $git 'binder-open.json'

    $info = $null
    if (Test-Path $infoPath) {
        try { $info = Get-Content $infoPath -Raw -Encoding UTF8 | ConvertFrom-Json } catch {}
    }

    $detail = ''
    $tool = ''
    $infoPid = 0
    if ($info) {
        $detail = "pid=$($info.pid) host=$($info.host) app=$($info.app) 開いた時刻=$($info.openedAt)"
        if ($info.tool) { $tool = [string]$info.tool; $detail = "$detail tool=$tool" }
        if ($info.pid) { $infoPid = [int]$info.pid }
    }

    if (-not (Test-Path $lockPath)) {
        return [pscustomobject]@{ State = 'none'; Detail = $detail; Tool = $tool; Pid = $infoPid }
    }

    $state = 'stale'
    try {
        $fs = [System.IO.File]::Open($lockPath, [System.IO.FileMode]::Open,
            [System.IO.FileAccess]::ReadWrite, [System.IO.FileShare]::None)
        $fs.Close()
    } catch [System.IO.IOException] {
        $state = 'live'
    } catch {
        $state = 'unknown'
        $detail = "$detail ($($_.Exception.Message))".Trim()
    }

    if ($state -eq 'stale' -and $info -and $info.host) {
        $names = @([Environment]::MachineName, [System.Net.Dns]::GetHostName())
        if (-not ($names | Where-Object { $_ -ieq $info.host })) { $state = 'other-host' }
    }

    return [pscustomobject]@{ State = $state; Detail = $detail; Tool = $tool; Pid = $infoPid }
}

# 印が無いとき、それを「閉じている」と信じてよいか。
# binder.json の minAppVersion で決める。version は「開いたことのある最も新しい版」で、
# 古い版で開いても下がらないので当てにならない。minAppVersion より古い Binder はそのバインダーを開けない
function Test-BinderOpenMarkerTrusted($MinAppVersion) {
    try { return ([version]"$MinAppVersion" -ge $script:BinderOpenMarkerMinApp) } catch { return $false }
}
