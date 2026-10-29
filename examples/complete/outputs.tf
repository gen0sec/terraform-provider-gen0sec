data "gen0sec_agents" "offline" {
  workspace_id = var.workspace_id
  online       = false
}

output "offline_agents" {
  value = data.gen0sec_agents.offline.agents[*].hostname
}

output "edge_feed_slug" {
  value = gen0sec_access_rule_list.edge.slug
}
