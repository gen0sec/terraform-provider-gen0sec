# One policy module applied to two workspaces, each through its own
# workspace-bound API key. The provider holds only the connection; every
# resource names its workspace.

terraform {
  required_providers {
    gen0sec = { source = "gen0sec/gen0sec" }
  }
}

variable "endpoint" {
  type    = string
  default = null # Gen0Sec's hosted service; set it for a self-hosted install
}
variable "prod_api_key" {
  type      = string
  sensitive = true
}
variable "prod_workspace_id" { type = string }
variable "staging_api_key" {
  type      = string
  sensitive = true
}
variable "staging_workspace_id" { type = string }

provider "gen0sec" {
  endpoint = var.endpoint
  api_key  = var.prod_api_key
}

provider "gen0sec" {
  alias    = "staging"
  endpoint = var.endpoint
  api_key  = var.staging_api_key
}

module "prod" {
  source             = "./edge-policy"
  workspace_id       = var.prod_workspace_id
  blocked_continents = ["OC"]
}

module "staging" {
  source       = "./edge-policy"
  workspace_id = var.staging_workspace_id
  providers    = { gen0sec = gen0sec.staging }
}
