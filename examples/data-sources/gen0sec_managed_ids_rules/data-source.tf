data "gen0sec_managed_ids_rules" "all" {
  workspace_id = var.workspace_id
}

output "ids_tiers" {
  value = { for c in data.gen0sec_managed_ids_rules.all.rules : c.threat_class => c.tier }
}
