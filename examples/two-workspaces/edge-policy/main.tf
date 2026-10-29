terraform {
  required_providers {
    gen0sec = { source = "gen0sec/gen0sec" }
  }
}

variable "workspace_id" { type = string }

resource "gen0sec_access_rule" "block_kp" {
  workspace_id = var.workspace_id
  type         = "country"
  value        = "KP"
  action       = "block"
}

resource "gen0sec_access_rule" "allow_office" {
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = "198.51.100.0/24"
  action       = "allow"
  description  = "office egress"
}

# Whole continents, as one country rule per country (what the dashboard's
# continent rule creates too).
variable "blocked_continents" {
  type    = set(string)
  default = []
}

data "gen0sec_continent" "blocked" {
  for_each = var.blocked_continents
  code     = each.value
}

resource "gen0sec_access_rule" "block_continent" {
  for_each = toset(flatten([for c in data.gen0sec_continent.blocked : c.countries]))

  workspace_id = var.workspace_id
  type         = "country"
  value        = each.value
  action       = "block"
  description  = "blocked continent"
}

# A list of the blocking rules, published as its own feed
# (/v1/threat/feeds/edge-blocklist) for the edge firewalls.
resource "gen0sec_access_rule_list" "edge" {
  workspace_id = var.workspace_id
  name         = "Edge blocklist"
  feed_format  = "cisco"
  rule_ids = concat(
    [gen0sec_access_rule.block_kp.id],
    [for r in gen0sec_access_rule.block_continent : r.id],
  )
}
