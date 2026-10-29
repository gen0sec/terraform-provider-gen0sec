#!/usr/bin/env bash
# Copyright Gen0Sec 2026
# SPDX-License-Identifier: MPL-2.0

# End-to-end check with the real provider binary and a real CLI (terraform or
# tofu), covering what the in-process acceptance harness cannot: aliased
# providers, which real CLIs run as separate plugin processes.
#
#   TF=tofu GEN0SEC_ENDPOINT=... \
#   PROD_KEY=... PROD_WS=... STAGING_KEY=... STAGING_WS=... scripts/e2e.sh
#
# Applies examples/two-workspaces, asserts the follow-up plan is empty (every
# attribute round-trips), then destroys.
set -euo pipefail

: "${GEN0SEC_ENDPOINT:?}" "${PROD_KEY:?}" "${PROD_WS:?}" "${STAGING_KEY:?}" "${STAGING_WS:?}"
TF="${TF:-terraform}"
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
cp -r "$root/examples/two-workspaces" "$work/config"
export TF_CLI_CONFIG_FILE="$work/dev.tfrc"
export TF_VAR_endpoint="$GEN0SEC_ENDPOINT"
export TF_VAR_prod_api_key="$PROD_KEY" TF_VAR_prod_workspace_id="$PROD_WS"
export TF_VAR_staging_api_key="$STAGING_KEY" TF_VAR_staging_workspace_id="$STAGING_WS"

cd "$work/config"
# dev_overrides needs no provider install (init would fail on the unpublished
# provider); only the local modules need fetching.
"$TF" get >/dev/null
"$TF" apply -input=false -auto-approve
set +e
"$TF" plan -input=false -detailed-exitcode >/dev/null
code=$?
set -e
"$TF" destroy -input=false -auto-approve >/dev/null
if [ "$code" -ne 0 ]; then
  echo "FAIL: plan after apply was not empty (exit $code)" >&2
  exit 1
fi
echo "PASS: applied to two workspaces (incl. a continent via for_each), empty follow-up plan, destroyed"
