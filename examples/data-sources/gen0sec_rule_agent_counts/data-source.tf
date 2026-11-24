# How many agents load each access rule, and which segment tags the rule carries.
data "gen0sec_rule_agent_counts" "access" {
  workspace_id = var.workspace_id
  kind         = "access_rule"
}

output "rules_loaded_by_no_agent" {
  value = [for c in data.gen0sec_rule_agent_counts.access.counts : c.name if c.applies_to_agents == 0]
}
