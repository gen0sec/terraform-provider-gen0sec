# Gen0Sec's hosted service: only an API key.
provider "gen0sec" {
  api_key = var.gen0sec_api_key # or GEN0SEC_API_KEY
}

# A self-hosted install: its URL, and its CA if the certificate is private.
provider "gen0sec" {
  alias          = "self_hosted"
  endpoint       = "https://gen0sec.example.com" # or GEN0SEC_ENDPOINT
  api_key        = var.self_hosted_api_key
  ca_certificate = file("internal-ca.pem") # or GEN0SEC_CA_CERTIFICATE
}
