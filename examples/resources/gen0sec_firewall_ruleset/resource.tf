# SSH only from the office, everything else to port 22 dropped. The allow and
# the drop it protects are written as one change: the agent never runs the
# drop without the allow, so a change cannot lock the office out.
resource "gen0sec_firewall_ruleset" "ssh" {
  workspace_id = var.workspace_id
  name         = "ssh"

  rules = [
    {
      direction         = "ingress"
      ip_version        = 4
      protocol          = "tcp"
      source            = "198.51.100.0/24"
      destination_ports = "22"
      action            = "allow"
      priority          = 10
    },
    {
      direction         = "ingress"
      ip_version        = 4
      protocol          = "tcp"
      destination_ports = "22"
      conn_state        = "new"
      action            = "drop"
      priority          = 11
    },
  ]
}
