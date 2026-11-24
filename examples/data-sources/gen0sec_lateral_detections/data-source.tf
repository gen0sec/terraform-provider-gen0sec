# Lateral-movement detections that still wait for a decision.
data "gen0sec_lateral_detections" "open" {
  workspace_id = var.workspace_id
  status       = "open"
}

output "open_detection_ids" {
  value = data.gen0sec_lateral_detections.open.ids
}
