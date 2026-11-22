// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/gen0sec/terraform-provider-gen0sec/internal/crud"
	"github.com/gen0sec/terraform-provider-gen0sec/internal/schemas/resource_firewall_rule"
)

// firewallRuleSpec is gen0sec_firewall_rule's spec, as in resources_gen.go;
// TestRulesetMemberSpecsMatch keeps the two the same.
var firewallRuleSpec = crud.Spec{
	TypeName:   "firewall_rule",
	CreatePath: "/management/v1/workspaces/{workspace_id}/firewall-rules",
	ItemPath:   "/management/v1/workspaces/{workspace_id}/firewall-rules/{id}",
	PathParams: []string{"workspace_id"},
	Writable:   []string{"action", "conn_state", "description", "destination", "destination_ports", "direction", "enabled", "expires_at", "ip_version", "name", "priority", "protocol", "source", "source_ports", "tags", "tcp_flags"},
	Schema:     resource_firewall_rule.FirewallRuleResourceSchema,
}

// rulesetResources are the resources that write a group of rules as one
// change.
func rulesetResources() []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource {
			return crud.NewGroup[resource_firewall_rule.FirewallRuleModel](crud.GroupSpec{
				TypeName: "firewall_ruleset",
				Description: "A firewall ruleset: every firewall rule with this name in the workspace, written as one change. " +
					"Rules managed as separate gen0sec_firewall_rule resources reach agents one at a time, so an agent " +
					"enforces each state in between; a drop rule that arrives before the allow rules it sits behind can " +
					"cut a host off. A ruleset is created, changed and destroyed in one batch, so agents get the whole " +
					"change or none of it.\n\n" +
					"The ruleset owns every rule with its name: rules added outside it are removed on the next apply. " +
					"Import an existing set of rules with `terraform import <address> <workspace_id>/<name>`.",
				Member:    firewallRuleSpec,
				Key:       "name",
				Members:   "rules",
				BatchPath: "/management/v1/workspaces/{workspace_id}/batch",
			})
		},
	}
}
