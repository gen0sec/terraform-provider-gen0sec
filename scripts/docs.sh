#!/usr/bin/env bash
# Copyright Gen0Sec 2026
# SPDX-License-Identifier: MPL-2.0

# Regenerates docs/ (the Registry pages) from the provider schema and
# examples/. Uses OpenTofu (or TF=terraform) to export the schema, so nothing
# else is downloaded.
set -euo pipefail

TF="${TF:-tofu}"
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

go build -o "$work/bin/terraform-provider-gen0sec" "$root"
cat > "$work/dev.tfrc" <<RC
provider_installation {
  dev_overrides { "gen0sec/gen0sec" = "$work/bin" }
  direct {}
}
RC
mkdir "$work/cfg"
cat > "$work/cfg/main.tf" <<'TF'
terraform {
  required_providers {
    gen0sec = { source = "gen0sec/gen0sec" }
  }
}
TF
(cd "$work/cfg" && TF_CLI_CONFIG_FILE="$work/dev.tfrc" "$TF" providers schema -json) > "$work/schema.json"

# tfplugindocs looks the schema up by the provider's short name.
python3 - "$work/schema.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))
d["provider_schemas"] = {"gen0sec": next(iter(d["provider_schemas"].values()))}
json.dump(d, open(sys.argv[1], "w"))
PY

cd "$root"
go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@v0.25.0 generate \
  --providers-schema "$work/schema.json" --provider-name gen0sec --rendered-provider-name Gen0Sec
