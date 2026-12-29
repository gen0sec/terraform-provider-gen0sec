// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package crud

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// GroupSpec describes a resource that owns every member resource sharing one
// value of an attribute (the group key) in a workspace, and writes them as one
// change. For firewall rules, the rules sharing a name are one ruleset on the
// agent; written one rule at a time, the agent enforces every state in between
// and an intermediate one (a drop before the allows it sits behind) can cut a
// host off. A group is created, changed and destroyed in one batch: the agent
// gets the whole change or none of it.
type GroupSpec struct {
	// TypeName is the resource name without the provider prefix.
	TypeName    string
	Description string
	// Member is the member resource's spec.
	Member Spec
	// Key is the member attribute that names the group, e.g. "name".
	Key string
	// Members is the attribute holding the members, e.g. "rules".
	Members string
	// BatchPath is the batch operation, e.g.
	// /management/v1/workspaces/{workspace_id}/batch.
	BatchPath string
}

// maxGroupMembers is the API's batch limit: an update can take one operation
// per member.
const maxGroupMembers = 100

// groupModel is the group resource's state: the scope, the key, and the
// members in the order they were written.
type groupModel[M any] struct {
	ID          types.String `tfsdk:"id"`
	WorkspaceID types.String `tfsdk:"workspace_id"`
	Key         types.String `tfsdk:"-"`
	Members     []M          `tfsdk:"-"`
}

// Group implements a GroupSpec for member model M.
type Group[M any] struct {
	spec   GroupSpec
	client *Client
}

var _ resource.ResourceWithImportState = (*Group[struct{}])(nil)

// NewGroup returns the resource for spec.
func NewGroup[M any](spec GroupSpec) resource.Resource {
	return &Group[M]{spec: spec}
}

func (g *Group[M]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + g.spec.TypeName
}

// Schema is the scope and key attributes, and the members as a list of the
// member resource's own attributes. Within a member, the scope and key are set
// from the group, and nothing forces a replacement: a changed member is
// replaced in place, in the group's batch.
func (g *Group[M]) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	member := g.spec.Member.Schema(ctx)
	keyAttr, ok := member.Attributes[g.spec.Key].(schema.StringAttribute)
	if !ok {
		resp.Diagnostics.AddError("Provider bug", fmt.Sprintf("%s: group key %q is not a string attribute", g.spec.TypeName, g.spec.Key))
		return
	}
	nested := map[string]schema.Attribute{}
	for name, a := range member.Attributes {
		fromGroup := name == g.spec.Key || contains(g.spec.Member.PathParams, name)
		nested[name] = memberAttribute(a, fromGroup)
	}
	resp.Schema = schema.Schema{
		Description:         g.spec.Description,
		MarkdownDescription: g.spec.Description,
		Attributes: map[string]schema.Attribute{
			idAttribute: schema.StringAttribute{
				Computed:      true,
				Description:   "<workspace_id>/<" + g.spec.Key + ">.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"workspace_id": schema.StringAttribute{
				Required:      true,
				Description:   "The workspace.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			g.spec.Key: schema.StringAttribute{
				Required:      true,
				Description:   keyAttr.Description,
				Validators:    keyAttr.Validators,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			g.spec.Members: schema.ListNestedAttribute{
				Required: true,
				Description: fmt.Sprintf("Every member of the group, at most %d. They are written as one change: "+
					"created, changed and removed together, never one at a time.", maxGroupMembers),
				NestedObject: schema.NestedAttributeObject{Attributes: nested},
				Validators:   []validator.List{listvalidator.SizeBetween(1, maxGroupMembers)},
			},
		},
	}
}

// memberAttribute is a member attribute as it sits inside the group.
func memberAttribute(a schema.Attribute, fromGroup bool) schema.Attribute {
	switch v := a.(type) {
	case schema.StringAttribute:
		v.PlanModifiers = keepNotReplace(v.PlanModifiers)
		if fromGroup {
			v.Required, v.Optional, v.Computed, v.Validators, v.Default = false, false, true, nil, nil
		}
		return v
	case schema.Int64Attribute:
		v.PlanModifiers = keepNotReplace(v.PlanModifiers)
		return v
	case schema.BoolAttribute:
		v.PlanModifiers = keepNotReplace(v.PlanModifiers)
		return v
	case schema.Float64Attribute:
		v.PlanModifiers = keepNotReplace(v.PlanModifiers)
		return v
	case schema.SetAttribute:
		v.PlanModifiers = keepNotReplace(v.PlanModifiers)
		return v
	case schema.ListAttribute:
		v.PlanModifiers = keepNotReplace(v.PlanModifiers)
		return v
	}
	return a
}

// keepNotReplace drops RequiresReplace-style modifiers: a member is replaced
// within the group's batch, never by recreating the group.
func keepNotReplace[T any](mods []T) []T {
	var out []T
	for _, m := range mods {
		if d, ok := any(m).(interface {
			Description(context.Context) string
		}); ok && strings.Contains(strings.ToLower(d.Description(context.Background())), "destroy") {
			continue
		}
		out = append(out, m)
	}
	return out
}

func (g *Group[M]) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *crud.Client, got %T", req.ProviderData))
		return
	}
	g.client = c
}

// ---- state <-> model -------------------------------------------------------

func (g *Group[M]) get(ctx context.Context, from interface {
	GetAttribute(context.Context, path.Path, any) diag.Diagnostics
}, m *groupModel[M]) diag.Diagnostics {
	var diags diag.Diagnostics
	diags.Append(from.GetAttribute(ctx, path.Root(idAttribute), &m.ID)...)
	diags.Append(from.GetAttribute(ctx, path.Root("workspace_id"), &m.WorkspaceID)...)
	diags.Append(from.GetAttribute(ctx, path.Root(g.spec.Key), &m.Key)...)
	diags.Append(from.GetAttribute(ctx, path.Root(g.spec.Members), &m.Members)...)
	return diags
}

func (g *Group[M]) set(ctx context.Context, to interface {
	SetAttribute(context.Context, path.Path, any) diag.Diagnostics
}, m *groupModel[M]) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ID = types.StringValue(m.WorkspaceID.ValueString() + "/" + m.Key.ValueString())
	diags.Append(to.SetAttribute(ctx, path.Root(idAttribute), m.ID)...)
	diags.Append(to.SetAttribute(ctx, path.Root("workspace_id"), m.WorkspaceID)...)
	diags.Append(to.SetAttribute(ctx, path.Root(g.spec.Key), m.Key)...)
	diags.Append(to.SetAttribute(ctx, path.Root(g.spec.Members), m.Members)...)
	return diags
}

// body is a member's request body, with the group's key.
func (g *Group[M]) body(m *groupModel[M], member *M) map[string]any {
	b := toBody(member, g.spec.Member.Writable)
	b[g.spec.Key] = m.Key.ValueString()
	return b
}

func (g *Group[M]) collection() string {
	return strings.TrimPrefix(g.spec.Member.CreatePath, strings.TrimSuffix(g.spec.BatchPath, "batch"))
}

func (g *Group[M]) item(member *M) string {
	id, _ := fields(member)[idAttribute].Interface().(types.String)
	return g.collection() + "/" + id.ValueString()
}

// ---- CRUD ------------------------------------------------------------------

func (g *Group[M]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan groupModel[M]
	if resp.Diagnostics.Append(g.get(ctx, req.Plan, &plan)...); resp.Diagnostics.HasError() {
		return
	}
	// A group owns every member with its key. Refuse to adopt ones made
	// elsewhere (or by an earlier apply that failed after it was applied):
	// creating beside them would duplicate them.
	existing, err := g.list(ctx, &plan)
	if err != nil {
		g.apiError(&resp.Diagnostics, "create", err)
		return
	}
	if len(existing) > 0 {
		resp.Diagnostics.AddError(fmt.Sprintf("Could not create %s", g.spec.TypeName), fmt.Sprintf(
			"%d %s with %s %q already exist in the workspace. A %s owns all of them: import it with\n\n"+
				"  terraform import <address> %s/%s",
			len(existing), g.spec.Member.TypeName, g.spec.Key, plan.Key.ValueString(), g.spec.TypeName,
			plan.WorkspaceID.ValueString(), plan.Key.ValueString()))
		return
	}
	ops := make([]map[string]any, 0, len(plan.Members))
	for i := range plan.Members {
		ops = append(ops, map[string]any{"method": "POST", "path": g.collection(), "body": g.body(&plan, &plan.Members[i])})
	}
	results, err := g.batch(ctx, &plan, ops)
	if err != nil {
		g.apiError(&resp.Diagnostics, "create", err)
		return
	}
	for i := range plan.Members {
		fromJSON(&plan.Members[i], results[i])
	}
	resp.Diagnostics.Append(g.set(ctx, &resp.State, &plan)...)
}

func (g *Group[M]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state groupModel[M]
	if resp.Diagnostics.Append(g.get(ctx, req.State, &state)...); resp.Diagnostics.HasError() {
		return
	}
	items, err := g.list(ctx, &state)
	if err != nil {
		g.apiError(&resp.Diagnostics, "read", err)
		return
	}
	if len(items) == 0 {
		// Deleted outside Terraform: drop it so the next plan recreates it.
		resp.State.RemoveResource(ctx)
		return
	}
	// Keep the members in the order they were written, so an unchanged
	// group plans no change. Members made outside Terraform go last, by
	// priority: the next plan removes them.
	pos := map[string]int{}
	for i := range state.Members {
		if id, ok := fields(&state.Members[i])[idAttribute].Interface().(types.String); ok && !id.IsNull() {
			pos[id.ValueString()] = i
		}
	}
	sort.SliceStable(items, func(a, b int) bool {
		pa, oka := pos[str(items[a][idAttribute])]
		pb, okb := pos[str(items[b][idAttribute])]
		switch {
		case oka && okb:
			return pa < pb
		case oka != okb:
			return oka
		}
		return num(items[a]["priority"]) < num(items[b]["priority"])
	})
	members := make([]M, len(items))
	for i, obj := range items {
		if at, ok := pos[str(obj[idAttribute])]; ok {
			members[i] = state.Members[at] // keeps configured empty collections
		}
		fromJSON(&members[i], obj)
	}
	state.Members = members
	resp.Diagnostics.Append(g.set(ctx, &resp.State, &state)...)
}

// Update writes the difference as one batch. Members are matched by position:
// the first planned member replaces the first current one, and so on; extra
// current members are deleted and extra planned ones created. Deletes go
// first, so a planned member never collides with one it supersedes.
func (g *Group[M]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state groupModel[M]
	if resp.Diagnostics.Append(g.get(ctx, req.Plan, &plan)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(g.get(ctx, req.State, &state)...); resp.Diagnostics.HasError() {
		return
	}
	type slot struct{ member, result int }
	var ops []map[string]any
	var slots []slot
	for i := len(plan.Members); i < len(state.Members); i++ {
		ops = append(ops, map[string]any{"method": "DELETE", "path": g.item(&state.Members[i]), "if_match": version(&state.Members[i])})
	}
	for i := range plan.Members {
		if i >= len(state.Members) {
			continue
		}
		body := g.body(&plan, &plan.Members[i])
		if reflect.DeepEqual(body, g.body(&state, &state.Members[i])) {
			// Unchanged: no write, so no new version and no audit entry.
			plan.Members[i] = state.Members[i]
			continue
		}
		slots = append(slots, slot{i, len(ops)})
		ops = append(ops, map[string]any{"method": "PUT", "path": g.item(&state.Members[i]), "if_match": version(&state.Members[i]), "body": body})
	}
	for i := len(state.Members); i < len(plan.Members); i++ {
		slots = append(slots, slot{i, len(ops)})
		ops = append(ops, map[string]any{"method": "POST", "path": g.collection(), "body": g.body(&plan, &plan.Members[i])})
	}
	if len(ops) > 0 {
		results, err := g.batch(ctx, &plan, ops)
		if err != nil {
			g.apiError(&resp.Diagnostics, "update", err)
			return
		}
		for _, s := range slots {
			fromJSON(&plan.Members[s.member], results[s.result])
		}
	}
	resp.Diagnostics.Append(g.set(ctx, &resp.State, &plan)...)
}

func (g *Group[M]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state groupModel[M]
	if resp.Diagnostics.Append(g.get(ctx, req.State, &state)...); resp.Diagnostics.HasError() {
		return
	}
	ops := make([]map[string]any, 0, len(state.Members))
	for i := range state.Members {
		ops = append(ops, map[string]any{"method": "DELETE", "path": g.item(&state.Members[i]), "if_match": version(&state.Members[i])})
	}
	_, err := g.batch(ctx, &state, ops)
	var p *Problem
	if errors.As(err, &p) && p.Status == http.StatusNotFound {
		// Some were deleted outside Terraform: delete what is left.
		items, lerr := g.list(ctx, &state)
		if lerr != nil {
			g.apiError(&resp.Diagnostics, "delete", lerr)
			return
		}
		ops = ops[:0]
		for _, obj := range items {
			ops = append(ops, map[string]any{"method": "DELETE", "path": g.collection() + "/" + str(obj[idAttribute]),
				"if_match": fmt.Sprintf("%q", strconv.FormatInt(int64(num(obj[versionAttribute])), 10))})
		}
		if len(ops) == 0 {
			return
		}
		_, err = g.batch(ctx, &state, ops)
	}
	if err != nil {
		g.apiError(&resp.Diagnostics, "delete", err)
	}
}

// ImportState takes <workspace_id>/<key>; Read then fills the members.
func (g *Group[M]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	ws, key, ok := strings.Cut(req.ID, "/")
	if !ok || ws == "" || key == "" {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("want <workspace_id>/<%s>, got %q", g.spec.Key, req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("workspace_id"), ws)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(g.spec.Key), key)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(idAttribute), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(g.spec.Members), []M{})...)
}

// ---- API -------------------------------------------------------------------

// list returns every member with the group's key.
func (g *Group[M]) list(ctx context.Context, m *groupModel[M]) ([]map[string]any, error) {
	base := strings.Replace(g.spec.Member.CreatePath, "{workspace_id}", m.WorkspaceID.ValueString(), 1)
	q := url.Values{g.spec.Key: {m.Key.ValueString()}, "page_size": {strconv.Itoa(listPageSize)}}
	var out []map[string]any
	for {
		res, err := g.client.Do(ctx, http.MethodGet, base+"?"+q.Encode(), nil, nil)
		if err != nil {
			return nil, err
		}
		page, _ := res.Body["items"].([]any)
		for _, it := range page {
			if obj, ok := it.(map[string]any); ok && str(obj[g.spec.Key]) == m.Key.ValueString() {
				out = append(out, obj)
			}
		}
		next, _ := res.Body["next_page_token"].(string)
		if next == "" {
			return out, nil
		}
		q.Set("page_token", next)
	}
}

// batch applies ops as one change and returns each operation's resource.
// It is sent once: a batch is not idempotent, so one the server may have
// applied is never resent. The next plan reads what is there.
func (g *Group[M]) batch(ctx context.Context, m *groupModel[M], ops []map[string]any) ([]map[string]any, error) {
	p := strings.Replace(g.spec.BatchPath, "{workspace_id}", m.WorkspaceID.ValueString(), 1)
	res, err := g.client.DoOnce(ctx, http.MethodPost, p, map[string]any{"operations": ops}, nil)
	if err != nil {
		return nil, err
	}
	raw, _ := res.Body["results"].([]any)
	if len(raw) != len(ops) {
		return nil, fmt.Errorf("the batch returned %d results for %d operations", len(raw), len(ops))
	}
	out := make([]map[string]any, len(raw))
	for i, r := range raw {
		obj, _ := r.(map[string]any)
		out[i], _ = obj["body"].(map[string]any)
	}
	return out, nil
}

func (g *Group[M]) apiError(diags *diag.Diagnostics, action string, err error) {
	summary := fmt.Sprintf("Could not %s %s", action, g.spec.TypeName)
	var p *Problem
	if errors.As(err, &p) {
		if p.Status == http.StatusPreconditionFailed {
			diags.AddError(summary, "A member was changed outside Terraform after it was last read. Nothing was applied. "+
				"Run terraform plan again to see the change, then apply.\n\n"+p.Error())
			return
		}
		if p.Code != "" {
			summary += ": " + p.Code
		}
	}
	if MaybeApplied(err) {
		diags.AddError(summary, "The request failed in a way that may have applied it. "+
			"Run terraform plan to see what is in place before applying again.\n\n"+err.Error())
		return
	}
	diags.AddError(summary, err.Error())
}

func version[M any](m *M) string {
	if v, ok := fields(m)[versionAttribute].Interface().(types.Int64); ok && !v.IsNull() && !v.IsUnknown() {
		return fmt.Sprintf("%q", fmt.Sprint(v.ValueInt64()))
	}
	return ""
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) float64 {
	n, _ := v.(float64)
	return n
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
