[CmdletBinding(SupportsShouldProcess, ConfirmImpact = 'High')]
param([switch]$Discovery)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$exe = Join-Path $root 'Bifrost.exe'
if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) {
    $exe = Join-Path $root 'bin\bifrost.exe'
}
if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) {
    throw 'Build bin\bifrost.exe before installing the firewall rules.'
}

$rules = @(
    @{ Name = 'Bifrost-TCP-47474-Private-LAN'; Protocol = 'TCP'; Port = 47474 }
)
if ($Discovery) {
    $rules += @{ Name = 'Bifrost-mDNS-Private-LAN'; Protocol = 'UDP'; Port = 5353 }
}

foreach ($rule in $rules) {
    $description = "Bifrost $($rule.Protocol) $($rule.Port) from LocalSubnet on Private networks"
    if (-not $PSCmdlet.ShouldProcess($exe, "Install or update inbound rule: $description")) {
        continue
    }

    $settings = @{
        Name = $rule.Name
        DisplayName = $description
        PolicyStore = 'PersistentStore'
        Direction = 'Inbound'
        Action = 'Allow'
        Enabled = 'True'
        Profile = 'Private'
        Program = $exe
        Protocol = $rule.Protocol
        LocalPort = $rule.Port
        LocalAddress = 'Any'
        RemoteAddress = 'LocalSubnet'
        EdgeTraversalPolicy = 'Block'
    }

    try {
        $existing = Get-NetFirewallRule -Name $rule.Name -PolicyStore PersistentStore
    } catch {
        if ($_.CategoryInfo.Category -ne 'ObjectNotFound') { throw }
        $existing = $null
    }

    if ($existing) {
        Set-NetFirewallRule @settings -Confirm:$false
    } else {
        New-NetFirewallRule @settings -Confirm:$false | Out-Null
    }
    Write-Output "Configured $($rule.Name)"
}
