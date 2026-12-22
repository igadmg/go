# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.

<#
.SYNOPSIS
Remove a GONE toolchain installed by install.ps1: the counterpart of uninstall.sh.

.DESCRIPTION
Deletes the installation and takes its bin\ off the user PATH and GOROOT out
of the user environment when it points there. It refuses to delete a
directory without the install marker, so a typo in -Prefix cannot remove an
unrelated tree. An msi installation is removed in Apps & features instead.

.PARAMETER Prefix
Installed toolchain to remove (default: the installation this script
belongs to, else %LOCALAPPDATA%\Programs\Gone).

.PARAMETER NoEnv
Keep the user environment unchanged.

.PARAMETER Quiet
Hide progress.
#>

[CmdletBinding()]
param(
	[string]$Prefix = '',
	[switch]$NoEnv,
	[switch]$Quiet
)

Set-StrictMode -Version 2.0
$ErrorActionPreference = 'Stop'

function Write-Note([string]$Message) {
	if (-not $Quiet) { Write-Host "uninstall.ps1: $Message" }
}

function Stop-Uninstall([string]$Message) {
	Write-Host "uninstall.ps1: $Message" -ForegroundColor Red
	exit 1
}

# -LiteralPath everywhere: a prefix with [ or ] is a pattern to -Path, and
# would name another directory (R51).
if (-not $Prefix) {
	# Run from an installed tree (<prefix>\gone\scripts), remove that tree.
	$self = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..'))
	if (Test-Path -LiteralPath (Join-Path $self '.gone-install')) {
		$Prefix = $self
	} else {
		$Prefix = Join-Path $env:LOCALAPPDATA 'Programs\Gone'
	}
}
$Prefix = [IO.Path]::GetFullPath($Prefix).TrimEnd('\')
$home_ = [IO.Path]::GetFullPath($env:USERPROFILE).TrimEnd('\')
if ($Prefix.Length -le 3 -or $Prefix -eq $home_ -or ($home_ + '\').StartsWith($Prefix + '\', [StringComparison]::OrdinalIgnoreCase)) {
	Stop-Uninstall "refusing to remove $Prefix"
}
if (-not (Test-Path -LiteralPath $Prefix -PathType Container)) {
	Stop-Uninstall "no GONE installation at $Prefix"
}
$item = Get-Item -Force -LiteralPath $Prefix
if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) {
	Stop-Uninstall "$Prefix is a link; pass the real installation directory"
}
$marker = Join-Path $Prefix '.gone-install'
if (-not (Test-Path -LiteralPath $marker) -or -not ((Get-Content -LiteralPath $marker) -contains 'gone-install=1')) {
	Stop-Uninstall "$Prefix has no .gone-install marker; refusing to remove it"
}

if (-not $NoEnv) {
	$bin = Join-Path $Prefix 'bin'
	$key = Get-Item 'HKCU:\Environment'
	$path = $key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
	$entries = @($path -split ';' | Where-Object { $_ -and ($_.TrimEnd('\') -ne $bin) })
	if ($entries.Count -gt 0) {
		Set-ItemProperty 'HKCU:\Environment' -Name Path -Value ($entries -join ';') -Type ExpandString
	} else {
		Remove-ItemProperty 'HKCU:\Environment' -Name Path -ErrorAction SilentlyContinue
	}
	$goroot = [Environment]::GetEnvironmentVariable('GOROOT', 'User')
	if ($goroot -and ([IO.Path]::GetFullPath($goroot).TrimEnd('\') -eq $Prefix)) {
		# Also announces the change to running programs (WM_SETTINGCHANGE).
		[Environment]::SetEnvironmentVariable('GOROOT', $null, 'User')
	} else {
		# Announce the PATH change with a no-op update.
		[Environment]::SetEnvironmentVariable('GONE_UNINSTALL', $null, 'User')
	}
	Write-Note "removed $bin from the user PATH"
}

# The script runs from inside the tree it deletes: PowerShell has read it
# already, and the working directory must not be in there.
Set-Location -LiteralPath $env:TEMP
try {
	Remove-Item -Recurse -Force -LiteralPath $Prefix
} catch {
	Stop-Uninstall "cannot remove $Prefix (is gonepls or go running from it? close VS Code): $($_.Exception.Message)"
}
Write-Note "removed $Prefix"
if (-not $NoEnv) { Write-Note 'open a new terminal for the old PATH to go away' }
