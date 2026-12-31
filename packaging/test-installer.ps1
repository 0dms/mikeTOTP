# Installs, checks and removes mikeTOTP for the current user. Run only on a
# disposable Windows machine, with the installer in dist.
$ErrorActionPreference = 'Stop'
function Check($ok, $what) { if (-not $ok) { throw "Failed: $what" }; Write-Host "ok: $what" }
function Run($file) {
  $p = Start-Process $file -ArgumentList '/S' -PassThru
  if (-not $p.WaitForExit(120000)) { $p.Kill(); throw "$file did not finish" }
  $p.ExitCode
}

$version = (Get-Content VERSION -Raw).Trim()
$setup = (Resolve-Path "dist/mikeTOTP-v$version-windows-setup.exe").Path
$dir = "$env:LOCALAPPDATA\Programs\mikeTOTP"
$menu = "$([Environment]::GetFolderPath('Programs'))\mikeTOTP.lnk"
$startup = "$([Environment]::GetFolderPath('Startup'))\mikeTOTP.lnk"
$key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\mikeTOTP'

Check ((Run $setup) -eq 0) 'installs'
Check ((& "$dir\mikeTOTP.exe" version) -like "*v$version*") 'program runs'
Check (Test-Path "$dir\mikeTOTP-tray.exe") 'tray program'
Check (Test-Path $menu) 'Start menu entry'
Check (-not (Test-Path $startup)) 'does not start at sign-in unless chosen'
Check (Test-Path $key) 'listed in Settings'
$machine = [BitConverter]::ToUInt16([IO.File]::ReadAllBytes("$dir\mikeTOTP.exe"), [BitConverter]::ToInt32([IO.File]::ReadAllBytes("$dir\mikeTOTP.exe"), 60) + 4)
$native = if ([Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq 'Arm64') { 0xAA64 } else { 0x8664 }
Check ($machine -eq $native) 'matches the processor'

# A running program must not be half replaced.
$lock = [IO.File]::Open("$dir\mikeTOTP-tray.exe", 'Open', 'Read', 'Read')
Check ((Run $setup) -ne 0) 'refuses while the tray runs'
$lock.Close()
Check ((Run $setup) -eq 0) 'installs over itself'

# The uninstaller continues from a temporary copy.
$null = Run "$dir\uninstall.exe"
for ($i = 0; $i -lt 60 -and ((Test-Path $dir) -or (Test-Path $key)); $i++) { Start-Sleep -Milliseconds 500 }
Check (-not (Test-Path $dir)) 'folder removed'
Check (-not (Test-Path $menu)) 'Start menu entry removed'
Check (-not (Test-Path $key)) 'no longer listed'
