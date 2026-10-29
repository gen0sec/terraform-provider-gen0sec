# terraform-provider-gen0sec

Terraform / OpenTofu provider for the Gen0Sec management API.

```hcl
provider "gen0sec" {
  api_key = var.gen0sec_api_key   # or GEN0SEC_API_KEY
}

resource "gen0sec_access_rule" "block_scanner" {
  workspace_id = "4f2a..."
  type         = "ipv4"
  value        = "203.0.113.0/24"
  action       = "block"
  description  = "scanner range"
}
```

The provider talks to Gen0Sec's hosted service (`https://api.gen0sec.com`)
unless you set `endpoint`; see below for self-hosted installs. It holds only
the connection: the organization is the API key's, and every workspace-level
resource names its `workspace_id` (changing it replaces the resource). To apply the same policy to several workspaces, use a
module per workspace; see `examples/two-workspaces`.
`examples/complete` uses every resource in one workspace's configuration.

## API key permissions

The API key needs, for each resource type it manages, `read` to plan and
`write` and `delete` to apply. Data sources need `read`.

| Resources and data sources | Permissions |
|---|---|
| `gen0sec_access_rule`, `gen0sec_access_rule_list`, `gen0sec_continent` | `access_rules:read` / `:write` / `:delete` |
| `gen0sec_waf_rule`, `gen0sec_waf_rate_limit_rule`, `gen0sec_managed_waf_rule` | `waf:read` / `:write` / `:delete` |
| `gen0sec_smart_firewall_rule`, `gen0sec_managed_smart_firewall_rule` | `smart_firewall_rules:read` / `:write` / `:delete` |
| `gen0sec_firewall_rule` | `firewall_rules:read` / `:write` / `:delete` |
| `gen0sec_managed_ids_rule` | `ids_rules:read` / `:write` / `:delete` |
| `gen0sec_managed_fleet_ban_source`, `gen0sec_fleet_ban_policy` | `fleet_bans:read` / `:write` (`:write` also deletes) |
| `gen0sec_agents` | `agents:read` |
| `gen0sec_tag` | `tags:read` / `:write` / `:delete` |

A rule's `tags` need only the rule's own `write`, including for tags they
create.

## Tags

`tags` takes tag names, as the dashboard shows them. A name that no tag has
yet is created as a workspace tag; an existing workspace or managed tag is
reused. Order does not matter, and leaving `tags` out removes every tag from
the rule (the tags themselves stay).

```hcl
resource "gen0sec_access_rule" "scanner" {
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = "203.0.113.0/24"
  action       = "block"
  tags         = ["scanners", "edge"]
}
```

`gen0sec_tag` manages a tag itself: its color, description, or a rename.
Refer to it from rules (`tags = [gen0sec_tag.scanners.name]`) so a rename
reaches them in the same apply. Destroying a tag archives it, as the
dashboard does; the API key needs the `tags` permissions.

## Finding rules

`gen0sec_access_rules` lists a workspace's rules, filtered by any of `type`,
`value`, `action`, `status` and `tags` (rules with all of them). It returns the
full rules in `rules` and their IDs in `ids`, including rules made in the
dashboard or by signal integrations.

```hcl
data "gen0sec_access_rules" "scanners" {
  workspace_id = var.workspace_id
  action       = "block"
  tags         = ["scanners"]
}

resource "gen0sec_access_rule_list" "scanners" {
  workspace_id = var.workspace_id
  name         = "Scanners"
  rule_ids     = data.gen0sec_access_rules.scanners.ids
}
```

## Lists

An access rule list groups rules and publishes them as their own threat feed
(`/v1/threat/feeds/<slug>`), so each firewall can pull its own subset. Lists
don't change what is enforced. `rule_ids` is the list's full membership:
rules added to it in the dashboard show up as a change and are removed on the
next apply.

```hcl
resource "gen0sec_access_rule" "blocked" {
  for_each     = { scanner = "203.0.113.0/24", tor = "198.51.100.0/24" }
  workspace_id = var.workspace_id
  type         = "ipv4"
  value        = each.value
  action       = "block"
  description  = each.key
}

resource "gen0sec_access_rule_list" "edge" {
  workspace_id = var.workspace_id
  name         = "Edge blocklist"   # slug: edge-blocklist, unless you set slug
  feed_format  = "cisco"            # plain (default), cisco, checkpoint, nftables
  rule_ids     = [for r in gen0sec_access_rule.blocked : r.id]
}
```

Leave `slug` out and it is derived from the name on create and then kept,
so renaming a list doesn't move its feed URL.

`gen0sec_access_rule_lists` does the same for lists, filtered by `name`,
`slug`, `feed_format`, `feed_family`, `feed_action` and `rule_ids` (lists
containing all of those rules). Use it to reference a list made in the
dashboard:

```hcl
data "gen0sec_access_rule_lists" "edge" {
  workspace_id = var.workspace_id
  name         = "Edge blocklist"
}

# data.gen0sec_access_rule_lists.edge.lists[0].slug, .ids[0], ...
```

## Continents

A continent rule is one country rule per country, as in the dashboard.
`gen0sec_continent` lists the countries (`AF`, `AN`, `AS`, `EU`, `NA`, `OC`,
`SA`); it needs a plan with continent access rules. The list comes from the
GeoIP data Gen0Sec classifies traffic with, so when it gains a country, the
next plan adds a rule for it.

```hcl
data "gen0sec_continent" "europe" {
  code = "EU"
}

resource "gen0sec_access_rule" "block_europe" {
  for_each     = toset(data.gen0sec_continent.europe.countries)
  workspace_id = var.workspace_id
  type         = "country"
  value        = each.value
  action       = "block"
}
```

## WAF rules

`gen0sec_waf_rule` matches HTTP requests with a Wirefilter expression;
`gen0sec_waf_rate_limit_rule` counts the requests an expression matches per
client and applies the action to a client over the limit (`requests` per
`period` seconds, for `duration` seconds). Expressions are checked when you
apply: an invalid one fails with the parser's message and nothing is
created.

```hcl
resource "gen0sec_waf_rule" "wp_admin" {
  workspace_id = var.workspace_id
  name         = "Block wp-admin"
  expression   = "http.request.path contains \"/wp-admin\""
  action       = "block"
}

resource "gen0sec_waf_rate_limit_rule" "login" {
  workspace_id = var.workspace_id
  name         = "Login brute force"
  expression   = "http.request.path eq \"/login\""
  requests     = 5
  period       = 60
  duration     = 600
  action       = "block"
}
```

Rules run in `order`, lowest first; the managed rules you switched on run at
100. Leave `order` out and a new rule goes after your others, and keeps
whatever place it is moved to in the dashboard. Set it, and Terraform keeps
it there. `enabled = false` keeps a rule without applying it.
`gen0sec_waf_rules` and `gen0sec_waf_rate_limit_rules` list them, filtered by
`name`, `action`, `enabled` and `tags`.

## Smart firewall rules

`gen0sec_smart_firewall_rule` is the same idea for connections rather than
HTTP requests: a Wirefilter expression over addresses, ports, protocols and
TLS fingerprints, and an action (`block`, `allow` or `log`) the agent takes.
It has `order`, `enabled`, `expires_at` and `tags` like WAF rules, and
`gen0sec_smart_firewall_rules` lists them.

```hcl
resource "gen0sec_smart_firewall_rule" "ssh" {
  workspace_id = var.workspace_id
  name         = "SSH from outside the office"
  expression   = "tcp.dst_port == 22 and not ip.src in {198.51.100.0/24}"
  action       = "block"
}
```

## Firewall rules

`gen0sec_firewall_rule` is the agent's L3/L4 packet filter: `direction`,
`ip_version`, `protocol`, `source` / `destination` (an address or CIDR
network), `source_ports` / `destination_ports` (`22` or `1024-65535`), an
optional `tcp_flags` test, an optional `conn_state` (connection states such as
`new` or `established,related`), and `allow`, `block`, `drop` or `reject`.
Leave a match out to match anything, but a rule needs at least a `source`, a
`destination` or a `conn_state`. Rules with the same `name` form one ruleset
on the agent, evaluated in `priority` order.

```hcl
resource "gen0sec_firewall_rule" "ssh_office" {
  workspace_id      = var.workspace_id
  name              = "ssh"
  direction         = "ingress"
  ip_version        = 4
  protocol          = "tcp"
  source            = "198.51.100.0/24"
  destination_ports = "22"
  action            = "allow"
}
```

Addresses and flags are written in canonical form (`203.0.113.0/24`, not
`203.0.113.7/24`; `syn & ack`, not `SYN&ACK`); anything else fails with the
form to use, so what you write is exactly what is stored.

## Managed rules

Gen0Sec maintains catalogues of managed rules: WAF rules, smart firewall
rules, IDS threat classes and fleet-ban sources. A setting resource switches
one on or off in a workspace (and for IDS sets `tier_override`, for fleet-ban
sources `min_agents_override`). Find the catalogue entry with the matching
data source, which lists every entry with its state in the workspace:

```hcl
data "gen0sec_managed_waf_rules" "all" {
  workspace_id = var.workspace_id
}

resource "gen0sec_managed_waf_rule" "all" {
  for_each        = toset(data.gen0sec_managed_waf_rules.all.ids)
  workspace_id    = var.workspace_id
  managed_rule_id = each.value
}
```

Destroying a setting puts the platform default back: managed WAF rules,
smart firewall rules and IDS classes are off by default, fleet-ban sources
on. Creating one for an entry already switched in the dashboard takes that
switch over. `gen0sec_fleet_ban_policy` is a workspace's own policy for a ban
source, which takes precedence over both.

## Agents

`gen0sec_agents` lists a workspace's agents as they last reported (hostname,
version, mode, status, addresses), filtered by any of `hostname`, `version`,
`mode`, `status` and `online` (agents with all of them).

## Plan limits

On Gen0Sec's hosted service, creating a rule past your plan's limit fails
with `plan_limit_reached`, and ASN rules, continents, or the WAF `challenge`
and `content_scan` actions not in your plan with `plan_feature_missing`.
Self-hosted installs have no limits.

## Self-hosted installs

Set `endpoint` to your install's API host, the one its agents use (the API is
served under `/management/v1` there). If it uses a certificate from a private
CA, pass that CA as well:

```hcl
provider "gen0sec" {
  endpoint       = "https://gen0sec.internal.example.com"  # or GEN0SEC_ENDPOINT
  api_key        = var.gen0sec_api_key                      # or GEN0SEC_API_KEY
  ca_certificate = file("internal-ca.pem")                  # or GEN0SEC_CA_CERTIFICATE (PEM content)
}
```

The CA is trusted in addition to the system roots. Proxies are taken from
`HTTPS_PROXY` / `NO_PROXY`.

## Import

Every resource is imported with `<workspace_id>/<id>`:

```bash
terraform import gen0sec_access_rule.block_scanner 4f2a.../9d3e...
```

## Layout

- `internal/crud`: one generic create / read / update / delete / import
  implementation shared by every resource. Create sends an `Idempotency-Key`;
  update and delete send `If-Match` from the `version` attribute; a 404 on
  read removes the resource from state so the next plan recreates it.
- `internal/schemas` and `internal/provider/resources_gen.go`: the resource
  schemas, kept in sync with the API by Gen0Sec. Don't edit them by hand;
  changes there are overwritten.

## Tests

Acceptance tests apply real configurations against a running management API:

```bash
export TF_ACC=1
export TF_ACC_TERRAFORM_PATH=$(which tofu)   # or terraform
export TF_ACC_PROVIDER_NAMESPACE=hashicorp   # needed with OpenTofu
export GEN0SEC_ENDPOINT=https://gen0sec.example.com
export GEN0SEC_CA_CERTIFICATE=$(cat ca.pem)  # only for a private CA
export GEN0SEC_API_KEY=...
export GEN0SEC_TEST_WORKSPACE_ID=...         # the key's workspace
export GEN0SEC_TEST_STAGING_WORKSPACE_ID=... # a workspace the key is not bound to
export GEN0SEC_TEST_MANAGED_WAF_RULE=...     # optional, see below
go test ./...
```

The managed rule tests need the catalogues to hold an IDS threat class
`recon`, fleet-ban sources `waf` and `geoip`, and a managed WAF rule named
`GEN0SEC_TEST_MANAGED_WAF_RULE` (default `WP-01 Login`). The managed smart
firewall rule test uses the first rule in its catalogue, and is skipped when
that catalogue is empty.

They cover create, import, in-place update, unsetting an optional field,
drift from a dashboard edit, recreation after a dashboard delete, canonical
form errors, the workspace scope check, tags (including dashboard tag edits
and reordering) and continents, and assert an empty plan after every apply.

Aliased providers need separate plugin processes, and `for_each` instances
cannot be read by the in-process test harness, so both are covered by
`scripts/e2e.sh`. It runs the
real binary against the same API.

## Docs

`docs/` holds the Registry pages, generated from the schema, `templates/` and
`examples/`. Regenerate after a schema change:

```bash
make docs          # uses OpenTofu; TF=terraform to use Terraform
```

## Releasing

Move the `Unreleased` entries in `CHANGELOG.md` under the new version, then
push a `v*` tag (e.g. `v0.1.0`). The `release` workflow runs the tests, then
goreleaser builds every platform, writes `SHA256SUMS` with the registry
manifest, signs it with the `GPG_PRIVATE_KEY` / `GPG_PASSPHRASE` secrets and
publishes the GitHub release, which the Terraform and OpenTofu registries pick
up. The matching public key has to be on the registry account.

The release notes are not generated from commits: edit the GitHub release and
paste in the version's section of `CHANGELOG.md`.


## License

Mozilla Public License 2.0, see [LICENSE](LICENSE).
