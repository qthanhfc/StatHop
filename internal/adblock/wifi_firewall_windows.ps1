$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$env:PSModulePath = Join-Path $PSHOME 'Modules'
# A version up to 1.0 may have left the last two.
$ruleNames = @('StatHop.WiFiDNS.UDP', 'StatHop.WiFiDNS.TCP', 'SyncVoice.WiFiDNS.UDP', 'SyncVoice.WiFiDNS.TCP')

function Get-ShareInterface {
    Get-NetIPAddress -InterfaceIndex $ifIndex -AddressFamily IPv4 -IPAddress $localAddress `
        -PrefixLength $prefixBits -AddressState Preferred -ErrorAction SilentlyContinue | Select-Object -First 1
}

function Get-PrivateProfile {
    Get-NetConnectionProfile -InterfaceIndex $ifIndex -NetworkCategory Private -ErrorAction SilentlyContinue |
        Select-Object -First 1
}

function Remove-ShareRules {
    foreach ($name in $ruleNames) {
        $rule = Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue
        if ($rule) { Remove-NetFirewallRule -InputObject $rule }
    }
}

function Invoke-WiFiGuard {
    $mutex = [Threading.Mutex]::new($false, 'Global\StatHop.WiFiDNS.Guard')
    $locked = $false
    $manageRules = $false
    $code = 31
    try {
        try { $locked = $mutex.WaitOne(0) } catch [Threading.AbandonedMutexException] { $locked = $true }
        if (!$locked) { return 20 }
        $parent = [Diagnostics.Process]::GetProcessById($processId)
        if ($parent.StartTime.ToUniversalTime().ToFileTimeUtc() -ne $processCreated) { return 31 }
        $stop = [Threading.EventWaitHandle]::OpenExisting("$eventName.Stop")
        $ready = [Threading.EventWaitHandle]::OpenExisting("$eventName.Ready")
        if ($stop.WaitOne(0) -or $parent.HasExited) { return 31 }
        $adapter = Get-ShareInterface
        $profile = Get-PrivateProfile
        if (!$adapter -or !$profile) { return 30 }

        $program = $parent.MainModule.FileName
        $manageRules = $true
        Remove-ShareRules
        $scope = @{
            Direction = 'Inbound'
            Action = 'Allow'
            Profile = 'Private'
            Program = $program
            InterfaceAlias = [System.Management.Automation.WildcardPattern]::Escape($adapter.InterfaceAlias)
            LocalAddress = $localAddress
            RemoteAddress = $network
            LocalPort = 53
            EdgeTraversalPolicy = 'Block'
        }
        foreach ($protocol in @('UDP', 'TCP')) {
            if ($stop.WaitOne(0) -or $parent.HasExited) { throw 'Wi-Fi DNS activation cancelled' }
            $name = "StatHop.WiFiDNS.$protocol"
            New-NetFirewallRule @scope -Name $name -DisplayName "StatHop Wi-Fi DNS ($protocol)" -Protocol $protocol | Out-Null
        }

        $null = $ready.Set()
        while (!$stop.WaitOne(3000) -and !$parent.HasExited) {
            $current = Get-PrivateProfile
            if (!$current -or $current.Name -cne $profile.Name -or !(Get-ShareInterface)) { break }
        }
        $code = 0
    } catch {
        [Console]::Error.WriteLine($_.Exception.Message)
    } finally {
        if ($manageRules) {
            try { Remove-ShareRules } catch { $code = 32 }
        }
        if ($locked) { $mutex.ReleaseMutex() }
        $mutex.Dispose()
    }
    return $code
}

exit (Invoke-WiFiGuard)
