# Only the disposable GitHub-hosted Windows job may provision this fixture.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or $env:RUNNER_OS -ne 'Windows') {
    throw 'Requires a disposable GitHub-hosted Windows runner'
}

$fixture = Join-Path $env:SystemDrive ('\nucleus-' + [guid]::NewGuid().ToString('N'))
$exchange = Join-Path $fixture 'exchange'
$binary = Join-Path $fixture 'peer.test.exe'
$name = 'peer' + [guid]::NewGuid().ToString('N').Substring(0, 12)
$password = ConvertTo-SecureString ('Aa1!' + [guid]::NewGuid().ToString('N')) -AsPlainText -Force
$account = New-LocalUser -Name $name -Password $password
try {
    $credential = [pscredential]::new("$env:COMPUTERNAME\$name", $password)
    $env:NUCLEUS_TEST_RUNNER_SID = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    $env:NUCLEUS_TEST_PEER_SID = $account.SID.Value
    $env:NUCLEUS_TEST_PIPE_DIR = $exchange
    New-Item -ItemType Directory -Path $exchange | Out-Null
    & icacls $fixture /grant "*$($account.SID):(OI)(CI)RX"
    if ($LASTEXITCODE) { throw 'Cannot grant test binary access' }
    & icacls $exchange /grant "*$($account.SID):(OI)(CI)M"
    if ($LASTEXITCODE) { throw 'Cannot exchange pipe names' }
    go test -c -o $binary ./cmd/nucleus
    if ($LASTEXITCODE) { throw 'Cannot build Windows peer tests' }

    # The standard user needs a readable temporary directory even when
    # Start-Process inherits the runner's profile paths.
    $env:TMP = $env:TEMP = $exchange
    $outLog = Join-Path $fixture 'peer.out'
    $errLog = Join-Path $fixture 'peer.err'
    $peer = Start-Process -FilePath $binary -Credential $credential -WorkingDirectory $fixture -LoadUserProfile -PassThru `
        -RedirectStandardOutput $outLog -RedirectStandardError $errLog `
        -ArgumentList '-test.v', '-test.run=^TestRecoveryPeerProcess$', '-test.timeout=90s', '--', $exchange, $account.SID.Value, $env:NUCLEUS_TEST_RUNNER_SID
    try {
        & $binary '-test.v' '-test.run=^TestRecoveryAcrossUsers$' '-test.timeout=90s' | Tee-Object -Variable evidence
        if ($LASTEXITCODE) { throw 'Windows recovery check failed' }
        if (!$peer.WaitForExit(10000) -or $peer.ExitCode -ne 0) { throw "Peer failed ($($peer.ExitCode))" }
        foreach ($role in 'client', 'server') {
            if (!($evidence -match "--- PASS: TestRecoveryAcrossUsers/$role ")) { throw "Missing $role evidence" }
        }
    } finally {
        if (!$peer.HasExited) { $peer.Kill(); $peer.WaitForExit() }
        Get-Content -LiteralPath $outLog, $errLog
        $peer.Dispose()
    }
} finally {
    Remove-LocalUser -SID $account.SID
    if (Test-Path -LiteralPath $fixture) { Remove-Item -LiteralPath $fixture -Recurse -Force }
}
