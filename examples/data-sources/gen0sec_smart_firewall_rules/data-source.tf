# Rules that only log, to review before switching them to block.
data "gen0sec_smart_firewall_rules" "logging" {
  workspace_id = var.workspace_id
  action       = "log"
}
