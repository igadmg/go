# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.

<#
.SYNOPSIS
Install GONE for the current user on Windows: the counterpart of install.sh.

.DESCRIPTION
Installs a self-contained GONE toolchain, so the checkout can be moved or
removed afterwards. In a checkout of the GONE repository it builds the
toolchain (src\make.bat, cmd/gone, gonefmt and gonepls, as rebuild.sh does)
and stages the files a distribution has with gone/tools/gonedist. Run from
an unpacked GONE archive (gone<version>.windows-<arch>.zip) it installs that
tree as it is.

The default prefix is %LOCALAPPDATA%\Programs\Gone. The user environment gets
GOROOT and the prefix's bin\ first on the user PATH. No administrator rights
are needed. The machine-wide installer is the msi (gone/doc/16.install.md).

.PARAMETER Prefix
Install directory (default: %LOCALAPPDATA%\Programs\Gone).

.PARAMETER NoBuild
Use the existing build of the checkout, do not run make.bat.

.PARAMETER NoGonepls
Do not install gonepls (the editor language server).

.PARAMETER NoEnv
Do not change the user environment (GOROOT, PATH).

.PARAMETER Quiet
Hide build output and progress.

.EXAMPLE
powershell -ExecutionPolicy Bypass -File gone\scripts\install.ps1
#>

[CmdletBinding()]
param(
	[string]$Prefix = (Join-Path $env:LOCALAPPDATA 'Programs\Gone'),
	[switch]$NoBuild,
	[switch]$NoGonepls,
	[switch]$NoEnv,
	[switch]$Quiet
)

Set-StrictMode -Version 2.0
$ErrorActionPreference = 'Stop'

function Write-Note([string]$Message) {
	if (-not $Quiet) { Write-Host "install.ps1: $Message" }
}

function Stop-Install([string]$Message) {
	Write-Host "install.ps1: $Message" -ForegroundColor Red
	exit 1
}

# Invoke-Native runs a program, hiding its output with -Quiet unless it fails.
# Its output goes to the host, never into the return value.
function Invoke-Native([string]$Dir, [string]$File, [string[]]$Arguments) {
	# Windows PowerShell turns redirected stderr lines of a native program
	# into errors; with Stop the first one would end the script.
	$ErrorActionPreference = 'Continue'
	Push-Location -LiteralPath $Dir
	try {
		if ($Quiet) {
			$out = & $File @Arguments 2>&1
			if ($LASTEXITCODE -ne 0) { $out | ForEach-Object { Write-Host $_ } }
		} else {
			& $File @Arguments 2>&1 | ForEach-Object { Write-Host $_ }
		}
		return ($LASTEXITCODE -eq 0)
	} finally {
		Pop-Location
	}
}

# Find-GoDir returns the first directory of a PATH value that has go.exe. An
# entry may name a drive that is gone or be no path at all; such ones are
# skipped, where Join-Path and Test-Path would end the script.
function Find-GoDir([string]$PathValue) {
	foreach ($dir in $PathValue -split ';') {
		if (-not $dir) { continue }
		try {
			$path = [Environment]::ExpandEnvironmentVariables($dir).Trim('"')
			if ([IO.File]::Exists([IO.Path]::Combine($path, 'go.exe'))) { return $dir }
		} catch { }
	}
}

# -LiteralPath everywhere: a path with [ or ] is a pattern to -Path, and
# would name another directory (R51).
$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
if (-not (Test-Path -LiteralPath (Join-Path $root 'src\make.bat')) -or -not (Test-Path -LiteralPath (Join-Path $root 'VERSION'))) {
	Stop-Install "not a GONE source tree: $root"
}
$fromDist = Test-Path -LiteralPath (Join-Path $root '.gone-dist')

$Prefix = [IO.Path]::GetFullPath($Prefix).TrimEnd('\')
$home_ = [IO.Path]::GetFullPath($env:USERPROFILE).TrimEnd('\')
if ($Prefix -eq $home_ -or $Prefix.Length -le 3) {
	Stop-Install "refusing to install into $Prefix; choose a dedicated directory"
}
if (($Prefix + '\').StartsWith($root + '\', [StringComparison]::OrdinalIgnoreCase)) {
	Stop-Install "the prefix must be outside the source tree: $root"
}
if (($root + '\').StartsWith($Prefix + '\', [StringComparison]::OrdinalIgnoreCase)) {
	Stop-Install "the prefix must not contain the source tree: $root"
}
if (Test-Path -LiteralPath $Prefix) {
	if (-not (Test-Path -LiteralPath $Prefix -PathType Container)) { Stop-Install "$Prefix exists and is not a directory" }
	$isEmpty = -not (Get-ChildItem -Force -LiteralPath $Prefix | Select-Object -First 1)
	if (-not $isEmpty -and -not (Test-Path -LiteralPath (Join-Path $Prefix '.gone-install'))) {
		Stop-Install "$Prefix is not empty and was not installed by this script; use -Prefix to choose another directory"
	}
}

# Clean environment for the builds: nothing may point go at another tree or target.
foreach ($v in 'GOOS', 'GOARCH', 'GOFLAGS', 'GOBIN', 'GOEXPERIMENT', 'CGO_ENABLED', 'GOWORK') {
	Remove-Item "Env:$v" -ErrorAction SilentlyContinue
}
$env:GOTOOLCHAIN = 'local'
$go = Join-Path $root 'bin\go.exe'

if (-not $fromDist) {
	if (-not $NoBuild) {
		Write-Note "building GONE in $root"
		# .\make.bat, not make.bat: with NoDefaultCurrentDirectoryInExePath
		# set, cmd does not look for commands in the current directory.
		if (-not (Invoke-Native (Join-Path $root 'src') 'cmd.exe' @('/c', '.\make.bat'))) {
			Stop-Install 'the toolchain build failed; nothing was installed'
		}
		$env:GOROOT = $root
		foreach ($pair in @(@('gone', 'cmd/gone'), @('gonefmt', 'cmd/compile/gonefmt'))) {
			if (-not (Invoke-Native $root $go @('build', '-o', (Join-Path $root "bin\$($pair[0]).exe"), $pair[1]))) {
				Stop-Install "$($pair[1]) was not built; nothing was installed"
			}
		}
		if (-not $NoGonepls) {
			$gopls = Join-Path $root 'tools\gopls'
			if (Test-Path -LiteralPath (Join-Path $gopls 'gonepls\main.go')) {
				# install-gonepls.sh: a local go install, dependencies through GOPROXY.
				$env:GOBIN = Join-Path $root 'bin'
				$env:GO111MODULE = 'on'
				$env:GOWORK = 'off'
				if (-not (Invoke-Native $gopls $go @('install', './gonepls'))) {
					Write-Note 'warning: gonepls was not built; the rest of GONE is installed'
				}
				Remove-Item Env:GOBIN, Env:GO111MODULE, Env:GOWORK -ErrorAction SilentlyContinue
			} else {
				Write-Note 'warning: no tools submodule, gonepls is not installed (git submodule update --init tools)'
			}
		}
	}
	foreach ($cmd in 'go', 'gofmt', 'gone', 'gonefmt') {
		if (-not (Test-Path -LiteralPath (Join-Path $root "bin\$cmd.exe"))) {
			Stop-Install "the toolchain has no bin\$cmd.exe; run without -NoBuild"
		}
	}
}

$parent = Split-Path -Parent $Prefix
New-Item -ItemType Directory -Force $parent | Out-Null
$stage = Join-Path $parent ('.gone-install.' + [IO.Path]::GetRandomFileName())
$backup = $null
$installed = $false
try {
	Write-Note "copying the toolchain to $stage"
	if ($fromDist) {
		Copy-Item -Recurse -Force -LiteralPath $root -Destination $stage
		Remove-Item -Force -LiteralPath (Join-Path $stage '.gone-install') -ErrorAction SilentlyContinue
		if ($NoGonepls) { Remove-Item -Force -LiteralPath (Join-Path $stage 'bin\gonepls.exe') -ErrorAction SilentlyContinue }
	} else {
		New-Item -ItemType Directory $stage | Out-Null
		$env:GOROOT = $root
		$env:GO111MODULE = 'off'
		$distArgs = @('run', './gone/tools/gonedist', '-reuse', '-stage', $stage)
		if ($Quiet) { $distArgs += '-q' }
		if ($NoGonepls) { $distArgs += '-no-gonepls' }
		$ok = Invoke-Native $root $go $distArgs
		Remove-Item Env:GO111MODULE -ErrorAction SilentlyContinue
		if (-not $ok) { Stop-Install 'cannot stage the toolchain' }
	}

	# The staged go must find its own GOROOT, not the checkout it was built in.
	Remove-Item Env:GOROOT -ErrorAction SilentlyContinue
	$stageGo = Join-Path $stage 'bin\go.exe'
	$got = (& $stageGo env GOROOT | Out-String).Trim()
	if (-not $got -or [IO.Path]::GetFullPath($got).TrimEnd('\') -ne $stage) {
		Stop-Install "the staged go does not find its GOROOT at $stage (got: $got)"
	}
	$version = (& $stageGo version | Out-String).Trim()

	$marker = @('gone-install=1', "version=$version", "source=$root", "prefix=$Prefix")
	[IO.File]::WriteAllText((Join-Path $stage '.gone-install'), (($marker -join "`n") + "`n"))

	if (Test-Path -LiteralPath $Prefix) {
		$backup = Join-Path $parent ('.gone-backup.' + [IO.Path]::GetRandomFileName())
		try {
			Move-Item -LiteralPath $Prefix -Destination $backup
		} catch {
			Stop-Install "cannot move the old install aside (is gonepls or go running from it? close VS Code): $($_.Exception.Message)"
		}
	}
	Move-Item -LiteralPath $stage -Destination $Prefix
	$installed = $true
} finally {
	if (-not $installed -and $backup -and (Test-Path -LiteralPath $backup) -and -not (Test-Path -LiteralPath $Prefix)) {
		Move-Item -LiteralPath $backup -Destination $Prefix -ErrorAction SilentlyContinue
	}
	if (Test-Path -LiteralPath $stage) { Remove-Item -Recurse -Force -LiteralPath $stage -ErrorAction SilentlyContinue }
	if ($installed -and $backup -and (Test-Path -LiteralPath $backup)) {
		Remove-Item -Recurse -Force -LiteralPath $backup -ErrorAction SilentlyContinue
	}
}

$bin = Join-Path $Prefix 'bin'
if (-not $NoEnv) {
	# PATH through the registry: [Environment]::SetEnvironmentVariable would
	# store it as REG_SZ and break %VAR% entries of the user's PATH.
	$key = Get-Item 'HKCU:\Environment'
	$path = $key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
	$entries = @($path -split ';' | Where-Object { $_ -and ($_.TrimEnd('\') -ne $bin) })
	$newPath = (@($bin) + $entries) -join ';'
	Set-ItemProperty 'HKCU:\Environment' -Name Path -Value $newPath -Type ExpandString
	# Setting GOROOT this way also tells running programs that the
	# environment changed (WM_SETTINGCHANGE).
	[Environment]::SetEnvironmentVariable('GOROOT', $Prefix, 'User')
	Write-Note "user environment: GOROOT=$Prefix, $bin first on the user PATH"

	# Windows puts the system PATH before the user PATH: a machine-wide Go
	# would still win.
	$dir = Find-GoDir ([Environment]::GetEnvironmentVariable('Path', 'Machine'))
	if ($dir) {
		Write-Note "warning: the system PATH has go.exe in $dir, which comes before the user PATH; remove it there or use the msi"
	}
}

Write-Note "installed $version in $Prefix"
if (-not $NoEnv) {
	Write-Note 'open a new terminal (and restart VS Code) to use it'
} else {
	Write-Note "add $bin to PATH (GOROOT=$Prefix)"
}
Write-Note "uninstall with: powershell -ExecutionPolicy Bypass -File `"$Prefix\gone\scripts\uninstall.ps1`""
