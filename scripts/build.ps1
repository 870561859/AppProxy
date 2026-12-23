param([switch]$Offline)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $root 'dist'
$vendor = Join-Path $root 'vendor'
New-Item -ItemType Directory -Path $dist, $vendor -Force | Out-Null

function Get-VerifiedArchive($Uri, $Path, $ExpectedHash) {
    if (-not (Test-Path -LiteralPath $Path)) {
        if ($Offline) { throw "缺少离线文件：$Path" }
        Invoke-WebRequest -Uri $Uri -OutFile $Path -TimeoutSec 60
    }
    $actual = (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash
    if ($actual -ne $ExpectedHash) { throw "SHA-256 验证失败：$Path" }
}

$binZip = Join-Path $vendor 'WinDivert-2.2.2-A.zip'
$sourceZip = Join-Path $vendor 'WinDivert-source-v2.2.2.zip'
Get-VerifiedArchive 'https://github.com/basil00/WinDivert/releases/download/v2.2.2/WinDivert-2.2.2-A.zip' $binZip '63CB41763BB4B20F600B6DE04E991A9C2BE73279E317D4D82F237B150C5F3F15'
Get-VerifiedArchive 'https://github.com/basil00/WinDivert/archive/refs/tags/v2.2.2.zip' $sourceZip '65EC79C9E6AFA99F648A3F4D1F6DB794640B40D0B65BD438770EA503EE14ECB7'

Add-Type -AssemblyName System.IO.Compression.FileSystem
$archive = [IO.Compression.ZipFile]::OpenRead($binZip)
try {
    foreach ($name in @('x64/WinDivert.dll', 'x64/WinDivert64.sys', 'LICENSE')) {
        $entry = $archive.GetEntry('WinDivert-2.2.2-A/' + $name)
        if ($null -eq $entry) { throw "缺少 WinDivert 文件：$name" }
        $filename = if ($name -eq 'LICENSE') { 'WinDivert-LICENSE.txt' } else { [IO.Path]::GetFileName($name) }
        [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $dist $filename), $true)
    }
} finally { $archive.Dispose() }
Copy-Item -LiteralPath $sourceZip -Destination $dist -Force
Copy-Item -LiteralPath (Join-Path $root 'cmd\appproxy\app.manifest') -Destination (Join-Path $dist 'AppProxyGo.exe.manifest') -Force
Copy-Item -LiteralPath (Join-Path $root 'LICENSE') -Destination (Join-Path $dist 'AppProxyGo-LICENSE.txt') -Force
Copy-Item -LiteralPath (Join-Path $root 'README.md'), (Join-Path $root 'THIRD_PARTY_NOTICES.md'), (Join-Path $root 'CHANGELOG.md') -Destination $dist -Force
Copy-Item -LiteralPath (Join-Path $root 'docs'), (Join-Path $root 'assets') -Destination $dist -Recurse -Force

Push-Location $root
try {
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    go test ./...
    if ($LASTEXITCODE -ne 0) { throw '测试失败' }
    go build -trimpath -ldflags '-s -w -H=windowsgui' -o dist\AppProxyGo.exe ./cmd/appproxy
    if ($LASTEXITCODE -ne 0) { throw 'GUI 构建失败' }
    go build -trimpath -ldflags '-s -w' -o dist\AppProxyCtl.exe ./cmd/appproxyctl
    if ($LASTEXITCODE -ne 0) { throw 'CLI 构建失败' }
} finally { Pop-Location }

Write-Output "构建完成：$dist"
