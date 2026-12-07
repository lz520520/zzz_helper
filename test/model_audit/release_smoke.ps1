# Requires PowerShell 7 on Windows. Run the shipped binary in an empty working directory.
param(
    [Parameter(Mandatory)][string]$Executable,
    [int]$Port = 34119
)
$ErrorActionPreference = 'Stop'
$binary = (Resolve-Path -LiteralPath $Executable).Path
$fixture = Join-Path $PSScriptRoot '../drivers/Snipaste_2025-01-18_04-25-22.png'
$body = @{data = [Convert]::ToBase64String([IO.File]::ReadAllBytes($fixture))} | ConvertTo-Json -Compress
$root = [IO.Directory]::CreateTempSubdirectory('zzz-release-').FullName
$staged = Join-Path $root 'zzz_helper.exe'
$base = "http://127.0.0.1:$Port"
$service = $null

function Start-Standalone {
    $info = [Diagnostics.ProcessStartInfo]::new($staged)
    $info.WorkingDirectory = $root
    $info.UseShellExecute = $false
    $info.CreateNoWindow = $true
    $info.Environment['PATH'] = [Environment]::SystemDirectory
    $info.Environment['LOCALAPPDATA'] = Join-Path $root 'local'
    $info.Environment['APPDATA'] = Join-Path $root 'roaming'
    $info.Environment.Remove('ZZZ_MCP_TOKEN') | Out-Null
    if ($Port -ne 34119) {
        $info.ArgumentList.Add('-listen')
        $info.ArgumentList.Add("localhost:$Port")
    }
    $proc = [Diagnostics.Process]::Start($info)
    try {
        $ready = $false
        for ($i = 0; $i -lt 100; $i++) {
            if ($proc.HasExited) { throw "Application exited with code $($proc.ExitCode)" }
            try {
                $ready = (Invoke-RestMethod "$base/api/health" -NoProxy -TimeoutSec 1).ok
            } catch {}
            if ($ready) { break }
            Start-Sleep -Milliseconds 120
        }
        if (!$ready) { throw 'Timed out waiting for the packaged application' }
        $listeners = @(Get-NetTCPConnection -State Listen -OwningProcess $proc.Id)
        if ($listeners.Count -ne 1 -or $listeners[0].LocalAddress -ne '127.0.0.1' -or $listeners[0].LocalPort -ne $Port) {
            throw 'The packaged service must listen only on the requested IPv4 loopback endpoint'
        }
        return $proc
    } catch {
        Stop-Standalone $proc
        throw
    }
}
function Stop-Standalone($proc) {
    if ($null -eq $proc) { return }
    if (!$proc.HasExited) { $proc.Kill(); $proc.WaitForExit() }
    $proc.Dispose()
}
function Invoke-Operation($name, $payload = '{}') {
    Invoke-RestMethod "$base/api/op/$name" -NoProxy -Method Post -ContentType 'application/json' -Body $payload -TimeoutSec 90
}

try {
    if (Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue) {
        throw "Port $Port is in use. Choose a free local test port with -Port."
    }
    Copy-Item -LiteralPath $binary -Destination $staged
    $service = Start-Standalone
    $ws = Invoke-Operation 'workspace'
    if ($ws.agents.Count -or $ws.discs.Count -or !$ws.sets -or !$ws.engineRules) { throw 'Invalid initial inventory or catalog' }
    $game = Invoke-Operation 'game_detect'
    if ($game.running -isnot [bool]) { throw 'Missing native Windows game detection' }

    $html = (Invoke-WebRequest "$base/" -NoProxy).Content
    $assets = @([regex]::Matches($html, '(?:src|href)="(/assets/[^"]+)"') | ForEach-Object { $_.Groups[1].Value })
    if (!($assets -match '\.js$') -or !($assets -match '\.css$')) { throw 'Missing web application bundles' }
    foreach ($asset in $assets) {
        if ((Invoke-WebRequest "$base$asset" -NoProxy).RawContentLength -lt 100) { throw "Empty asset $asset" }
    }

    $scan = Invoke-Operation 'disc_scan' $body
    if ($scan.status -ne 'saved' -or $scan.disc.set -ne '河豚电音' -or $scan.disc.slot -ne 1 -or $scan.disc.main.hp -ne 2200 -or
        $scan.disc.sub.critical_damage -ne 0.096 -or $scan.disc.sub.attack -ne 38 -or $scan.disc.sub.critical_rate -ne 0.048 -or
        $scan.disc.sub.attack_bonus -ne 0.09) { throw 'Packaged OCR returned a different disc' }
    if (!(Test-Path -LiteralPath (Join-Path $root 'db/cache.db'))) { throw 'Default database was not created' }
    if (!(Get-ChildItem -Path (Join-Path $root 'local/zzz_helper/ocr/*/onnxruntime.dll'))) { throw 'Missing embedded OCR runtime' }

    Stop-Standalone $service
    $service = $null
    $service = Start-Standalone
    $again = Invoke-Operation 'disc_scan' $body
    $saved = (Invoke-Operation 'workspace').discs
    if ($saved.Count -ne 1 -or $saved[0].id -ne $scan.disc.id -or $again.disc.id -ne $scan.disc.id) { throw 'Stored disc changed after restart' }
    Write-Output "Verified packaged EXE on 127.0.0.1:$Port, embedded web assets, screenshot OCR and SQLite persistence."
} finally {
    Stop-Standalone $service
    $tempParent = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\','/')
    $exact = Get-Item -LiteralPath $root
    if ($exact.Parent.FullName.TrimEnd('\','/') -eq $tempParent -and $exact.Name.StartsWith('zzz-release-')) {
        Remove-Item -LiteralPath $exact.FullName -Recurse -Force
    }
}
