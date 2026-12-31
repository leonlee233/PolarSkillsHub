#Requires -Version 7.4
# Run on Windows with WiX 5.0.2; no install or elevation required.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Version,
    [string]$Dist = 'dist',
    [ValidatePattern('^[0-9A-Fa-f]{40}$')][string]$SigningThumbprint
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$PSNativeCommandUseErrorActionPreference = $true

# MSI compares only three integer fields. Keep prereleases below each final release.
if ($Version -cnotmatch '^v(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]{0,2})\.(0|[1-9][0-9]?)(?:-(alpha|beta|rc)\.([1-9][0-9]{0,2}))?\z') {
    throw 'Expected vX.Y.Z or vX.Y.Z-{alpha,beta,rc}.N.'
}
$major = [int]$Matches[1]
$minor = [int]$Matches[2]
$patch = [int]$Matches[3]
$stage = 999
if ($Matches.ContainsKey(4)) {
    $n = [int]$Matches[5]
    if ($n -gt 249) { throw 'Prerelease number must be 1..249.' }
    $stage = @{ alpha = 0; beta = 250; rc = 500 }[$Matches[4]] + $n
}
if ($major -gt 255 -or $minor -gt 255 -or $patch -gt 64) { throw 'Maximum MSI version: v255.255.64.' }
$msiVersion = "$major.$minor.$($patch * 1000 + $stage)"
if ((wix --version) -notmatch '^5\.0\.2(\+|$)') { throw 'Expected WiX 5.0.2.' }
$Dist = (Resolve-Path -LiteralPath $Dist).Path
$license = (Resolve-Path -LiteralPath "$PSScriptRoot/../../LICENSE").Path

function Sign-ReleaseFile([string]$File) {
    if (-not $SigningThumbprint) { return }
    # SignTool uses a pre-provisioned identity in CurrentUser\My, never a PFX in the tree.
    signtool.exe sign /sha1 $SigningThumbprint /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 $File
    signtool.exe verify /pa /all $File
    $signature = Get-AuthenticodeSignature -LiteralPath $File
    if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.Thumbprint -ne $SigningThumbprint -or !$signature.TimeStamperCertificate) {
        throw "Unverified signature or missing timestamp: $File"
    }
}

if (-not $SigningThumbprint) { Write-Warning 'Building UNSIGNED EXE and MSI assets.' }
foreach ($arch in 'amd64', 'arm64') {
    $exe = Join-Path $Dist "psh-windows-$arch.exe"
    $platform = @{ amd64 = 'x64'; arm64 = 'arm64' }[$arch]
    $machine = @{ amd64 = 0x8664; arm64 = 0xaa64 }[$arch]
    $bytes = [IO.File]::ReadAllBytes($exe)
    $pe = [BitConverter]::ToInt32($bytes, 60)
    if ([BitConverter]::ToUInt32($bytes, $pe) -ne 0x4550 -or [BitConverter]::ToUInt16($bytes, $pe + 4) -ne $machine) {
        throw "Not a $platform Windows binary: $exe"
    }
    if ($IsWindows -and [Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString() -eq $platform -and (& $exe version) -cne "psh $Version") {
        throw "Version mismatch: $exe"
    }
    $work = [IO.Directory]::CreateTempSubdirectory('psh-msi-')
    try {
        Sign-ReleaseFile $exe
        $msi = Join-Path $work.FullName "psh-windows-$arch.msi"
        wix build "$PSScriptRoot/Package.wxs" -arch $platform -d "PshBinary=$exe" -d "License=$license" `
            -d "MsiVersion=$msiVersion" -pdbtype none -intermediatefolder "$($work.FullName)/obj" -o $msi
        Sign-ReleaseFile $msi
        # Extract without executing installation actions; compare *signed* payloads too.
        $extract = Join-Path $work.FullName 'payload'
        wix msi decompile -x $extract -intermediateFolder "$($work.FullName)/check" -o "$($work.FullName)/check.wxs" $msi
        $hashes = Get-ChildItem -LiteralPath $extract -File -Recurse | Get-FileHash -Algorithm SHA256
        foreach ($source in $exe, $license) {
            if ($hashes.Hash -notcontains (Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash) {
                throw "Payload mismatch: $source"
            }
        }
        Copy-Item -LiteralPath $msi -Destination $Dist
        Write-Output "Verified $arch MSI payload ($Version -> $msiVersion)."
    } finally {
        $work.Delete($true)
    }
}
