# Gen0Sec Terraform Provider

The [Gen0Sec Terraform provider](https://registry.terraform.io/providers/gen0sec/gen0sec/latest/docs) provides access to
the Gen0Sec management API from Terraform and OpenTofu: access rules and lists, WAF and smart firewall rules,
firewall rules, managed rules, fleet-ban policies, tags and agents.

## Requirements

This provider requires Terraform CLI 1.0 or later, or OpenTofu 1.6 or later. You can
[install Terraform](https://developer.hashicorp.com/terraform/install) or
[install OpenTofu](https://opentofu.org/docs/intro/install/) for your system.

## Usage

Add the following to your `main.tf` file:

```hcl
# Declare the provider and version
terraform {
  required_providers {
    gen0sec = {
      source  = "gen0sec/gen0sec"
      version = "~> 0.1"
    }
  }
}

# Initialize the provider
provider "gen0sec" {
  # An API key from the Gen0Sec dashboard, with the permissions listed below.
  api_key = var.gen0sec_api_key # or set GEN0SEC_API_KEY env variable
}

# Configure a resource
resource "gen0sec_access_rule" "block_scanner" {
  workspace_id = "1c9e4b7a-3f2d-4e8a-9b6c-5d0f2a7e8c31"
  type         = "ipv4"
  value        = "203.0.113.0/24"
  action       = "block"
  description  = "Scanner range"
}
```

Initialize your project by running `terraform init` (or `tofu init`) in the directory.

Additional examples can be found in the [./examples](./examples) folder within this repository:
[`examples/complete`](./examples/complete) uses every resource in one workspace's configuration, and
[`examples/two-workspaces`](./examples/two-workspaces) applies one policy to several workspaces. You can refer to the
full documentation on [the Terraform Registry](https://registry.terraform.io/providers/gen0sec/gen0sec/latest/docs).

### Provider Options

When you initialize the provider, the following options are supported. It is recommended to use environment variables
for sensitive values like API keys. If an environment variable is provided, then the option does not need to be set in
the terraform source.

| Property       | Environment variable     | Required | Default value             |
| -------------- | ------------------------ | -------- | ------------------------- |
| api_key        | `GEN0SEC_API_KEY`        | true     | —                         |
| endpoint       | `GEN0SEC_ENDPOINT`       | false    | `https://api.gen0sec.com` |
| ca_certificate | `GEN0SEC_CA_CERTIFICATE` | false    | —                         |

The provider holds only the connection: the organization is the API key's, and every workspace-level resource names its
`workspace_id`.

For a self-hosted install, set `endpoint` to the install's API host (the one its agents use). If its certificate comes
from a private CA, pass that CA's PEM as `ca_certificate`; it is trusted in addition to the system roots. Proxies are
taken from `HTTPS_PROXY` / `NO_PROXY`.

### API key permissions

The API key needs, for each resource type it manages, `read` to plan and `write` and `delete` to apply. Data sources
need `read`.

| Resources and data sources | Permissions |
|---|---|
| `gen0sec_access_rule`, `gen0sec_access_rule_list`, `gen0sec_continent` | `access_rules:read` / `:write` / `:delete` |
| `gen0sec_waf_rule`, `gen0sec_waf_rate_limit_rule`, `gen0sec_managed_waf_rule` | `waf:read` / `:write` / `:delete` |
| `gen0sec_smart_firewall_rule`, `gen0sec_managed_smart_firewall_rule`, `gen0sec_lateral_detections` | `smart_firewall_rules:read` / `:write` / `:delete` |
| `gen0sec_firewall_rule` | `firewall_rules:read` / `:write` / `:delete` |
| `gen0sec_managed_ids_rule` | `ids_rules:read` / `:write` / `:delete` |
| `gen0sec_managed_fleet_ban_source`, `gen0sec_fleet_ban_policy` | `fleet_ban_policies:read` / `:write` / `:delete` |
| `gen0sec_agents`, `gen0sec_rule_agent_counts` | `agents:read` |
| `gen0sec_tag` | `tags:read` / `:write` / `:delete` |

A rule's `tags` need only the rule's own `write`, including for tags they create.

## Semantic versioning

This provider follows [SemVer](https://semver.org/spec/v2.0.0.html) conventions. While it is at `0.x`, a minor version
may include backwards-incompatible changes; they are listed in [CHANGELOG.md](./CHANGELOG.md).

We take backwards-compatibility seriously and work hard to ensure you can rely on a smooth upgrade experience.

We are keen for your feedback; please open an [issue](https://github.com/gen0sec/terraform-provider-gen0sec/issues)
with questions, bugs, or suggestions.

## Maintenance

This provider is actively maintained internally at Gen0Sec, and its resource schemas are kept in sync with the
Gen0Sec API, so **we are not accepting pull requests from the community.** Please open an
[issue](https://github.com/gen0sec/terraform-provider-gen0sec/issues) rather than a pull request. For urgent issues,
please contact Gen0Sec support.

## Contributing

**We are not accepting pull requests.** If you have a bug or feature request, please open an
[issue](https://github.com/gen0sec/terraform-provider-gen0sec/issues).

That said, if you have a fix that is known to work, a pull request can still be helpful as a reference implementation
for the team, even though it will not be merged directly. Please open an issue alongside it so we can track the change.

See [the contributing documentation](./CONTRIBUTING.md) for more details.

## License

Mozilla Public License 2.0, see [LICENSE](LICENSE).
