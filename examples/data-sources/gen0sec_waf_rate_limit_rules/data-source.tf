data "gen0sec_waf_rate_limit_rules" "blocking" {
  workspace_id = var.workspace_id
  action       = "block"
}
