$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    go run ./tools/iconpack -input assets\app-icon.png -out internal\ui\assets
    if ($LASTEXITCODE -ne 0) { throw 'Icon conversion failed' }
    # The pinned generator is a build-time tool only. The .syso is checked in
    # with the source so normal offline builds need no resource tool download.
    go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest cmd\appproxy\app.manifest -ico internal\ui\assets\app.ico -o cmd\appproxy\resources_windows_amd64.syso
    if ($LASTEXITCODE -ne 0) { throw 'Windows resource generation failed' }
} finally { Pop-Location }
