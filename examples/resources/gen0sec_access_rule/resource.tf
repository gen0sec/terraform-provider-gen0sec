resource "gen0sec_access_rule" "scanner" {
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = "203.0.113.0/24"
  action       = "block"
  description  = "scanner range"
  tags         = ["scanners", "edge"]
}

resource "gen0sec_access_rule" "office" {
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = "198.51.100.0/24"
  action       = "allow"
  expires_at   = "2027-01-01T00:00:00Z"
}

# Every country of a continent, one rule each.
data "gen0sec_continent" "oceania" {
  code = "OC"
}

resource "gen0sec_access_rule" "oceania" {
  for_each     = toset(data.gen0sec_continent.oceania.countries)
  workspace_id = var.workspace_id
  type         = "country"
  value        = each.value
  action       = "block"
}
