resource "gen0sec_waf_rule" "wp_admin" {
  workspace_id = var.workspace_id
  name         = "Block wp-admin"
  expression   = "http.request.path contains \"/wp-admin\""
  action       = "block"
  tags         = ["wordpress"]
}

# Runs before the managed rules (order 100).
resource "gen0sec_waf_rule" "office" {
  workspace_id = var.workspace_id
  name         = "Office"
  description  = "Never challenge the office"
  expression   = "ip.src in {198.51.100.0/24}"
  action       = "allow"
  order        = 0
}
