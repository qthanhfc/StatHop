$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$env:PSModulePath = Join-Path $PSHOME 'Modules'
$taskName = 'StatHop DNS Restore'
$oldTaskName = 'SyncVoice DNS Restore' # Left by a version up to 1.0 that did not close properly.

function Get-ManualServers($adapter, $family) {
    $stack = if ($family -eq 'IPv6') { 'Tcpip6' } else { 'Tcpip' }
    $guid = ([Guid]$adapter.InterfaceGuid).ToString('B')
    $path = "HKLM:\SYSTEM\CurrentControlSet\Services\$stack\Parameters\Interfaces\$guid"
    if (!(Test-Path -LiteralPath $path)) { return }
    $property = Get-ItemProperty -LiteralPath $path
    if ($property.NameServer) {
        $property.NameServer -split '[,\s]+' | Where-Object { $_ }
    }
}

function Get-Loopback($family) {
    if ($family -eq 'IPv6') { '::1' } else { '127.0.0.1' }
}

function Set-FamilyServers($adapter, $family, [string[]]$servers) {
    $interface = Get-DnsClientServerAddress -InterfaceIndex $adapter.ifIndex -AddressFamily $family
    if ($servers.Count) {
        Set-DnsClientServerAddress -InputObject $interface -ServerAddresses $servers
    } else {
        Set-DnsClientServerAddress -InputObject $interface -ResetServerAddresses
    }
    $actual = @(Get-ManualServers $adapter $family)
    $effective = @((Get-DnsClientServerAddress -InterfaceIndex $adapter.ifIndex -AddressFamily $family).ServerAddresses)
    if (($actual -join ',') -ne ($servers -join ',') -or
        ($servers.Count -gt 0 -and ($effective -join ',') -ne ($servers -join ',')) -or
        (!$servers.Count -and (Get-Loopback $family) -in $effective)) {
        throw "Windows DNS configuration did not match the requested addresses"
    }
}

function Get-ActiveSettings {
    $adapters = @(Get-NetAdapter -IncludeHidden | Where-Object Status -EQ Up)
    foreach ($family in @('IPv4', 'IPv6')) {
        $default = if ($family -eq 'IPv6') { '::/0' } else { '0.0.0.0/0' }
        $routed = @(Get-NetRoute -AddressFamily $family -DestinationPrefix $default -ErrorAction SilentlyContinue)
        if (!$routed.Count) { continue }
        foreach ($entry in Get-DnsClientServerAddress -AddressFamily $family) {
            $adapter = $adapters | Where-Object ifIndex -EQ $entry.InterfaceIndex | Select-Object -First 1
            if (!$adapter -or $entry.InterfaceIndex -notin $routed.InterfaceIndex -or !$entry.ServerAddresses.Count) { continue }
            [PSCustomObject]@{
                adapter = ([Guid]$adapter.InterfaceGuid).ToString('D')
                index = $adapter.ifIndex
                family = $family
                manual = @(Get-ManualServers $adapter $family)
                effective = @($entry.ServerAddresses)
            }
        }
    }
}

function Restore-DNS($entries) {
    $success = $true
    $adapters = @(Get-NetAdapter -IncludeHidden)
    foreach ($entry in $entries) {
        $adapter = $adapters | Where-Object { ([Guid]$_.InterfaceGuid).ToString('D') -eq $entry.adapter } | Select-Object -First 1
        if (!$adapter) {
            $success = $false
            continue
        }
        try {
            $current = @(Get-ManualServers $adapter $entry.family)
            $effective = @((Get-DnsClientServerAddress -InterfaceIndex $adapter.ifIndex -AddressFamily $entry.family).ServerAddresses)
            # Another tool or the PC owner may have changed its DNS since activation.
            # Restore only an adapter that still has our exact loopback setting.
            $loopback = Get-Loopback $entry.family
            if (($current.Count -eq 1 -and $current[0] -eq $loopback) -or
                (!$current.Count -and $effective.Count -eq 1 -and $effective[0] -eq $loopback)) {
                Set-FamilyServers $adapter $entry.family $entry.manual
            }
        } catch {
            $success = $false
        }
    }
    Clear-DnsClientCache -ErrorAction SilentlyContinue
    return $success
}

function Remove-RecoveryTask {
    Unregister-ScheduledTask -TaskName $taskName -Confirm:$false
}

function Invoke-Guard {
    $mutex = [Threading.Mutex]::new($false, 'Global\StatHop.DNS.Guard')
    $locked = $false
    $registered = $false
    $code = 22
    try {
        try { $locked = $mutex.WaitOne(0) } catch [Threading.AbandonedMutexException] { $locked = $true }
        if (!$locked) { return 20 }
        if (Get-ScheduledTask -TaskName $taskName, $oldTaskName -ErrorAction SilentlyContinue) { return 21 }
        $parent = [Diagnostics.Process]::GetProcessById($processId)
        if ($parent.StartTime.ToUniversalTime().ToFileTimeUtc() -ne $processCreated) { return 22 }
        $stop = [Threading.EventWaitHandle]::OpenExisting("$eventName.Stop")
        $ready = [Threading.EventWaitHandle]::OpenExisting("$eventName.Ready")
        $flush = [Threading.EventWaitHandle]::OpenExisting("$eventName.Flush")
        if ($stop.WaitOne(0) -or $parent.HasExited) { return 22 }

        $current = @(Get-ActiveSettings)
        foreach ($entry in $plan) {
            $before = $current | Where-Object { $_.adapter -eq $entry.adapter -and $_.family -eq $entry.family } | Select-Object -First 1
            if (!$before -or ($before.manual -join ',') -ne ($entry.manual -join ',') -or
                ($before.effective -join ',') -ne ($entry.effective -join ',')) { return 22 }
        }
        # This action contains the fixed restore program and the exact snapshot.
        # It runs from WindowsPowerShell on boot, even after loss of power.
        $powerShell = Join-Path ([Environment]::SystemDirectory) 'WindowsPowerShell\v1.0\powershell.exe'
        $action = New-ScheduledTaskAction -Execute $powerShell -Argument $restoreArguments
        $trigger = New-ScheduledTaskTrigger -AtStartup
        $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable `
            -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) -ExecutionTimeLimit (New-TimeSpan -Minutes 3)
        Register-ScheduledTask -TaskName $taskName -Action $action -Trigger $trigger -Settings $settings -User 'SYSTEM' `
            -RunLevel Highest -Description 'Restore the DNS settings saved before enabling StatHop ad blocking.' | Out-Null
        $registered = $true
        $adapters = @(Get-NetAdapter -IncludeHidden)
        foreach ($entry in $plan) {
            if ($stop.WaitOne(0) -or $parent.HasExited) { throw "activation cancelled" }
            $adapter = $adapters | Where-Object { ([Guid]$_.InterfaceGuid).ToString('D') -eq $entry.adapter } | Select-Object -First 1
            Set-FamilyServers $adapter $entry.family @(Get-Loopback $entry.family)
        }
        Clear-DnsClientCache -ErrorAction SilentlyContinue
        $null = $ready.Set()
        while (!$stop.WaitOne(350) -and !$parent.HasExited) {
            if ($flush.WaitOne(0)) { Clear-DnsClientCache -ErrorAction SilentlyContinue }
        }
        $code = 0
    } catch {
        [Console]::Error.WriteLine($_.Exception.Message)
    } finally {
        if ($registered) {
            try {
                if (!(Restore-DNS $plan)) { throw "an adapter still needs DNS restoration" }
                Remove-RecoveryTask
            } catch {
                $code = 23
            }
        }
        if ($locked) { $mutex.ReleaseMutex() }
        $mutex.Dispose()
    }
    return $code
}

try {
    switch ($mode) {
        'inspect' {
            ConvertTo-Json -InputObject @(Get-ActiveSettings) -Depth 5 -Compress
        }
        'guard' { exit (Invoke-Guard) }
        'restore' {
            $mutex = [Threading.Mutex]::new($false, 'Global\StatHop.DNS.Guard')
            $locked = $false
            try {
                try { $locked = $mutex.WaitOne(0) } catch [Threading.AbandonedMutexException] { $locked = $true }
                if ($locked -and (Restore-DNS $plan)) {
                    Remove-RecoveryTask
                    exit 0
                }
                exit 23
            } finally {
                if ($locked) { $mutex.ReleaseMutex() }
                $mutex.Dispose()
            }
        }
        'recover' {
            $tasks = @(Get-ScheduledTask -TaskName $taskName, $oldTaskName -ErrorAction SilentlyContinue)
            if (!$tasks.Count) { exit 0 }
            foreach ($task in $tasks) { Start-ScheduledTask -InputObject $task }
            for ($i = 0; $i -lt 38; $i++) {
                Start-Sleep -Milliseconds 500
                if (!(Get-ScheduledTask -TaskName $taskName, $oldTaskName -ErrorAction SilentlyContinue)) { exit 0 }
            }
            exit 23
        }
    }
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 22
}
