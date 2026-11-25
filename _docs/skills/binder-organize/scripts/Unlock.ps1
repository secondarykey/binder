<#
.SYNOPSIS
    Lock.ps1 で取ったロックを外す。
.DESCRIPTION
    binder-organize スキルのステップ 6（記録）のあとで必ず実行する。
    Validate でエラーになって戻した場合や、作業を途中でやめる場合も、最後に実行する。
    ロックを持っていなければ何もしない。
    最後の行は BINDER_LOCK=released（外した・持っていなかった）。
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File Unlock.ps1 -Path .
#>
param(
    [string]$Path = '.'
)

$ErrorActionPreference = 'Stop'
try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch {}
. (Join-Path $PSScriptRoot 'OpenMarker.ps1')

$root = (Resolve-Path $Path).Path
switch (Stop-BinderOrganizeHold $root) {
    'none'     { Write-Output "OK   : ロックは持っていない" }
    'released' { Write-Output "OK   : ロックを外した" }
    'killed'   { Write-Output "WARN : 常駐側が終わらなかったので止めた（ロックは OS が外した）" }
}
Write-Output "BINDER_LOCK=released"
exit 0
