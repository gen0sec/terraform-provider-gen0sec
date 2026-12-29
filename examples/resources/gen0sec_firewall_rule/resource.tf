# SSH only from the office; everything else to port 22 is dropped. Both rules
# are one ruleset on the agent (same name), the allow first.
#
# Separate resources reach the agent one at a time, so it can run the drop
# before the allow exists. For rules that protect each other, use
# gen0sec_firewall_ruleset, which writes them as one change.
resource "gen0sec_firewall_rule" "ssh_office" {
  workspace_id      = var.workspace_id
  name              = "ssh"
  direction         = "ingress"
  ip_version        = 4
  protocol          = "tcp"
  source            = "198.51.100.0/24"
  destination_ports = "22"
  action            = "allow"
  priority          = 10
}

resource "gen0sec_firewall_rule" "ssh_rest" {
  workspace_id      = var.workspace_id
  name              = "ssh"
  direction         = "ingress"
  ip_version        = 4
  protocol          = "tcp"
  destination_ports = "22"
  conn_state        = "new"
  action            = "drop"
  priority          = 11
}

# Replies to the agent's own connections back in, above an ingress deny-all.
# A rule needs a source, a destination or a conn_state to match on.
resource "gen0sec_firewall_rule" "replies" {
  workspace_id = var.workspace_id
  name         = "replies"
  direction    = "ingress"
  ip_version   = 4
  conn_state   = "established,related"
  action       = "allow"
  priority     = 1
}
