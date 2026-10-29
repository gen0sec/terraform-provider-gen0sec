resource "gen0sec_access_rule" "office" {
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = var.office_cidr
  action       = "allow"
  description  = "office egress"
  tags         = [gen0sec_tag.office.name]
}

resource "gen0sec_access_rule" "scanner" {
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = "203.0.113.0/24"
  action       = "block"
  description  = "scanner range"
  tags         = [gen0sec_tag.scanners.name]
}

# A contractor's range, let in until the engagement ends.
resource "gen0sec_access_rule" "contractor" {
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = "192.0.2.0/24"
  action       = "allow"
  expires_at   = "2035-01-01T00:00:00Z"
}

# Whole continents, one country rule per country.
data "gen0sec_continent" "blocked" {
  for_each = var.blocked_continents
  code     = each.value
}

resource "gen0sec_access_rule" "continent" {
  for_each = toset(flatten([for c in data.gen0sec_continent.blocked : c.countries]))

  workspace_id = var.workspace_id
  type         = "country"
  value        = each.value
  action       = "block"
  description  = "blocked continent"
}

# The blocking rules, published as their own feed for the edge firewalls.
resource "gen0sec_access_rule_list" "edge" {
  workspace_id = var.workspace_id
  name         = "Edge blocklist"
  description  = "Scanners and blocked continents"
  feed_format  = "nftables"
  feed_family  = "v4"
  rule_ids = concat(
    [gen0sec_access_rule.scanner.id],
    [for r in gen0sec_access_rule.continent : r.id],
  )
}
