param(
    [int]$Port = 8080,
    [string]$DatabasePath = "data/rlcs.db"
)

$ErrorActionPreference = "Stop"
Push-Location $PSScriptRoot
try {
    & ./make.ps1 build

    $env:PORT = [string]$Port
    $env:DATABASE_PATH = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot $DatabasePath))
    $env:ACTIVE_EVENT = "club-kickoff-2027"
    Write-Host "Open http://localhost:$Port — use Event to browse the Worlds and Major archives."
    & ./bin/server.exe
    if ($LASTEXITCODE -ne 0) { throw "Server exited with code $LASTEXITCODE" }
}
finally {
    Pop-Location
}
