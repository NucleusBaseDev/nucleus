# Takes a Nucleus backup on a VM over SSH and copies it to a local folder.
# Windows PowerShell 5.1 with the built-in Windows OpenSSH client (ssh, scp);
# the macOS and Linux twin is deploy/backup.sh.
#
#   powershell -ExecutionPolicy Bypass -File deploy\backup.ps1 <ssh-target> <local-folder>
#
# Extra ssh/scp options (for example -i <key>) go in NUCLEUS_SSH_OPTS. It is
# split on spaces, so no value may contain one; give a port as -o Port=N, not
# -p (scp spells it -P). The target user needs passwordless sudo, as for
# deploy/deploy.sh. Nothing is
# installed on the VM: it runs `nucleus backup` as the nucleus user into a
# fresh temporary folder while the service keeps running, copies the set to
# <local-folder>\<set name>\, checks every SHA-256 against the manifest and
# always deletes the VM copy.
param(
    [Parameter(Mandatory = $true, Position = 0)][string]$Target,
    [Parameter(Mandatory = $true, Position = 1)][string]$Dest
)
$ErrorActionPreference = 'Stop'

$sshOpts = @()
if ($env:NUCLEUS_SSH_OPTS) {
    $sshOpts = @($env:NUCLEUS_SSH_OPTS -split '\s+' | Where-Object { $_ -ne '' })
}

# Runs one command on the VM and returns its output lines; a non-zero exit
# is an error.
function Invoke-Remote([string]$Command) {
    $out = & ssh @sshOpts $Target $Command
    if ($LASTEXITCODE -ne 0) { throw "ssh $Target failed (exit $LASTEXITCODE): $Command" }
    return @($out | ForEach-Object { "$_".TrimEnd("`r") })
}

New-Item -ItemType Directory -Force -Path $Dest | Out-Null
$Dest = (Resolve-Path -LiteralPath $Dest).Path

$tmpPattern = '^/tmp/tmp\.[A-Za-z0-9]+$'
$tmp = $null
$localCopy = $null
$ok = $false
$verified = $false
# The finally block is in place before the VM folder exists, and deletes only
# a path that is a mktemp folder.
try {
    Write-Host "==> taking the backup on $Target"
    $tmp = (Invoke-Remote 'sudo mktemp -d' | Select-Object -Last 1)
    if ($tmp -notmatch $tmpPattern) { throw "unexpected temporary folder from the VM: $tmp" }

    # The set is written as nucleus (the data folder's owner), then handed to
    # the SSH user so scp can read it. No double quotes: Windows PowerShell
    # 5.1 mangles them in native arguments.
    $setPath = Invoke-Remote ("sudo chown nucleus:nucleus $tmp && sudo chmod 0700 $tmp && " +
        "sudo -u nucleus /usr/local/bin/nucleus backup --data /var/lib/nucleus --out $tmp && " +
        "sudo chown -R `$(id -un) $tmp") | Select-Object -Last 1
    $name = ($setPath -split '/')[-1]
    if ($setPath -ne "$tmp/$name" -or $name -notmatch '^\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}$') {
        throw "nucleus backup did not print a set path: $setPath"
    }
    $candidate = Join-Path $Dest $name
    if (Test-Path -LiteralPath $candidate) { throw "$candidate already exists" }

    Write-Host "==> copying $name to $Dest"
    $localCopy = $candidate
    & scp -q -rp @sshOpts "${Target}:$setPath" $localCopy
    if ($LASTEXITCODE -ne 0) { throw "scp failed (exit $LASTEXITCODE)" }

    Write-Host '==> checking every file against the manifest'
    $manifestPath = Join-Path $localCopy 'manifest.json'
    if (-not (Test-Path -LiteralPath $manifestPath)) { throw 'the copy has no manifest.json' }
    $manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
    $files = @($manifest.files)
    $present = @(Get-ChildItem -LiteralPath $localCopy -Recurse -File | Where-Object { $_.FullName -ne $manifestPath })
    if ($files.Count -eq 0 -or $files.Count -ne $present.Count) {
        throw "the manifest lists $($files.Count) files but the copy holds $($present.Count)"
    }
    $bad = @()
    foreach ($f in $files) {
        $p = Join-Path $localCopy ($f.path -replace '/', '\')
        if (-not (Test-Path -LiteralPath $p -PathType Leaf)) { $bad += "$($f.path): missing"; continue }
        $sum = (Get-FileHash -LiteralPath $p -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($sum -ne $f.sha256) { $bad += "$($f.path): FAILED" }
    }
    if ($bad.Count -gt 0) {
        $bad | ForEach-Object { Write-Host $_ }
        throw 'the copy does not match its manifest'
    }
    $ok = $true
    $verified = $true
    Write-Host "==> ok: $localCopy ($($files.Count) files verified)"
}
finally {
    if ($tmp -and $tmp -match $tmpPattern) {
        & ssh @sshOpts $Target "sudo rm -rf $tmp"
        if ($LASTEXITCODE -ne 0) {
            Write-Host "could not delete $tmp on the VM; remove it by hand"
            $ok = $false
        }
    }
    elseif ($tmp) {
        Write-Host "the VM answered mktemp with an unexpected path; nothing deleted: $tmp"
    }
    if (-not $verified -and $localCopy -and (Test-Path -LiteralPath $localCopy)) {
        Remove-Item -LiteralPath $localCopy -Recurse -Force
        Write-Host "removed the unverified local copy $localCopy"
    }
}
if (-not $ok) { exit 1 }
