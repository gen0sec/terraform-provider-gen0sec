# Bans from the WAF are promoted to the fleet only once four agents agree.
data "gen0sec_managed_fleet_ban_sources" "waf" {
  workspace_id = var.workspace_id
  source       = "waf"
}

resource "gen0sec_managed_fleet_ban_source" "waf" {
  workspace_id        = var.workspace_id
  managed_source_id   = data.gen0sec_managed_fleet_ban_sources.waf.ids[0]
  min_agents_override = 4
}
