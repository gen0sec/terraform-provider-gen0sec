resource "gen0sec_smart_firewall_rule" "ssh" {
  workspace_id = var.workspace_id
  name         = "SSH from outside the office"
  expression   = "tcp.dst_port == 22 and not ip.src in {198.51.100.0/24}"
  action       = "block"
  tags         = ["ssh"]
}
