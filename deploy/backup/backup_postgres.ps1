<#
.SYNOPSIS
  Backup terenkripsi PostgreSQL Ranah HRIS untuk Windows / Live Recovery Drill (SRS NFR-006).
  Menghasilkan arsip terenkripsi AES-256-CBC + HMAC-SHA256 (Encrypt-then-MAC, PBKDF2 200.000 iterasi)
  serta manifest checksum .sha256.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$DatabaseUrl,

    [Parameter(Mandatory = $true)]
    [string]$EncryptionKey,

    [string]$OutputDir = ".\backups",
    [string]$PgBinDir = "",
    [int]$DailyRetentionDays = 30
)

$ErrorActionPreference = "Stop"

if ($EncryptionKey.Length -lt 16) {
    throw "EncryptionKey minimal 16 karakter."
}

function Resolve-PgTool([string]$Name) {
    if ($PgBinDir -ne "" -and (Test-Path (Join-Path $PgBinDir "$Name.exe"))) {
        return (Join-Path $PgBinDir "$Name.exe")
    }
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $candidates = @(
        "C:\Program Files\PostgreSQL\17\bin\$Name.exe",
        "C:\Program Files\PostgreSQL\16\bin\$Name.exe"
    )
    foreach ($p in $candidates) {
        if (Test-Path $p) { return $p }
    }
    throw "Tool $Name tidak ditemukan di PATH maupun direktori PostgreSQL standar."
}

$pgDump = Resolve-PgTool "pg_dump"
$utc = (Get-Date).ToUniversalTime()
$tier = if ($utc.Day -eq 1) { "monthly" } else { "daily" }
$ts = $utc.ToString("yyyyMMddTHHmmssZ")
$tierDir = Join-Path $OutputDir $tier
New-Item -ItemType Directory -Force -Path $tierDir | Out-Null

$tempDump = Join-Path ([System.IO.Path]::GetTempPath()) ("ranah_" + [guid]::NewGuid().ToString("N") + ".dump")
$encPath = Join-Path $tierDir ("ranah_" + $tier + "_" + $ts + ".dump.enc")
$shaPath = $encPath + ".sha256"

try {
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    & $pgDump $DatabaseUrl --format=custom --compress=6 --no-owner --no-privileges --file=$tempDump
    if ($LASTEXITCODE -ne 0) {
        throw "pg_dump gagal dengan kode $LASTEXITCODE"
    }

    $plainBytes = [System.IO.File]::ReadAllBytes($tempDump)

    # Format biner: [Magic "RNHB" (4B)] [Ver 1 (1B)] [Salt (16B)] [IV (16B)] [Ciphertext] [HMAC-SHA256 (32B)]
    $salt = New-Object byte[] 16
    $iv = New-Object byte[] 16
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    $rng.GetBytes($salt)
    $rng.GetBytes($iv)
    $rng.Dispose()

    $kdf = New-Object System.Security.Cryptography.Rfc2898DeriveBytes(
        $EncryptionKey, $salt, 200000, [System.Security.Cryptography.HashAlgorithmName]::SHA256
    )
    $encKey = $kdf.GetBytes(32)
    $macKey = $kdf.GetBytes(32)
    $kdf.Dispose()

    $aes = [System.Security.Cryptography.Aes]::Create()
    $aes.KeySize = 256
    $aes.Mode = [System.Security.Cryptography.CipherMode]::CBC
    $aes.Padding = [System.Security.Cryptography.PaddingMode]::PKCS7
    $aes.Key = $encKey
    $aes.IV = $iv
    $encryptor = $aes.CreateEncryptor()
    $cipherBytes = $encryptor.TransformFinalBlock($plainBytes, 0, $plainBytes.Length)
    $encryptor.Dispose()
    $aes.Dispose()

    $ms = New-Object System.IO.MemoryStream
    $magic = [System.Text.Encoding]::ASCII.GetBytes("RNHB")
    $ms.Write($magic, 0, 4)
    $ms.WriteByte(1)
    $ms.Write($salt, 0, 16)
    $ms.Write($iv, 0, 16)
    $ms.Write($cipherBytes, 0, $cipherBytes.Length)
    $payload = $ms.ToArray()

    $hmac = New-Object System.Security.Cryptography.HMACSHA256(,$macKey)
    $tag = $hmac.ComputeHash($payload)
    $hmac.Dispose()

    $ms.Write($tag, 0, $tag.Length)
    [System.IO.File]::WriteAllBytes($encPath, $ms.ToArray())
    $ms.Dispose()

    $hash = (Get-FileHash -Path $encPath -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash  $(Split-Path -Leaf $encPath)" | Set-Content -Path $shaPath -Encoding ASCII

    # Pruning lokal harian
    $cutoff = (Get-Date).AddDays(-$DailyRetentionDays)
    Get-ChildItem -Path (Join-Path $OutputDir "daily") -Filter "ranah_daily_*.dump.enc*" -ErrorAction SilentlyContinue |
        Where-Object { $_.LastWriteTime -lt $cutoff } | Remove-Item -Force -ErrorAction SilentlyContinue

    $sw.Stop()
    [pscustomobject]@{
        BackupFile      = (Resolve-Path $encPath).Path
        Sha256File      = (Resolve-Path $shaPath).Path
        Sha256          = $hash
        EncryptedBytes  = (Get-Item $encPath).Length
        PlainDumpBytes  = $plainBytes.Length
        DurationSeconds = [math]::Round($sw.Elapsed.TotalSeconds, 2)
    } | ConvertTo-Json
} finally {
    if (Test-Path $tempDump) { Remove-Item -Force $tempDump -ErrorAction SilentlyContinue }
}
