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
	Push-Location $Dir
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

$root = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
if (-not (Test-Path (Join-Path $root 'src\make.bat')) -or -not (Test-Path (Join-Path $root 'VERSION'))) {
	Stop-Install "not a GONE source tree: $root"
}
$fromDist = Test-Path (Join-Path $root '.gone-dist')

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
if (Test-Path $Prefix) {
	if (-not (Test-Path $Prefix -PathType Container)) { Stop-Install "$Prefix exists and is not a directory" }
	$isEmpty = -not (Get-ChildItem -Force $Prefix | Select-Object -First 1)
	if (-not $isEmpty -and -not (Test-Path (Join-Path $Prefix '.gone-install'))) {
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
			if (Test-Path (Join-Path $gopls 'gonepls\main.go')) {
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
		if (-not (Test-Path (Join-Path $root "bin\$cmd.exe"))) {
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
		Copy-Item -Recurse -Force $root $stage
		Remove-Item -Force (Join-Path $stage '.gone-install') -ErrorAction SilentlyContinue
		if ($NoGonepls) { Remove-Item -Force (Join-Path $stage 'bin\gonepls.exe') -ErrorAction SilentlyContinue }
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
	if (-not $NoEnv) { $marker += 'env=user' }
	[IO.File]::WriteAllText((Join-Path $stage '.gone-install'), (($marker -join "`n") + "`n"))

	if (Test-Path $Prefix) {
		$backup = Join-Path $parent ('.gone-backup.' + [IO.Path]::GetRandomFileName())
		try {
			Move-Item $Prefix $backup
		} catch {
			Stop-Install "cannot move the old install aside (is gonepls or go running from it? close VS Code): $($_.Exception.Message)"
		}
	}
	Move-Item $stage $Prefix
	$installed = $true
} finally {
	if (-not $installed -and $backup -and (Test-Path $backup) -and -not (Test-Path $Prefix)) {
		Move-Item $backup $Prefix -ErrorAction SilentlyContinue
	}
	if (Test-Path $stage) { Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue }
	if ($installed -and $backup -and (Test-Path $backup)) {
		Remove-Item -Recurse -Force $backup -ErrorAction SilentlyContinue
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
	$machine = [Environment]::GetEnvironmentVariable('Path', 'Machine') -split ';'
	foreach ($dir in $machine) {
		if ($dir -and (Test-Path (Join-Path ([Environment]::ExpandEnvironmentVariables($dir)) 'go.exe'))) {
			Write-Note "warning: the system PATH has go.exe in $dir, which comes before the user PATH; remove it there or use the msi"
			break
		}
	}
}

Write-Note "installed $version in $Prefix"
if (-not $NoEnv) {
	Write-Note 'open a new terminal (and restart VS Code) to use it'
} else {
	Write-Note "add $bin to PATH (GOROOT=$Prefix)"
}
Write-Note "uninstall with: powershell -ExecutionPolicy Bypass -File `"$Prefix\gone\scripts\uninstall.ps1`""
