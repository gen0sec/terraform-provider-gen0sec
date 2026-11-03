resource "gen0sec_tag" "scanners" {
  workspace_id = var.workspace_id
  name         = "scanners"
  color        = "#ef4444"
  description  = "Known scanner ranges"
}

# Referring to the tag, rather than writing its name, orders the apply and
# carries a rename to the rule.
resource "gen0sec_access_rule" "scanner" {
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = "203.0.113.0/24"
  action       = "block"
  tags         = [gen0sec_tag.scanners.name]
}
