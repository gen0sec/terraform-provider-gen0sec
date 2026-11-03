# A list made in the dashboard.
data "gen0sec_access_rule_lists" "edge" {
  workspace_id = var.workspace_id
  name         = "Edge blocklist"
}

output "edge_feed_slug" {
  value = data.gen0sec_access_rule_lists.edge.lists[0].slug
}
