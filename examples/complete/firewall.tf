# Smart firewall: connection-level rules, written as expressions.
resource "gen0sec_smart_firewall_rule" "ssh" {
  workspace_id = var.workspace_id
  name         = "SSH from outside the office"
  expression   = "tcp.dst_port == 22 and not ip.src in {${var.office_cidr}}"
  action       = "block"
}

# Firewall: plain L3/L4 rules on the agent. Rules with the same name are one
# ruleset, applied in priority order: the office's SSH first, then the rest.
resource "gen0sec_firewall_rule" "ssh_office" {
  workspace_id      = var.workspace_id
  name              = "ssh"
  direction         = "ingress"
  ip_version        = 4
  protocol          = "tcp"
  source            = var.office_cidr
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
