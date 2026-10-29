# Runs before the managed rules (order 100), so the office is never challenged.
resource "gen0sec_waf_rule" "office" {
  workspace_id = var.workspace_id
  name         = "Office"
  expression   = "ip.src in {${var.office_cidr}}"
  action       = "allow"
  order        = 0
  tags         = [gen0sec_tag.office.name]
}

resource "gen0sec_waf_rule" "wp_admin" {
  workspace_id = var.workspace_id
  name         = "Block wp-admin"
  description  = "Not a WordPress site; anyone asking is probing"
  expression   = "http.request.path contains \"/wp-admin\""
  action       = "block"
  tags         = [gen0sec_tag.app.name, gen0sec_tag.scanners.name]
}

# Five login attempts a minute per client; over that, blocked for ten minutes.
resource "gen0sec_waf_rate_limit_rule" "login" {
  workspace_id = var.workspace_id
  name         = "Login brute force"
  expression   = "http.request.path eq \"/login\" and http.request.method eq \"POST\""
  requests     = 5
  period       = 60
  duration     = 600
  action       = "block"
  tags         = [gen0sec_tag.app.name]
}
