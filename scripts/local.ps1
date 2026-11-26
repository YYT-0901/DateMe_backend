param([switch]$ServicesOnly)
$ErrorActionPreference = 'Stop'
function Test-LocalPort([int]$Port) {
    $client = [System.Net.Sockets.TcpClient]::new()
    try {
        $connected = $client.ConnectAsync('127.0.0.1', $Port)
        return $connected.Wait(500) -and $client.Connected
    } catch { return $false } finally { $client.Dispose() }
}
$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
try {
    $mysqlStarter = Join-Path $root '.local/start-mysql.ps1'
    if (!(Test-Path -LiteralPath $mysqlStarter)) {
        throw 'Native local tools are unavailable. Prepare MySQL/Mailpit or use docker compose as documented in README.md.'
    }
    if (!(Test-LocalPort 13316)) { & $mysqlStarter }
    if (!(Test-LocalPort 1025)) {
        $mailpit = Join-Path $root '.local/tools/mailpit/mailpit.exe'
        if (!(Test-Path -LiteralPath $mailpit)) { throw 'Mailpit is missing; see README.md.' }
        $mailDB = Join-Path $root '.local/mailpit.db'
        Start-Process -FilePath $mailpit -ArgumentList @('--smtp', '127.0.0.1:1025', '--listen', '127.0.0.1:8025', "--database=`"$mailDB`"", '--disable-version-check', '--disable-rdns', '--quiet') -WindowStyle Hidden -RedirectStandardOutput (Join-Path $root '.local/mailpit.stdout.log') -RedirectStandardError (Join-Path $root '.local/mailpit.stderr.log')
    }
    foreach ($port in @(13316, 1025)) {
        $deadline = [DateTime]::UtcNow.AddSeconds(10)
        while (!(Test-LocalPort $port)) {
            if ([DateTime]::UtcNow -ge $deadline) { throw "Local service on port $port did not become available; inspect .local logs." }
            Start-Sleep -Milliseconds 200
        }
    }
    Write-Output 'Local MySQL: 127.0.0.1:13316; SMTP inbox: http://127.0.0.1:8025'
    if (!$ServicesOnly) {
        go run ./cmd/dateme
        if ($LASTEXITCODE -ne 0) { throw 'DateMe stopped with an error.' }
    }
} finally { Pop-Location }
