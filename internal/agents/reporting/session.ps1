# lazygitgo-session: notes which conversation runs in a terminal of lazygitGo, so
# that it can be continued after a restart, and what the agent is doing where it
# says so. Does nothing anywhere else.
# lazygitGo wrote this file and replaces it; remove it in its settings.
param([string]$Agent, [string]$State)
$ErrorActionPreference = 'SilentlyContinue'
if ($env:LAZYGITGO_PANE_ID -and (Test-Path -LiteralPath "$env:LAZYGITGO_AGENT_REPORTS" -PathType Container)) {
    try {
        $utf8 = New-Object System.Text.UTF8Encoding $false
        $reader = New-Object System.IO.StreamReader ([Console]::OpenStandardInput()), $utf8
        $report = [System.IO.Path]::Combine($env:LAZYGITGO_AGENT_REPORTS, "$env:LAZYGITGO_PANE_ID.$Agent")
        if ($State) { [System.IO.File]::WriteAllText("$report.state", "{`"state`":`"$State`"}", $utf8) }
        $found = [regex]::Matches($reader.ReadToEnd(), '"(session_?[iI]d|conversation_?[iI]d|agent_id)"\s*:\s*"[^"\\]*"')
        if ($found.Count -gt 0) {
            [System.IO.File]::WriteAllText($report, (($found | ForEach-Object { $_.Value }) -join "`n"), $utf8)
        }
    } catch { }
}
if ($Agent -eq 'cursor' -or $Agent -eq 'agy') { '{}' }
exit 0
