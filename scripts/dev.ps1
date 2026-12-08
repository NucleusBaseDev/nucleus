# Launcher for the Nucleus dev tool (tools/dev) on Windows. The same commands
# run on macOS and Linux through scripts/dev.sh. Needs only Go.
#
#   powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 check
#   powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 help
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$env:GOTOOLCHAIN = 'auto'
& go run ./tools/dev @args
exit $LASTEXITCODE
