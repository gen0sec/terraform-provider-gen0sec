# Agents not on the current version.
data "gen0sec_agents" "all" {
  workspace_id = var.workspace_id
}

output "outdated_agents" {
  value = [for a in data.gen0sec_agents.all.agents : a.hostname if a.version != "1.4.0"]
}
