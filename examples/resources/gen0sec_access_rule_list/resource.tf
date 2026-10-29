resource "gen0sec_access_rule" "blocked" {
  for_each     = { scanner = "203.0.113.0/24", tor = "198.51.100.0/24" }
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = each.value
  action       = "block"
  description  = each.key
}

# Published as /v1/threat/feeds/edge-blocklist for the edge firewalls.
resource "gen0sec_access_rule_list" "edge" {
  workspace_id = var.workspace_id
  name         = "Edge blocklist"
  feed_format  = "cisco"
  rule_ids     = [for r in gen0sec_access_rule.blocked : r.id]
}
