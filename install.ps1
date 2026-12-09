param(
  [string]$Version = $(if ($env:MOS_VERSION) { $env:MOS_VERSION } else { "latest" }),
  [string]$InstallDir = $(if ($env:MOS_INSTALL_DIR) { $env:MOS_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "motionscript\bin" })
)

$ErrorActionPreference = "Stop"

$Repo = "egoist/motionscript"
$Binary = "mos.exe"

function Get-Arch {
  $arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
  switch ($arch) {
    "x64"   { return "amd64" }
    "amd64" { return "amd64" }
    "arm64" { return "arm64" }
    default { throw "Unsupported architecture: $arch" }
  }
}

$arch = Get-Arch
$archive = "mos_windows_${arch}.zip"

if ($Version -eq "latest") {
  $baseUrl = "https://github.com/${Repo}/releases/latest/download"
} else {
  $tag = if ($Version.StartsWith("v")) { $Version } else { "v$Version" }
  $baseUrl = "https://github.com/${Repo}/releases/download/${tag}"
}

$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("mos-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmpDir -Force | Out-Null

try {
  $archivePath = Join-Path $tmpDir $archive
  $checksumsPath = Join-Path $tmpDir "checksums.txt"

  Write-Host "Downloading mos (windows/${arch}, ${Version})..."
  Invoke-WebRequest -Uri "${baseUrl}/${archive}" -OutFile $archivePath -UseBasicParsing

  try {
    Invoke-WebRequest -Uri "${baseUrl}/checksums.txt" -OutFile $checksumsPath -UseBasicParsing
    $expectedLine = Get-Content $checksumsPath | Where-Object { $_ -match "\s+$([regex]::Escape($archive))$" } | Select-Object -First 1
    if ($expectedLine) {
      $expected = ($expectedLine -split "\s+")[0].ToLowerInvariant()
      $actual = (Get-FileHash -Path $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
      if ($expected -ne $actual) {
        throw "Checksum mismatch for ${archive} (expected ${expected}, got ${actual})"
      }
    }
  } catch {
    if ($_.Exception.Message -like "Checksum mismatch*") {
      throw
    }
  }

  $extractDir = Join-Path $tmpDir "extract"
  Expand-Archive -Path $archivePath -DestinationPath $extractDir -Force

  $srcBin = Join-Path $extractDir $Binary
  if (-not (Test-Path $srcBin)) {
    throw "Binary '${Binary}' not found in archive"
  }

  New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
  $destBin = Join-Path $InstallDir $Binary
  Copy-Item -Path $srcBin -Destination $destBin -Force

  # Add InstallDir to user PATH if not already present
  $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
  $pathEntries = @()
  if ($userPath) {
    $pathEntries = $userPath -split ";" | Where-Object { $_ -ne "" }
  }
  if ($pathEntries -notcontains $InstallDir) {
    $newPath = ($pathEntries + $InstallDir) -join ";"
    [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    Write-Host "Added ${InstallDir} to your user PATH."
  }
  if (($env:Path -split ";") -notcontains $InstallDir) {
    $env:Path = "${InstallDir};${env:Path}"
  }

  $ver = & $destBin version
  Write-Host "Installed ${ver} to ${destBin}"
} finally {
  Remove-Item -Path $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
