// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/gen0sec/terraform-provider-gen0sec/internal/crud"
)

// A ruleset's rules must be written exactly as gen0sec_firewall_rule writes
// them: the same paths and the same body.
func TestRulesetMemberSpecsMatch(t *testing.T) {
	for _, f := range generatedResources() {
		r, ok := f().(interface{ Spec() crud.Spec })
		if !ok || r.Spec().TypeName != firewallRuleSpec.TypeName {
			continue
		}
		got, want := r.Spec(), firewallRuleSpec
		got.Schema, want.Schema = nil, nil
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("firewallRuleSpec is out of date with resources_gen.go:\n got  %+v\n want %+v", want, got)
		}
		return
	}
	t.Fatal("no generated firewall_rule resource")
}

// The ruleset schema builds, and its rules carry every firewall rule
// attribute, with the scope and the name set from the ruleset.
func TestFirewallRulesetSchema(t *testing.T) {
	ctx := context.Background()
	res := rulesetResources()[0]()
	var resp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if diags := resp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatal(diags)
	}
	rules, ok := resp.Schema.Attributes["rules"].(schema.ListNestedAttribute)
	if !ok || !rules.Required {
		t.Fatalf("rules: want a required list of nested attributes, got %T", resp.Schema.Attributes["rules"])
	}
	member := firewallRuleSpec.Schema(ctx).Attributes
	for name := range member {
		if _, ok := rules.NestedObject.Attributes[name]; !ok {
			t.Errorf("rules has no %s", name)
		}
	}
	for _, name := range []string{"name", "workspace_id"} {
		a := rules.NestedObject.Attributes[name].(schema.StringAttribute)
		if a.Required || a.Optional || !a.Computed {
			t.Errorf("rules.%s must be computed from the ruleset", name)
		}
	}
	for name, a := range rules.NestedObject.Attributes {
		if s, ok := a.(schema.StringAttribute); ok {
			for _, m := range s.PlanModifiers {
				if strings.Contains(m.Description(ctx), "destroy") {
					t.Errorf("rules.%s forces a replacement; a rule is replaced within the ruleset's batch", name)
				}
			}
		}
	}
}
