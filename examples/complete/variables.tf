variable "workspace_id" { type = string }

variable "office_cidr" {
  type    = string
  default = "198.51.100.0/24"
}

variable "blocked_continents" {
  type    = set(string)
  default = []
}
