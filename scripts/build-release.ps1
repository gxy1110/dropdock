$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
$WebDir = Join-Path $RootDir "web"
$ServerDir = Join-Path $RootDir "server"
$EmbedDist = Join-Path $ServerDir "internal\webembed\dist"
$OutDir = Join-Path $RootDir "dist-release"

Write-Host "==> 1/3 Building React Web UI..." -ForegroundColor Cyan
Push-Location $WebDir
pnpm install
pnpm run build
Pop-Location

Write-Host "==> 2/3 Embedding Web assets into Go server..." -ForegroundColor Cyan
if (Test-Path $EmbedDist) {
    Get-ChildItem -Path $EmbedDist -Exclude ".gitkeep" | Remove-Item -Recurse -Force
}
Copy-Item -Path (Join-Path $WebDir "dist\*") -Destination $EmbedDist -Recurse -Force

Write-Host "==> 3/3 Cross-compiling DropDock static binaries..." -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
Push-Location $ServerDir
go mod tidy
go test ./...

$targets = @(
    @{ GOOS = "linux";   GOARCH = "amd64"; Name = "dropdock-linux-amd64" },
    @{ GOOS = "linux";   GOARCH = "arm64"; Name = "dropdock-linux-arm64" },
    @{ GOOS = "windows"; GOARCH = "amd64"; Name = "dropdock-windows-amd64.exe" }
)

foreach ($t in $targets) {
    Write-Host "    Building $($t.Name)..." -ForegroundColor Gray
    $env:CGO_ENABLED = "0"
    $env:GOOS = $t.GOOS
    $env:GOARCH = $t.GOARCH
    go build -trimpath -ldflags="-s -w" -o (Join-Path $OutDir $t.Name) ./cmd/dropdock
}
Pop-Location

Write-Host "==> Done! Binaries written to $OutDir" -ForegroundColor Green
