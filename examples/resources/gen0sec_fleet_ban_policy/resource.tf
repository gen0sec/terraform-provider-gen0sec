# Promote IDS bans once two agents agree, whatever the platform default.
resource "gen0sec_fleet_ban_policy" "ids" {
  workspace_id = var.workspace_id
  source       = "ids"
  eligible     = true
  min_agents   = 2
}
