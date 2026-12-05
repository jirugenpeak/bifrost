$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[Windows.Forms.Application]::EnableVisualStyles()

$data = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($env:BIFROST_WINDOW_DATA)) | ConvertFrom-Json
$window = New-Object Windows.Forms.Form
$window.Text = $data.Title
$window.StartPosition = 'CenterScreen'
$window.FormBorderStyle = 'FixedDialog'
$window.MaximizeBox = $false
$window.MinimizeBox = $false
$window.AutoScaleMode = 'Dpi'
$window.ClientSize = [Drawing.Size]::new(370, (162 + 43 * $data.Actions.Count))
$window.Font = [Drawing.Font]::new('Segoe UI', 10)
$window.Add_Shown({ $window.Activate() })

$status = New-Object Windows.Forms.Label
$status.Text = $data.Status
$status.SetBounds(20, 16, 330, 91)
$status.AutoEllipsis = $true
$window.Controls.Add($status)

$top = 108
foreach ($action in @($data.Actions) + 'Hide') {
    $button = New-Object Windows.Forms.Button
    $button.Text = $action
    $button.Tag = $action
    $button.SetBounds(20, $top, 330, 34)
    $button.Add_Click({
        param($sender, $eventArgs)
        $window.Tag = $sender.Tag
        $window.Close()
    })
    $window.Controls.Add($button)
    $top += 43
}

try {
    $null = $window.ShowDialog()
    if ($window.Tag) { [Console]::WriteLine($window.Tag) }
} finally {
    $window.Dispose()
}
