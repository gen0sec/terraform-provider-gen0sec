# Contributing

This provider is maintained internally at Gen0Sec, and **we are not accepting pull requests.** Please open an
[issue](https://github.com/gen0sec/terraform-provider-gen0sec/issues) for bugs and feature requests. A pull request with
a fix known to work is still welcome as a reference implementation, alongside an issue, though it will not be merged
directly.

The rest of this page is for working on the provider.

## Layout

- `internal/crud`: one generic create / read / update / delete / import
  implementation shared by every resource. Create sends an `Idempotency-Key`;
  update and delete send `If-Match` from the `version` attribute; a 404 on
  read removes the resource from state so the next plan recreates it.
- `internal/schemas` and `internal/provider/resources_gen.go`: the resource
  schemas, kept in sync with the API by Gen0Sec. Don't edit them by hand;
  changes there are overwritten.

## Building

```bash
make build         # build/terraform-provider-gen0sec
make test          # go vet and the unit tests
```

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
`scripts/e2e.sh`. It runs the real binary against the same API.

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
