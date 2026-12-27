#requires -Version 5.1
#requires -RunAsAdministrator
[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [string] $ReleaseZip,
    [Parameter(Mandatory)]
    [string] $UserSid
)

$ErrorActionPreference = 'Stop'
$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
if ($identity.User.Value -ne $UserSid) {
    throw 'Elevate using the same Windows account that runs StatHop.'
}
if ($PSVersionTable.PSEdition -ne 'Desktop') {
    throw 'Run this installer in Windows PowerShell.'
}

$taskName = 'StatHop Hardware Monitor'
$installPath = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) $taskName
$snapshot = Join-Path $installPath 'hardware-sensors.json'
$reader = Join-Path $installPath 'read-windows-hardware-sensors.ps1'
$library = Join-Path $installPath 'LibreHardwareMonitorLib.dll'
$oldTaskName = 'SyncVoice Hardware Monitor' # Installed by a version up to 1.0. StatHop reads it too.
$oldInstallPath = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) $oldTaskName
if ((Test-Path -LiteralPath $installPath, $oldInstallPath) -contains $true -or
    (Get-ScheduledTask -TaskName $taskName, $oldTaskName -ErrorAction SilentlyContinue)) {
    throw 'The StatHop hardware reader is already installed or its installation path is occupied.'
}

# This hash is for the official .NET Framework build of LibreHardwareMonitor 0.9.6.
$releaseHash = '086D9F1B5A99E643EDC2CFAAAC16051685B551E4C5AC0B32A57C58C0E529C001'
Add-Type -AssemblyName System.IO.Compression, System.IO.Compression.FileSystem
$stream = [IO.File]::OpenRead((Resolve-Path -LiteralPath $ReleaseZip).Path)
$created = $false
$registered = $false
try {
    if ((Get-FileHash -Algorithm SHA256 -InputStream $stream).Hash -ne $releaseHash) {
        throw 'Expected the verified LibreHardwareMonitor 0.9.6 release ZIP.'
    }
    $stream.Position = 0
    $archive = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Read, $true)
    try {
        # Keep everything the elevated task reads or writes under an admin-owned directory.
        $acl = [Security.AccessControl.DirectorySecurity]::new()
        $acl.SetSecurityDescriptorSddlForm('O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)')
        $folder = [IO.Directory]::CreateDirectory($installPath, $acl)
        $sections = [Security.AccessControl.AccessControlSections]'Access,Owner'
        if (($folder.Attributes -band [IO.FileAttributes]::ReparsePoint) -or
            $folder.GetAccessControl($sections).GetSecurityDescriptorSddlForm($sections) -ne $acl.GetSecurityDescriptorSddlForm($sections)) {
            throw 'The hardware reader directory could not be secured.'
        }
        $created = $true
        foreach ($entry in $archive.Entries) {
            if ($entry.FullName -cmatch '^[a-zA-Z0-9_.-]+\.dll$') {
                [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $installPath $entry.Name))
            }
        }
    } finally {
        $archive.Dispose()
    }
    if (-not (Test-Path -LiteralPath $library -PathType Leaf)) {
        throw 'LibreHardwareMonitorLib.dll is missing from the release ZIP.'
    }

    $source = Join-Path $PSScriptRoot 'read-windows-hardware-sensors.ps1'
    [IO.File]::WriteAllBytes($reader, [IO.File]::ReadAllBytes($source))
    $powerShell = Join-Path ([Environment]::SystemDirectory) 'WindowsPowerShell\v1.0\powershell.exe'
    $arguments = '-NoLogo -NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy RemoteSigned -File "{0}" -LibraryPath "{1}" -SnapshotPath "{2}"' -f $reader, $library, $snapshot
    $action = New-ScheduledTaskAction -Execute $powerShell -Argument $arguments -WorkingDirectory $installPath
    $trigger = New-ScheduledTaskTrigger -AtLogOn -User $identity.Name
    $principal = New-ScheduledTaskPrincipal -UserId $UserSid -LogonType Interactive -RunLevel Highest
    $settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries `
        -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew -RestartCount 3 -RestartInterval ([TimeSpan]::FromMinutes(1))
    Register-ScheduledTask -TaskName $taskName -TaskPath '\' -Action $action -Trigger $trigger -Principal $principal `
        -Settings $settings -Description 'Read local CPU temperature and fan RPM for the StatHop dashboard.' | Out-Null
    $registered = $true
    Start-ScheduledTask -TaskName $taskName -TaskPath '\'
} catch {
    if ($registered) {
        Unregister-ScheduledTask -TaskName $taskName -TaskPath '\' -Confirm:$false
    }
    if ($created -and (Resolve-Path -LiteralPath $installPath).ProviderPath -eq $installPath) {
        foreach ($file in Get-ChildItem -LiteralPath $installPath -File) {
            Remove-Item -LiteralPath $file.FullName
        }
        [IO.Directory]::Delete($installPath)
    }
    throw
} finally {
    $stream.Dispose()
}
