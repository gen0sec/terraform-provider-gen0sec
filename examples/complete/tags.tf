# Rules below refer to these tags rather than repeating their names, so the
# tags exist first and a rename here carries to every rule. A tag the workspace
# already has (made in the dashboard, or by a rule's tags) is imported first:
#   terraform import gen0sec_tag.scanners <workspace_id>/<tag id>
resource "gen0sec_tag" "office" {
  workspace_id = var.workspace_id
  name         = "office"
  color        = "#22c55e"
  description  = "Traffic from the office, always let in"
}

resource "gen0sec_tag" "scanners" {
  workspace_id = var.workspace_id
  name         = "scanners"
  color        = "#ef4444"
  description  = "Known scanner ranges"
}

resource "gen0sec_tag" "app" {
  workspace_id = var.workspace_id
  name         = "app"
  color        = "#3b82f6"
  description  = "Protects the web app"
}
