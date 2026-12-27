[CmdletBinding()]
param(
    [string]$Compiler,
    [string]$Feed,
    [string]$PublicKey,
    [switch]$Versioned
)
$ErrorActionPreference = 'Stop'
$Root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
Push-Location $Root
try {
    if (!$Compiler) {
        $Compiler = @(
            'bin\build-tools\inno\ISCC.exe'
            "$env:LOCALAPPDATA\Programs\Inno Setup 7\ISCC.exe"
            "$env:ProgramFiles\Inno Setup 7\ISCC.exe"
            ((Get-Command ISCC.exe -ErrorAction SilentlyContinue).Source)
        ) | Where-Object { $_ -and (Test-Path -LiteralPath $_) } | Select-Object -First 1
    }
    if (!$Compiler) { throw 'Pass -Compiler with the path to the Inno Setup 7 ISCC.exe.' }
    if ((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64') {
        throw 'Run this build with Go for Windows amd64.'
    }
    $Version = (Get-Content desktop\version.txt -Raw).Trim()
    if ($Version -notmatch '^(0|[1-9]\d{0,4})\.(0|[1-9]\d{0,4})\.(0|[1-9]\d{0,4})$' -or
        ($Version.Split('.') | Where-Object { [int]$_ -gt 65535 })) {
        throw 'Use a stable version with three numeric components in the range 0 to 65535.'
    }
    $Definitions = @("/DVersion=$Version")
    $Binary = Join-Path $Root 'bin\GloriousCoreCommunity.exe'
    if ($Versioned) {
        # Leave a running standalone copy untouched while packaging a new build.
        $Binary = Join-Path $Root "bin\GloriousCoreCommunity-$Version-windows-x64.exe"
        $Definitions += "/DBuildPayload=$Binary"
    }
    $Flags = '-w -s -H windowsgui'
    if ($Feed -or $PublicKey) {
        if ($Feed -cnotmatch '^https://[a-zA-Z0-9.-]+(:\d+)?(/[-a-zA-Z0-9_./~]*)?$' -or
            [Convert]::FromBase64String($PublicKey).Length -ne 32) {
            throw 'Supply an HTTPS release directory and a base64 Ed25519 public key.'
        }
        $Flags += " -X main.updateFeed=$Feed -X main.updatePublicKey=$PublicKey"
        $Definitions += '/DWithFeed=1'
    }
    go -C design/icon run .
    if ($LASTEXITCODE) { throw 'Windows resource generation failed.' }
    npm --prefix desktop run build
    if ($LASTEXITCODE) { throw 'Frontend build failed.' }
    go -C desktop build -tags production -trimpath -ldflags $Flags -o $Binary .
    if ($LASTEXITCODE) { throw 'Desktop build failed.' }
    $Metadata = (Get-Item -LiteralPath $Binary).VersionInfo
    if ($Metadata.ProductVersion -ne $Version -or $Metadata.ProductName -ne 'Glorious Core Community') {
        throw 'Unexpected Windows product metadata.'
    }
    go -C desktop build -trimpath -ldflags '-w -s -H windowsgui' -o ..\bin\build-tools\CommunitySetupHelper.exe ./cmd/corehandoff
    if ($LASTEXITCODE) { throw 'Setup helper build failed.' }
    & $Compiler /Q @Definitions desktop\installer\windows.iss
    if ($LASTEXITCODE) { throw 'Installer build failed.' }
    Get-FileHash -LiteralPath "bin\GloriousCoreCommunity-$Version-windows-x64-Setup.exe"
} finally {
    Pop-Location
}
