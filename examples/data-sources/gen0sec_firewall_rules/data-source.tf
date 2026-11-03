# Every rule of the "ssh" ruleset.
data "gen0sec_firewall_rules" "ssh" {
  workspace_id = var.workspace_id
  name         = "ssh"
}
