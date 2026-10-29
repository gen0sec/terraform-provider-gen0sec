# Managed rules are Gen0Sec's catalogue; these resources only turn them on or
# off (and tune them) in the workspace. Destroying one returns the rule to its
# default.

# Every managed WAF and smart firewall rule on.
data "gen0sec_managed_waf_rules" "all" {
  workspace_id = var.workspace_id
}

resource "gen0sec_managed_waf_rule" "all" {
  for_each        = toset(data.gen0sec_managed_waf_rules.all.ids)
  workspace_id    = var.workspace_id
  managed_rule_id = each.value
}

data "gen0sec_managed_smart_firewall_rules" "all" {
  workspace_id = var.workspace_id
}

resource "gen0sec_managed_smart_firewall_rule" "all" {
  for_each        = toset(data.gen0sec_managed_smart_firewall_rules.all.ids)
  workspace_id    = var.workspace_id
  managed_rule_id = each.value
}

# IDS: detect reconnaissance and block it, rather than only alerting.
data "gen0sec_managed_ids_rules" "recon" {
  workspace_id = var.workspace_id
  threat_class = "recon"
}

resource "gen0sec_managed_ids_rule" "recon" {
  workspace_id    = var.workspace_id
  managed_rule_id = data.gen0sec_managed_ids_rules.recon.ids[0]
  tier_override   = "block"
}

# Fleet bans: an address banned by enough agents is banned on all of them.
# WAF bans are promoted once four agents agree, rather than the default.
data "gen0sec_managed_fleet_ban_sources" "waf" {
  workspace_id = var.workspace_id
  source       = "waf"
}

resource "gen0sec_managed_fleet_ban_source" "waf" {
  workspace_id        = var.workspace_id
  managed_source_id   = data.gen0sec_managed_fleet_ban_sources.waf.ids[0]
  min_agents_override = 4
}

# IDS bans are promoted once two agents agree, whatever the platform default.
resource "gen0sec_fleet_ban_policy" "ids" {
  workspace_id = var.workspace_id
  source       = "ids"
  eligible     = true
  min_agents   = 2
}
