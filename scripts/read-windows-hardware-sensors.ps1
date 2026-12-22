[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [string] $LibraryPath,
    [Parameter(Mandatory)]
    [string] $SnapshotPath
)

$ErrorActionPreference = 'Stop'
$singleReader = [System.Threading.Mutex]::new($false, 'Local\SyncVoice.HardwareSensors')
$ownsMutex = $false
$computer = $null
$temporary = "$SnapshotPath.$PID.tmp"

function Get-SensorReadings($hardware) {
    $hardware.Update()
    foreach ($sensor in $hardware.Sensors) {
        $kind = $sensor.SensorType.ToString()
        if ($null -ne $sensor.Value -and ($kind -eq 'Fan' -or
            ($kind -eq 'Temperature' -and $sensor.Name -in @('CPU Package', 'Core (Tctl/Tdie)')))) {
            [PSCustomObject]@{
                Name       = $sensor.Name
                SensorType = $kind
                Parent     = $hardware.Identifier.ToString()
                Value      = $sensor.Value
            }
        }
    }
    foreach ($child in $hardware.SubHardware) {
        Get-SensorReadings $child
    }
}

try {
    try { $ownsMutex = $singleReader.WaitOne(0) }
    catch [System.Threading.AbandonedMutexException] { $ownsMutex = $true }
    if (-not $ownsMutex) { return }

    $SnapshotPath = [IO.Path]::GetFullPath($SnapshotPath)
    $temporary = "$SnapshotPath.$PID.tmp"
    [void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($SnapshotPath))
    $library = (Resolve-Path -LiteralPath $LibraryPath).Path
    Add-Type -LiteralPath $library
    $computer = [LibreHardwareMonitor.Hardware.Computer]::new()
    $computer.IsCpuEnabled = $true
    $computer.IsMotherboardEnabled = $true
    $computer.Open()

    while ($true) {
        $readings = @($computer.Hardware | ForEach-Object { Get-SensorReadings $_ })
        $snapshot = @{ updated = [DateTime]::UtcNow.ToString('o'); sensors = $readings }
        [IO.File]::WriteAllText($temporary, (ConvertTo-Json -Compress -Depth 4 -InputObject $snapshot))
        try {
            if ([IO.File]::Exists($SnapshotPath)) {
                [IO.File]::Replace($temporary, $SnapshotPath, [System.Management.Automation.Language.NullString]::Value)
            } else {
                [IO.File]::Move($temporary, $SnapshotPath)
            }
        } catch [IO.IOException] {
            # The previous snapshot stays readable if a consumer briefly locks it.
        }
        Start-Sleep -Seconds 5
    }
} finally {
    if ($null -ne $computer) { $computer.Close() }
    if ([IO.File]::Exists($temporary)) { [IO.File]::Delete($temporary) }
    if ($ownsMutex) { $singleReader.ReleaseMutex() }
    $singleReader.Dispose()
}
