# Install the latest par release (Windows).
#   irm https://raw.githubusercontent.com/ravegoth/agentic-par/main/install.ps1 | iex
# Env: PAR_VERSION=v1.2.0 to pin, PAR_INSTALL_DIR (default %LOCALAPPDATA%\Programs\par).
$ErrorActionPreference = 'Stop'
$repo = 'ravegoth/agentic-par'
$dir = if ($env:PAR_INSTALL_DIR) { $env:PAR_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\par' }
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$ver = $env:PAR_VERSION
if (-not $ver) { $ver = (Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest").tag_name }
$name = "par_${ver}_windows_$arch"
$base = "https://github.com/$repo/releases/download/$ver"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid())
New-Item -ItemType Directory $tmp | Out-Null
try {
    Invoke-WebRequest "$base/$name.zip" -OutFile "$tmp\$name.zip" -UseBasicParsing
    Invoke-WebRequest "$base/checksums.txt" -OutFile "$tmp\checksums.txt" -UseBasicParsing
    $want = ((Get-Content "$tmp\checksums.txt") -match " $name\.zip$" -split ' ')[0]
    $got = (Get-FileHash "$tmp\$name.zip" -Algorithm SHA256).Hash.ToLower()
    if (-not $want -or $want -ne $got) { throw 'par: checksum mismatch, aborting' }
    Expand-Archive "$tmp\$name.zip" $tmp -Force
    New-Item -ItemType Directory -Force $dir | Out-Null
    Copy-Item "$tmp\$name\par.exe" "$dir\par.exe" -Force
} finally { Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue }
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', "$userPath;$dir", 'User')
    $env:Path += ";$dir"
    Write-Host "added $dir to your user PATH (open a new terminal)"
}
Write-Host "installed $(& "$dir\par.exe" version) to $dir\par.exe"
