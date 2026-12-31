<#
Installs, upgrades or removes Gapura on Windows 10 and 11, for the current user.
It needs no administrator:

  irm https://github.com/0xDxTz/gapura/releases/latest/download/install.ps1 | iex

With options:

  & ([scriptblock]::Create((irm https://github.com/0xDxTz/gapura/releases/latest/download/install.ps1))) -Autostart

Running it again upgrades. Games keep running during an upgrade, data and
settings are never touched. GAPURA_DOWNLOAD_URL replaces the address of the
release files, for a mirror or a local build.
#>
param(
    [string]$Version,      # a release such as v0.1.0; the newest one if left out
    [string]$PublicHost,   # name or IP address players connect to
    [switch]$Autostart,    # start with Windows, when you sign in
    [switch]$NoAutostart,  # do not do that any more
    [switch]$NoBrowser,    # do not open the panel when it runs
    [switch]$Uninstall     # stop games, remove the program, keep the data
)

# Everything is in a function, called in the last line: a download that breaks
# off runs nothing.
function Install-Gapura {
    param($Version, $PublicHost, $Autostart, $NoAutostart, $NoBrowser, $Uninstall)
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # the progress bar makes downloads many times slower
    $repo = 'https://github.com/0xDxTz/gapura'
    $dir = Join-Path $env:LOCALAPPDATA 'Programs\Gapura'
    $exe = Join-Path $dir 'gapura.exe'
    $data = Join-Path $env:LOCALAPPDATA 'Gapura'
    $settings = Join-Path $data 'gapura.env'
    $menu = Join-Path ([Environment]::GetFolderPath('Programs')) 'Gapura.lnk'
    $login = Join-Path ([Environment]::GetFolderPath('Startup')) 'Gapura.lnk'

    function Invoke-Program {
        & $exe @args
        if ($LASTEXITCODE -ne 0) { throw "gapura $($args -join ' ') failed." }
    }
    function New-Shortcut($Path, $Arguments) {
        $link = (New-Object -ComObject WScript.Shell).CreateShortcut($Path)
        $link.TargetPath = $exe
        $link.Arguments = $Arguments
        $link.WorkingDirectory = $env:USERPROFILE
        $link.WindowStyle = 7 # minimized; the window closes by itself after a moment
        $link.Description = 'Game server panel'
        $link.Save()
    }

    if ($Uninstall) {
        if (-not (Test-Path $exe)) { throw "Gapura is not installed in $dir." }
        Invoke-Program stop
        Write-Host 'Stopping games. Large worlds can take a few minutes to save.'
        Invoke-Program stop-games
        Remove-Item -Force -ErrorAction SilentlyContinue $menu, $login
        for ($try = 0; (Test-Path $dir) -and $try -lt 20; $try++) { # a program that just ended is still locked for a moment
            Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $dir
            if (Test-Path $dir) { Start-Sleep -Milliseconds 500 }
        }
        if (Test-Path $dir) { throw "$dir could not be deleted. Is a file in it still open?" }
        Write-Host "The program is removed. Worlds, backups, accounts and settings are still in $data"
        Write-Host 'Delete that folder if you do not need them any more.'
        return
    }

    if ([Environment]::OSVersion.Version.Build -lt 17763) { throw 'Gapura needs Windows 10 version 1809 or newer.' }
    $arch = $env:PROCESSOR_ARCHITECTURE
    if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
    # Windows 11 on ARM runs programs for x64.
    if ($arch -notin 'AMD64', 'ARM64') { throw "There is no build for $arch." }
    if ($PublicHost -and $PublicHost -notmatch '^[A-Za-z0-9.:-]+$') { throw '-PublicHost must be a host name or IP address without a port.' }

    if ($env:GAPURA_DOWNLOAD_URL) { $from = $env:GAPURA_DOWNLOAD_URL.TrimEnd('/') }
    elseif ($Version) { $from = "$repo/releases/download/$Version" }
    else { $from = "$repo/releases/latest/download" }
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    $archive = 'gapura_windows_amd64.zip'
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('gapura-' + [guid]::NewGuid())
    New-Item -ItemType Directory $tmp | Out-Null
    try {
        Write-Host "Downloading $from/$archive"
        Invoke-WebRequest -UseBasicParsing "$from/$archive" -OutFile "$tmp\$archive"
        Invoke-WebRequest -UseBasicParsing "$from/checksums.txt" -OutFile "$tmp\checksums.txt"
        # Finds broken downloads; docs/install.md shows how to check who built the file.
        $want = Get-Content "$tmp\checksums.txt" | ForEach-Object { $sum, $name = $_ -split '\s+', 2; if ($name -eq $archive) { $sum } }
        if (-not $want) { throw "checksums.txt does not mention $archive." }
        $got = (Get-FileHash -Algorithm SHA256 "$tmp\$archive").Hash
        if ($got -ne $want) { throw "The checksum of $archive is wrong. It was not installed." }
        Expand-Archive "$tmp\$archive" "$tmp\files"
        & "$tmp\files\gapura.exe" version | Out-Null
        if ($LASTEXITCODE -ne 0) { throw 'The downloaded program does not run on this machine.' }

        New-Item -ItemType Directory -Force $dir | Out-Null
        if (Test-Path $exe) {
            Invoke-Program stop
            # Running games still use the old program. Windows lets us move it, not delete it.
            Get-ChildItem $dir -Filter 'gapura.old-*.exe' | Remove-Item -Force -ErrorAction SilentlyContinue
            Move-Item $exe (Join-Path $dir "gapura.old-$([guid]::NewGuid()).exe")
        }
        Copy-Item "$tmp\files\*" $dir -Force
        Get-ChildItem $dir -Filter 'gapura.old-*.exe' | Remove-Item -Force -ErrorAction SilentlyContinue
    }
    finally { Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $tmp }

    # In the profile, which other users cannot read.
    if (Test-Path $settings) { $lines = @(Get-Content $settings) }
    else {
        $lines = @(
            '# Settings of the panel. Every flag has a variable: --public-url is',
            '# GAPURA_PUBLIC_URL. "gapura serve --help" lists them. To apply: gapura stop, gapura start.',
            '# The panel only answers on this computer. For others in your network: GAPURA_LISTEN=:8420',
            'GAPURA_LISTEN=127.0.0.1:8420',
            'GAPURA_SFTP_LISTEN=127.0.0.1:2022',
            '#GAPURA_PUBLIC_HOST=play.example.com')
    }
    if ($PublicHost) { $lines = @($lines | Where-Object { $_ -notmatch '^GAPURA_PUBLIC_HOST=' }) + "GAPURA_PUBLIC_HOST=$PublicHost" }
    if ($PublicHost -or -not (Test-Path $settings)) {
        New-Item -ItemType Directory -Force $data | Out-Null
        [IO.File]::WriteAllLines($settings, [string[]]$lines) # without the mark that Set-Content puts first
    }

    New-Shortcut $menu 'start'
    if ($Autostart) { New-Shortcut $login 'start --no-browser' }
    if ($NoAutostart) { Remove-Item -Force -ErrorAction SilentlyContinue $login }
    if ($NoBrowser) { Invoke-Program start --no-browser } else { Invoke-Program start }

    Write-Host
    Write-Host "Installed: $(& $exe version)"
    Write-Host '  open       Gapura in the start menu'
    Write-Host "  settings   $settings"
    Write-Host "  data       $data"
    if (Test-Path $login) { Write-Host '  starts     when you sign in to Windows' }
    else { Write-Host '  starts     only by hand; run this again with -Autostart to change that' }
    Write-Host 'When a game starts for the first time, Windows asks whether it may use the network. Allow it, or nobody can join.'
    Write-Host 'Games are not isolated on Windows: only run what you trust, and only invite people you trust.'
}

Install-Gapura -Version $Version -PublicHost $PublicHost -Autostart $Autostart -NoAutostart $NoAutostart -NoBrowser $NoBrowser -Uninstall $Uninstall
