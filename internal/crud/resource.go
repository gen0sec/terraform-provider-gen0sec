// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package crud

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Spec is everything the runtime needs about one resource; the list is in
// internal/provider/resources_gen.go.
type Spec struct {
	// TypeName is the resource name without the provider prefix.
	TypeName string
	// CreatePath is the collection path, e.g. /management/v1/workspaces/{workspace_id}/access-rules.
	CreatePath string
	// ItemPath is CreatePath + "/{id}".
	ItemPath string
	// PathParams are the scope attributes in CreatePath, in order. With the
	// resource ID they make up the import ID: <workspace_id>/<id>.
	PathParams []string
	// Writable are the attributes sent in the request body.
	Writable []string
	Schema   func(context.Context) schema.Schema
}

// Every resource in the contract has these two attributes.
const (
	idAttribute      = "id"
	versionAttribute = "version"
)

// Resource implements resource.Resource for model type M, a struct
// of types.String / types.Int64 / types.Bool / types.Float64 fields, and
// types.List / types.Set of strings, tagged with tfsdk names that match the
// API's JSON property names.
type Resource[M any] struct {
	spec   Spec
	client *Client
}

var _ resource.ResourceWithImportState = (*Resource[struct{}])(nil)

// NewResource returns the resource for spec.
func NewResource[M any](spec Spec) resource.Resource {
	return &Resource[M]{spec: spec}
}

// Spec returns the resource's spec.
func (r *Resource[M]) Spec() Spec { return r.spec }

func (r *Resource[M]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.spec.TypeName
}

func (r *Resource[M]) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = r.spec.Schema(ctx)
}

func (r *Resource[M]) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *crud.Client, got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *Resource[M]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan M
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}
	p, err := expandPath(r.spec.CreatePath, &plan)
	if err != nil {
		resp.Diagnostics.AddError("Invalid configuration", err.Error())
		return
	}
	// One key per Create call: the client's own retries reuse it, so a
	// timed-out request that actually succeeded is not created twice.
	res, err := r.client.Do(ctx, http.MethodPost, p, toBody(&plan, r.spec.Writable),
		map[string]string{"Idempotency-Key": uuid.NewString()})
	if err != nil {
		r.apiError(&resp.Diagnostics, "create", err)
		return
	}
	fromJSON(&plan, res.Body)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *Resource[M]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state M
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}
	p, err := expandPath(r.spec.ItemPath, &state)
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", err.Error())
		return
	}
	res, err := r.client.Do(ctx, http.MethodGet, p, nil, nil)
	if IsNotFound(err) {
		// Deleted outside Terraform: drop it so the next plan recreates it.
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		r.apiError(&resp.Diagnostics, "read", err)
		return
	}
	fromJSON(&state, res.Body)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *Resource[M]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := expandPath(r.spec.ItemPath, &state)
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", err.Error())
		return
	}
	res, err := r.client.Do(ctx, http.MethodPut, p, toBody(&plan, r.spec.Writable), ifMatch(&state))
	if isConflict(err) && MaybeApplied(err) {
		res, err = r.appliedUpdate(ctx, p, &plan, err)
	}
	if err != nil {
		r.apiError(&resp.Diagnostics, "update", err)
		return
	}
	fromJSON(&plan, res.Body)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// appliedUpdate handles a retried update that failed its If-Match: the
// attempt before may have been applied, which moved the version on. It reads
// the object, and if it holds the plan, that attempt was the change and the
// update succeeded. Otherwise it was changed elsewhere, and conflict stands.
func (r *Resource[M]) appliedUpdate(ctx context.Context, path string, plan *M, conflict error) (*response, error) {
	res, err := r.client.Do(ctx, http.MethodGet, path, nil, nil)
	if err != nil || !holdsPlan(plan, res.Body, r.spec.Writable) {
		return nil, conflict
	}
	return res, nil
}

// holdsPlan reports whether obj, as the API represents it, has the planned
// value of every writable attribute the plan knows.
func holdsPlan[M any](plan *M, obj map[string]any, writable []string) bool {
	got := *plan
	fromJSON(&got, obj)
	want, have := fields(plan), fields(&got)
	for _, name := range writable {
		fv, ok := want[name]
		if !ok {
			continue
		}
		w, ok := fv.Interface().(attr.Value)
		if !ok || w.IsUnknown() {
			continue
		}
		if !w.Equal(have[name].Interface().(attr.Value)) {
			return false
		}
	}
	return true
}

func isConflict(err error) bool {
	var p *Problem
	return errors.As(err, &p) && p.Status == http.StatusPreconditionFailed
}

func (r *Resource[M]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state M
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}
	p, err := expandPath(r.spec.ItemPath, &state)
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", err.Error())
		return
	}
	_, err = r.client.Do(ctx, http.MethodDelete, p, nil, ifMatch(&state))
	// Already gone, deleted in the dashboard or by an attempt whose response
	// was lost, is what was asked for.
	if err != nil && !IsNotFound(err) {
		r.apiError(&resp.Diagnostics, "delete", err)
	}
}

// ImportState accepts <scope...>/<id>, e.g. <workspace_id>/<id>.
func (r *Resource[M]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	names := append(append([]string{}, r.spec.PathParams...), idAttribute)
	parts := strings.Split(req.ID, "/")
	if len(parts) != len(names) {
		resp.Diagnostics.AddError("Invalid import ID",
			fmt.Sprintf("expected %s, got %q", "<"+strings.Join(names, ">/<")+">", req.ID))
		return
	}
	for i, name := range names {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(name), parts[i])...)
	}
}

func (r *Resource[M]) apiError(diags *diag.Diagnostics, action string, err error) {
	summary := fmt.Sprintf("Could not %s %s", action, r.spec.TypeName)
	var p *Problem
	if errors.As(err, &p) {
		if p.Status == http.StatusPreconditionFailed {
			diags.AddError(summary, "It was changed outside Terraform after it was last read. "+
				"Run terraform plan again to see the change, then apply.\n\n"+p.Error())
			return
		}
		if p.Code != "" {
			summary += ": " + p.Code
		}
	}
	diags.AddError(summary, err.Error())
}

// ---- model <-> JSON ----------------------------------------------------------

// fields maps tfsdk names to the addressable fields of *m.
func fields[M any](m *M) map[string]reflect.Value {
	v := reflect.ValueOf(m).Elem()
	t := v.Type()
	out := make(map[string]reflect.Value, t.NumField())
	for i := range t.NumField() {
		if tag := t.Field(i).Tag.Get("tfsdk"); tag != "" && tag != "-" {
			out[tag] = v.Field(i)
		}
	}
	return out
}

// toBody serialises the writable attributes. Null (unset) attributes are
// left out, which the API's full-replace PUT treats as "unset".
func toBody[M any](m *M, writable []string) map[string]any {
	f := fields(m)
	body := map[string]any{}
	for _, name := range writable {
		fv, ok := f[name]
		if !ok {
			continue
		}
		switch v := fv.Interface().(type) {
		case types.String:
			if !v.IsNull() && !v.IsUnknown() {
				body[name] = v.ValueString()
			}
		case types.Int64:
			if !v.IsNull() && !v.IsUnknown() {
				body[name] = v.ValueInt64()
			}
		case types.Bool:
			if !v.IsNull() && !v.IsUnknown() {
				body[name] = v.ValueBool()
			}
		case types.Float64:
			if !v.IsNull() && !v.IsUnknown() {
				body[name] = v.ValueFloat64()
			}
		case types.List:
			if !v.IsNull() && !v.IsUnknown() {
				body[name] = stringElements(v.Elements())
			}
		case types.Set:
			if !v.IsNull() && !v.IsUnknown() {
				body[name] = stringElements(v.Elements())
			}
		}
	}
	return body
}

func stringElements(elems []attr.Value) []string {
	out := make([]string, 0, len(elems))
	for _, e := range elems {
		if s, ok := e.(types.String); ok && !s.IsNull() && !s.IsUnknown() {
			out = append(out, s.ValueString())
		}
	}
	return out
}

// jsonStrings returns the strings in a JSON array, or nil if raw is absent,
// null or empty.
func jsonStrings(raw any) []attr.Value {
	arr, _ := raw.([]any)
	var out []attr.Value
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, types.StringValue(s))
		}
	}
	return out
}

// fromJSON sets every attribute from the API representation. An attribute
// the API omitted becomes null, never unknown: after an apply every value is
// known, and a missing optional field genuinely means unset.
//
// The API leaves out empty collections, so an empty collection reads as null,
// unless the model already holds an empty one (the configuration said
// `tags = []`): then it stays empty, as written.
func fromJSON[M any](m *M, obj map[string]any) {
	for name, fv := range fields(m) {
		raw, present := obj[name]
		present = present && raw != nil
		switch fv.Interface().(type) {
		case types.String:
			if s, ok := raw.(string); present && ok {
				fv.Set(reflect.ValueOf(types.StringValue(s)))
			} else {
				fv.Set(reflect.ValueOf(types.StringNull()))
			}
		case types.Int64:
			if n, ok := raw.(float64); present && ok {
				fv.Set(reflect.ValueOf(types.Int64Value(int64(n))))
			} else {
				fv.Set(reflect.ValueOf(types.Int64Null()))
			}
		case types.Bool:
			if b, ok := raw.(bool); present && ok {
				fv.Set(reflect.ValueOf(types.BoolValue(b)))
			} else {
				fv.Set(reflect.ValueOf(types.BoolNull()))
			}
		case types.Float64:
			if n, ok := raw.(float64); present && ok {
				fv.Set(reflect.ValueOf(types.Float64Value(n)))
			} else {
				fv.Set(reflect.ValueOf(types.Float64Null()))
			}
		case types.List:
			cur := fv.Interface().(types.List)
			elems := jsonStrings(raw)
			switch {
			case len(elems) > 0:
				fv.Set(reflect.ValueOf(types.ListValueMust(types.StringType, elems)))
			case !cur.IsNull() && !cur.IsUnknown() && len(cur.Elements()) == 0:
				// keep the configured empty list
			default:
				fv.Set(reflect.ValueOf(types.ListNull(types.StringType)))
			}
		case types.Set:
			cur := fv.Interface().(types.Set)
			elems := jsonStrings(raw)
			switch {
			case len(elems) > 0:
				fv.Set(reflect.ValueOf(types.SetValueMust(types.StringType, elems)))
			case !cur.IsNull() && !cur.IsUnknown() && len(cur.Elements()) == 0:
				// keep the configured empty set
			default:
				fv.Set(reflect.ValueOf(types.SetNull(types.StringType)))
			}
		}
	}
}

var pathPlaceholder = regexp.MustCompile(`\{[a-z_]+\}`)

// expandPath fills {name} placeholders from string attributes of m.
func expandPath[M any](tmpl string, m *M) (string, error) {
	f := fields(m)
	var err error
	out := pathPlaceholder.ReplaceAllStringFunc(tmpl, func(ph string) string {
		name := ph[1 : len(ph)-1]
		fv, found := f[name]
		if !found {
			err = fmt.Errorf("%s is not an attribute", name)
			return ph
		}
		s, ok := fv.Interface().(types.String)
		if !ok || s.IsNull() || s.IsUnknown() || s.ValueString() == "" {
			err = fmt.Errorf("%s is not set", name)
			return ph
		}
		return s.ValueString()
	})
	return out, err
}

// ifMatch makes a write conditional on the version Terraform last read, so a
// change made in the dashboard since then is never silently overwritten.
func ifMatch[M any](m *M) map[string]string {
	if v, ok := fields(m)[versionAttribute].Interface().(types.Int64); ok && !v.IsNull() && !v.IsUnknown() {
		return map[string]string{"If-Match": fmt.Sprintf("%q", fmt.Sprint(v.ValueInt64()))}
	}
	return nil
}
