param(
    [ValidateSet('Preview', 'Release')]
    [string]$Mode = 'Preview',
    [string]$SignTool = 'signtool.exe'
)

$ErrorActionPreference = 'Stop'
if ($Mode -eq 'Release' -and (-not $env:BIFROST_WINDOWS_SIGN_THUMBPRINT -or -not $env:BIFROST_TIMESTAMP_URL)) {
    throw 'Set BIFROST_WINDOWS_SIGN_THUMBPRINT and BIFROST_TIMESTAMP_URL before building a signed release.'
}

$repo = Split-Path $PSScriptRoot -Parent
$dist = Join-Path $repo 'dist'
$stage = Join-Path $dist ('.windows-package-' + [Guid]::NewGuid().ToString('N'))
$bundle = Join-Path $stage 'Bifrost'
$exe = Join-Path $bundle 'bin\bifrost.exe'
$app = Join-Path $bundle 'Bifrost.exe'
New-Item -ItemType Directory -Force -Path (Join-Path $bundle 'bin'), (Join-Path $bundle 'scripts') | Out-Null
$previousOS, $previousArch, $previousCGO = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location $repo
try {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = 'windows', 'amd64', '0'
    & go build -trimpath -o $exe ./cmd/bifrost
    if ($LASTEXITCODE -ne 0) { throw 'Go build failed.' }
    & go build -trimpath -ldflags '-H windowsgui -X main.defaultCommand=app' -o $app ./cmd/bifrost
    if ($LASTEXITCODE -ne 0) { throw 'Windows desktop app build failed.' }
    Copy-Item -Path README.md, LICENSE -Destination $bundle
    Copy-Item -Recurse -Path docs -Destination $bundle
    Copy-Item 'scripts\install-windows-login.ps1', 'scripts\install-windows-firewall.ps1' (Join-Path $bundle 'scripts')

    if ($Mode -eq 'Release') {
        & $SignTool sign /sha1 $env:BIFROST_WINDOWS_SIGN_THUMBPRINT /fd SHA256 /tr $env:BIFROST_TIMESTAMP_URL /td SHA256 $exe $app
        if ($LASTEXITCODE -ne 0) { throw 'Authenticode signing failed.' }
        & $SignTool verify /pa /tw $exe $app
        if ($LASTEXITCODE -ne 0) { throw 'Authenticode verification failed.' }
    }

    $name = 'Bifrost-windows-x64-' + $Mode.ToLowerInvariant() + '.zip'
    $archive = Join-Path $stage $name
    Compress-Archive -Path $bundle -DestinationPath $archive
    Move-Item -LiteralPath $archive -Destination (Join-Path $dist $name) -Force
    Write-Output (Join-Path $dist $name)
} finally {
    Pop-Location
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $previousOS, $previousArch, $previousCGO
    Remove-Item -LiteralPath $stage -Recurse -Force
}
