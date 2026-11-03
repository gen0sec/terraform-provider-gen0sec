# Detect reconnaissance, and block it rather than only alerting.
data "gen0sec_managed_ids_rules" "recon" {
  workspace_id = var.workspace_id
  threat_class = "recon"
}

resource "gen0sec_managed_ids_rule" "recon" {
  workspace_id    = var.workspace_id
  managed_rule_id = data.gen0sec_managed_ids_rules.recon.ids[0]
  tier_override   = "block"
}
