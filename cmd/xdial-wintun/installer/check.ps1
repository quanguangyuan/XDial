# Disposable Windows runner only. Do not launch the application or install a driver.
param([Parameter(Mandatory)][string]$Compiler)
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_OS -ne 'Windows') { throw 'Hosted Windows test only' }
$commit = (git rev-parse HEAD).Trim()
if ($commit -cnotmatch '^[a-f0-9]{40}$') { throw 'Missing revision' }
$rev = $commit.Substring(0, 7)
$payload = Join-Path $PWD 'build/xdial-wintun-tray.exe'
$setup = Join-Path $PWD 'build/Setup.exe'
$env:CGO_ENABLED = '0'
& go build -buildvcs=false -trimpath "-ldflags=-buildid= -H windowsgui -X main.trayBuild=1 -X main.buildRevision=$commit" -tags 'with_gvisor,with_utls' -o $payload ./cmd/xdial-wintun
if ($LASTEXITCODE) { throw 'GUI build failed' }
& $Compiler /V2 "/DREV=$rev" "/DSETUP=$setup" "/DPAYLOAD=$payload" (Join-Path $PSScriptRoot 'setup.nsi')
if ($LASTEXITCODE) { throw 'Installer build failed' }
$hash = (Get-FileHash $payload).Hash
Write-Output "GUI SHA256 $hash"
$dir = Join-Path $env:RUNNER_TEMP "XDial test $rev"
$exe = Join-Path $dir 'xdial-wintun-tray.exe'
$uninstall = Join-Path $dir 'Uninstall.exe'
$key = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\XDialWintunLab-$rev"
$links = @('Programs','DesktopDirectory') | ForEach-Object { Join-Path ([Environment]::GetFolderPath($_)) "XDial Wintun $rev.lnk" }
foreach ($item in @($dir,$key) + $links) { if (Test-Path -LiteralPath $item) { throw 'Test destination already exists' } }
$p = Start-Process -FilePath $setup -ArgumentList "/S /D=$dir" -PassThru -Wait
if ($p.ExitCode -ne 0 -or (Get-FileHash $exe).Hash -ne $hash) { throw 'Install or hash check failed' }
$entry = Get-ItemProperty -LiteralPath $key
if ($entry.DisplayVersion -cne $rev -or !([Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($exe)).Contains($commit))) {
    throw 'Installed GUI and registered version must match the build revision'
}
Write-Output "Installed GUI revision $commit"
if ($entry.InstallLocation -ne $dir -or $entry.UninstallString -ne ('"' + $uninstall + '"')) { throw 'Invalid uninstall registration' }
$ws = New-Object -ComObject WScript.Shell
foreach ($link in $links) {
    if (!(Test-Path -LiteralPath $link)) { throw "Missing $link" }
    $sc = $ws.CreateShortcut($link)
    if ($sc.TargetPath -ne $exe -or $sc.Arguments -or $sc.WorkingDirectory -ne $dir) { throw 'Invalid shortcut' }
}
$p = Start-Process -FilePath $setup -ArgumentList "/S /D=$dir" -PassThru -Wait
if ($p.ExitCode -eq 0 -or (Get-FileHash $exe).Hash -ne $hash) { throw 'Existing installation not protected' }
$keep = Join-Path $dir 'keep.txt'
Set-Content -LiteralPath $keep -Value 'unrelated'
$p = Start-Process -FilePath $uninstall -ArgumentList '/S' -PassThru -Wait
if ($p.ExitCode -ne 0) { throw 'Uninstaller failed' }
foreach ($item in @($exe,$uninstall,$key) + $links) { if (Test-Path -LiteralPath $item) { throw "Leftover $item" } }
if ((Get-Content -LiteralPath $keep) -ne 'unrelated') { throw 'Unrelated file changed' }
Write-Output 'PASS per-user setup, two shortcuts, duplicate protection, uninstall and file preservation'
