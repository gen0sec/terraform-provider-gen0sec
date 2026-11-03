# Five login attempts a minute per client; over that, blocked for ten minutes.
resource "gen0sec_waf_rate_limit_rule" "login" {
  workspace_id = var.workspace_id
  name         = "Login brute force"
  expression   = "http.request.path eq \"/login\" and http.request.method eq \"POST\""
  requests     = 5
  period       = 60
  duration     = 600
  action       = "block"
}
