# One workspace's whole policy: every resource the provider has, for a web
# app behind Gen0Sec agents with an office that is always let in.
#
#   export GEN0SEC_API_KEY=...          # a key with write access to the workspace
#   export GEN0SEC_ENDPOINT=https://... # self-hosted only
#   terraform apply -var workspace_id=...

terraform {
  required_providers {
    gen0sec = { source = "gen0sec/gen0sec" }
  }
}

provider "gen0sec" {}
