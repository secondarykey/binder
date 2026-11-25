<#
.SYNOPSIS
    バインダーの「開いている」ロックを持ち続ける常駐側。Lock.ps1 が裏で起動する。直接は呼ばない。
.DESCRIPTION
    .git/binder-open.lock をアプリと同じ範囲でロックし、.git/binder-open.json に自分のこと（tool = binder-organize）を書く。
    .git/binder-organize.hold が消えるか、そこに書いた期限が来たら外して終わる。
    片付けの順はアプリ（fs/openmark.go の ReleaseOpen）と同じ: binder-open.json → ロックを外す → 閉じる → ロックファイルを消す。
    終了コード: 0 = 外して終わった / 2 = ロックファイルを開けない / 3 = ロックが取れない（Binder が開いている）
#>
param(
    [Parameter(Mandatory = $true)][string]$Root,
    [int]$Minutes = 60
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'OpenMarker.ps1')

$git      = Join-Path $Root '.git'
$lockPath = Join-Path $git 'binder-open.lock'
$infoPath = Join-Path $git 'binder-open.json'
$holdPath = Join-Path $git $script:BinderOrganizeHold
$utf8     = New-Object System.Text.UTF8Encoding $false

try {
    # Binder が開けるよう、共有は ReadWrite と Delete を許す（判定はロックの範囲で行う）
    $fs = [System.IO.File]::Open($lockPath, [System.IO.FileMode]::OpenOrCreate,
        [System.IO.FileAccess]::ReadWrite, [System.IO.FileShare]'ReadWrite, Delete')
} catch {
    exit 2
}
try {
    $fs.Lock($script:BinderLockStart, 1)
} catch {
    $fs.Close()
    exit 3
}

try {
    # 誰が持っているか（表示用）。Go の json.Unmarshal は BOM を読めないので BOM なしで書く
    $info = [ordered]@{
        pid      = $PID
        host     = [System.Net.Dns]::GetHostName()
        app      = 'powershell.exe'
        openedAt = (Get-Date).ToString('o')
        tool     = $script:BinderOrganizeTool
    } | ConvertTo-Json
    [System.IO.File]::WriteAllText($infoPath, $info, $utf8)

    # これを書いたら、取れたことが Lock.ps1 に伝わる
    Write-BinderOrganizeHold $Root $PID $Minutes

    while ($true) {
        Start-Sleep -Seconds 1
        if (-not (Test-Path $holdPath)) { break }
        try {
            $h = Get-Content $holdPath -Raw -Encoding UTF8 | ConvertFrom-Json
            if ((Get-NowUnix) -ge [long]$h.deadlineUnix) { break }
        } catch {
            # 置き換えの瞬間などで読めなければ、次の回に読み直す
        }
    }
} finally {
    try {
        $cur = Get-Content $infoPath -Raw -Encoding UTF8 | ConvertFrom-Json
        if ([int]$cur.pid -eq $PID) { Remove-Item $infoPath -Force }
    } catch {}
    try {
        # 期限で終わったときは、自分の hold を消す（Unlock.ps1 で終わったときはもう無い）
        $h = Get-Content $holdPath -Raw -Encoding UTF8 | ConvertFrom-Json
        if ([int]$h.pid -eq $PID) { Remove-Item $holdPath -Force }
    } catch {}
    try { $fs.Unlock($script:BinderLockStart, 1) } catch {}
    $fs.Close()
    # 消せなくても（Binder が開こうとしている瞬間など）、ロックが外れていれば「開いていない」と判定される
    try { Remove-Item $lockPath -Force } catch {}
}
exit 0
