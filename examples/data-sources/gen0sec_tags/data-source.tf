data "gen0sec_tags" "all" {
  workspace_id = var.workspace_id
}

output "tag_colors" {
  value = { for t in data.gen0sec_tags.all.tags : t.name => t.color }
}
