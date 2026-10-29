data "gen0sec_agents" "offline" {
  workspace_id = var.workspace_id
  online       = false
}

output "offline_agents" {
  value = data.gen0sec_agents.offline.agents[*].hostname
}
