data "gen0sec_continent" "europe" {
  code = "EU"
}

resource "gen0sec_access_rule" "block_europe" {
  for_each     = toset(data.gen0sec_continent.europe.countries)
  workspace_id = var.workspace_id
  type         = "country"
  value        = each.value
  action       = "block"
}
