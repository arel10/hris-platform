<#
.SYNOPSIS
  Restore & verifikasi integritas backup terenkripsi PostgreSQL Ranah HRIS (.dump.enc) untuk Windows / Live Recovery Drill.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$DatabaseUrl,

    [Parameter(Mandatory = $true)]
    [string]$EncryptionKey,

    [Parameter(Mandatory = $true)]
    [string]$BackupFile,

    [string]$PgBinDir = ""
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $BackupFile)) {
    throw "File backup tidak ditemukan: $BackupFile"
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

$pgRestore = Resolve-PgTool "pg_restore"
$psql = Resolve-PgTool "psql"

$sw = [System.Diagnostics.Stopwatch]::StartNew()

# 1. Verifikasi SHA-256 jika manifest tersedia
$shaFile = $BackupFile + ".sha256"
if (Test-Path $shaFile) {
    $expected = ((Get-Content -Path $shaFile -Raw).Trim() -split '\s+')[0].ToLowerInvariant()
    $actual = (Get-FileHash -Path $BackupFile -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($expected -ne $actual) {
        throw "Checksum SHA-256 tidak cocok! Expected=$expected Actual=$actual"
    }
}

# 2. Verifikasi HMAC-SHA256 & dekripsi AES-256-CBC
$raw = [System.IO.File]::ReadAllBytes($BackupFile)
if ($raw.Length -lt 4 + 1 + 16 + 16 + 16 + 32) {
    throw "Format arsip terenkripsi tidak valid (terlalu pendek)."
}
$magic = [System.Text.Encoding]::ASCII.GetString($raw, 0, 4)
if ($magic -ne "RNHB" -or $raw[4] -ne 1) {
    throw "Header arsip terenkripsi tidak dikenali."
}

$salt = New-Object byte[] 16
$iv = New-Object byte[] 16
[Array]::Copy($raw, 5, $salt, 0, 16)
[Array]::Copy($raw, 21, $iv, 0, 16)

$payloadLen = $raw.Length - 32
$payload = New-Object byte[] $payloadLen
[Array]::Copy($raw, 0, $payload, 0, $payloadLen)

$storedTag = New-Object byte[] 32
[Array]::Copy($raw, $payloadLen, $storedTag, 0, 32)

$kdf = New-Object System.Security.Cryptography.Rfc2898DeriveBytes(
    $EncryptionKey, $salt, 200000, [System.Security.Cryptography.HashAlgorithmName]::SHA256
)
$encKey = $kdf.GetBytes(32)
$macKey = $kdf.GetBytes(32)
$kdf.Dispose()

$hmac = New-Object System.Security.Cryptography.HMACSHA256(,$macKey)
$calcTag = $hmac.ComputeHash($payload)
$hmac.Dispose()

$diff = 0
for ($i = 0; $i -lt 32; $i++) {
    $diff = $diff -bor ($storedTag[$i] -bxor $calcTag[$i])
}
if ($diff -ne 0) {
    throw "Verifikasi HMAC gagal: kunci enkripsi salah atau arsip backup rusak."
}

$cipherLen = $payloadLen - 37
$cipherBytes = New-Object byte[] $cipherLen
[Array]::Copy($raw, 37, $cipherBytes, 0, $cipherLen)

$aes = [System.Security.Cryptography.Aes]::Create()
$aes.KeySize = 256
$aes.Mode = [System.Security.Cryptography.CipherMode]::CBC
$aes.Padding = [System.Security.Cryptography.PaddingMode]::PKCS7
$aes.Key = $encKey
$aes.IV = $iv
$decryptor = $aes.CreateDecryptor()
$plainBytes = $decryptor.TransformFinalBlock($cipherBytes, 0, $cipherBytes.Length)
$decryptor.Dispose()
$aes.Dispose()

$tempDump = Join-Path ([System.IO.Path]::GetTempPath()) ("ranah_restore_" + [guid]::NewGuid().ToString("N") + ".dump")
try {
    [System.IO.File]::WriteAllBytes($tempDump, $plainBytes)

    & $pgRestore --dbname=$DatabaseUrl --clean --if-exists --no-owner --no-privileges --exit-on-error $tempDump
    if ($LASTEXITCODE -ne 0) {
        throw "pg_restore gagal dengan kode $LASTEXITCODE"
    }

    $verifySql = @"
SELECT json_build_object(
  'schema_migrations', (SELECT COUNT(*) FROM schema_migrations),
  'roles', (SELECT COUNT(*) FROM roles),
  'users', (SELECT COUNT(*) FROM users),
  'employees', (SELECT COUNT(*) FROM employees),
  'audit_logs', (SELECT COUNT(*) FROM audit_logs),
  'payroll_periods', (SELECT COUNT(*) FROM payroll_periods),
  'immutability_triggers', (
    SELECT COUNT(*) FROM pg_trigger
    WHERE NOT tgisinternal
      AND tgname IN (
        'trg_audit_logs_immutable',
        'trg_audit_logs_no_truncate',
        'trg_payroll_periods_immutable',
        'trg_payroll_records_immutable',
        'trg_payroll_record_items_immutable',
        'trg_payslips_immutable',
        'trg_payroll_adjustments_immutable'
      )
  )
);
"@
    $verifyJson = (& $psql $DatabaseUrl -v ON_ERROR_STOP=1 -At -c $verifySql) | Out-String
    if ($LASTEXITCODE -ne 0) {
        throw "Verifikasi pasca-restore gagal."
    }

    $sw.Stop()
    $verifyObj = $verifyJson.Trim() | ConvertFrom-Json
    [pscustomobject]@{
        RestoredFrom    = (Resolve-Path $BackupFile).Path
        DurationSeconds = [math]::Round($sw.Elapsed.TotalSeconds, 2)
        Integrity       = $verifyObj
    } | ConvertTo-Json -Depth 4
} finally {
    if (Test-Path $tempDump) { Remove-Item -Force $tempDump -ErrorAction SilentlyContinue }
}
