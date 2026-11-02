// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package crud

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// thing is a resource with every attribute type the runtime supports.
type thing struct {
	ID          types.String  `tfsdk:"id"`
	WorkspaceID types.String  `tfsdk:"workspace_id"`
	Name        types.String  `tfsdk:"name"`
	Description types.String  `tfsdk:"description"`
	Enabled     types.Bool    `tfsdk:"enabled"`
	Order       types.Int64   `tfsdk:"order"`
	Weight      types.Float64 `tfsdk:"weight"`
	RuleIDs     types.List    `tfsdk:"rule_ids"`
	Tags        types.Set     `tfsdk:"tags"`
	Version     types.Int64   `tfsdk:"version"`
}

func thingSchema(context.Context) schema.Schema {
	return schema.Schema{Attributes: map[string]schema.Attribute{
		"id":           schema.StringAttribute{Computed: true},
		"workspace_id": schema.StringAttribute{Required: true},
		"name":         schema.StringAttribute{Required: true},
		"description":  schema.StringAttribute{Optional: true},
		"enabled":      schema.BoolAttribute{Optional: true, Computed: true},
		"order":        schema.Int64Attribute{Optional: true, Computed: true},
		"weight":       schema.Float64Attribute{Optional: true},
		"rule_ids":     schema.ListAttribute{ElementType: types.StringType, Optional: true},
		"tags":         schema.SetAttribute{ElementType: types.StringType, Optional: true},
		"version":      schema.Int64Attribute{Computed: true},
	}}
}

var thingSpec = Spec{
	TypeName:   "thing",
	CreatePath: "/management/v1/workspaces/{workspace_id}/things",
	ItemPath:   "/management/v1/workspaces/{workspace_id}/things/{id}",
	PathParams: []string{"workspace_id"},
	Writable:   []string{"description", "enabled", "name", "order", "rule_ids", "tags", "weight"},
	Schema:     thingSchema,
}

// thingV1 is thing r1 in workspace ws as last read, at version 1.
func thingV1() thing {
	return thing{
		ID: types.StringValue("r1"), WorkspaceID: types.StringValue("ws"),
		Name: types.StringValue("a"), Description: types.StringNull(),
		Enabled: types.BoolValue(true), Order: types.Int64Value(5), Weight: types.Float64Null(),
		RuleIDs: types.ListNull(types.StringType), Tags: types.SetNull(types.StringType),
		Version: types.Int64Value(1),
	}
}

// fakeAPI is the API for one thing, as JSON. A write is conditional on
// If-Match and bumps the version, as in the API.
type fakeAPI struct {
	obj    map[string]any // nil once deleted
	log    []string       // "<method> <status>" of each request
	counts map[string]int
	// intercept, if set, sees each request first, numbered per method from
	// 1. A non-zero status is answered with no body instead of the API's
	// response (dropped, the connection is closed); apply says whether the
	// API handled the request anyway, as when a gateway times out after the
	// write.
	intercept func(method string, n int) (status int, apply bool)
}

// dropped is an intercept status: close the connection without a response.
const dropped = -1

func newFakeAPI(t *testing.T) (*fakeAPI, *Resource[thing]) {
	f := &fakeAPI{
		obj:    map[string]any{"id": "r1", "workspace_id": "ws", "name": "a", "enabled": true, "order": 5, "version": 1},
		counts: map[string]int{},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, &Resource[thing]{spec: thingSpec, client: &Client{Endpoint: srv.URL, HTTP: srv.Client()}}
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	f.counts[req.Method]++
	var status int
	var body any
	if f.intercept != nil {
		if s, apply := f.intercept(req.Method, f.counts[req.Method]); s != 0 {
			if apply {
				f.handle(req)
			}
			status = s
		}
	}
	if status == dropped {
		f.log = append(f.log, req.Method+" dropped")
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			conn.Close()
		}
		return
	}
	if status == 0 {
		status, body = f.handle(req)
	}
	f.log = append(f.log, fmt.Sprintf("%s %d", req.Method, status))
	w.WriteHeader(status)
	if body != nil {
		json.NewEncoder(w).Encode(body)
	}
}

func (f *fakeAPI) handle(req *http.Request) (int, any) {
	if !strings.HasSuffix(req.URL.Path, "/workspaces/ws/things/r1") {
		return http.StatusNotFound, map[string]any{"status": 404, "detail": "no such path"}
	}
	if f.obj == nil {
		return http.StatusNotFound, map[string]any{"status": 404, "code": "not_found", "detail": "thing not found"}
	}
	if req.Method == http.MethodGet {
		return http.StatusOK, f.obj
	}
	if m := req.Header.Get("If-Match"); m != "" && m != fmt.Sprintf(`"%v"`, f.obj["version"]) {
		return http.StatusPreconditionFailed, map[string]any{"status": 412, "code": "version_conflict", "detail": "the resource changed since it was read"}
	}
	switch req.Method {
	case http.MethodDelete:
		f.obj = nil
		return http.StatusNoContent, nil
	case http.MethodPut:
		var in map[string]any
		if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
			return http.StatusBadRequest, map[string]any{"status": 400, "detail": err.Error()}
		}
		f.edit(in)
		return http.StatusOK, f.obj
	}
	return http.StatusMethodNotAllowed, nil
}

// edit replaces the writable fields, as a full-replace PUT or a dashboard
// edit does.
func (f *fakeAPI) edit(in map[string]any) {
	next := map[string]any{"id": f.obj["id"], "workspace_id": f.obj["workspace_id"], "version": toInt(f.obj["version"]) + 1}
	maps.Copy(next, in)
	f.obj = next
}

func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

func update(t *testing.T, r *Resource[thing], plan, state thing) (thing, diag.Diagnostics) {
	t.Helper()
	ctx := context.Background()
	s := thingSchema(ctx)
	null := tftypes.NewValue(s.Type().TerraformType(ctx), nil)
	req := resource.UpdateRequest{Plan: tfsdk.Plan{Schema: s, Raw: null}, State: tfsdk.State{Schema: s, Raw: null}}
	if d := req.Plan.Set(ctx, &plan); d.HasError() {
		t.Fatal(d)
	}
	if d := req.State.Set(ctx, &state); d.HasError() {
		t.Fatal(d)
	}
	resp := resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: null}}
	r.Update(ctx, req, &resp)
	var got thing
	if !resp.Diagnostics.HasError() {
		if d := resp.State.Get(ctx, &got); d.HasError() {
			t.Fatal(d)
		}
	}
	return got, resp.Diagnostics
}

// renamed is the plan that renames thing r1 to b and tags it.
func renamed() thing {
	plan := thingV1()
	plan.Name = types.StringValue("b")
	plan.Tags = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("x"), types.StringValue("y")})
	plan.Version = types.Int64Unknown()
	return plan
}

func TestUpdate(t *testing.T) {
	f, r := newFakeAPI(t)
	got, diags := update(t, r, renamed(), thingV1())
	if diags.HasError() {
		t.Fatal(diags)
	}
	if got.Name.ValueString() != "b" || got.Version.ValueInt64() != 2 || len(got.Tags.Elements()) != 2 {
		t.Errorf("state = %+v", got)
	}
	if want := []string{"PUT 200"}; !slices.Equal(f.log, want) {
		t.Errorf("requests %v, want %v", f.log, want)
	}
}

// The update reached the API, but its response was lost; the retry fails
// If-Match because of that very update. The object holds the plan, so the
// update succeeded.
func TestUpdateAppliedBeforeRetry(t *testing.T) {
	for name, status := range map[string]int{"gateway timeout": http.StatusGatewayTimeout, "connection lost": dropped} {
		t.Run(name, func(t *testing.T) {
			f, r := newFakeAPI(t)
			f.intercept = func(method string, n int) (int, bool) {
				if method == http.MethodPut && n == 1 {
					return status, true
				}
				return 0, false
			}
			got, diags := update(t, r, renamed(), thingV1())
			if diags.HasError() {
				t.Fatal(diags)
			}
			if got.Name.ValueString() != "b" || got.Version.ValueInt64() != 2 || len(got.Tags.Elements()) != 2 {
				t.Errorf("state = %+v, want the updated thing", got)
			}
			if want := []string{"PUT 412", "GET 200"}; !slices.Equal(f.log[1:], want) {
				t.Errorf("requests %v, want the first and then %v", f.log, want)
			}
		})
	}
}

// The first attempt never reached the API, and the thing was edited in the
// dashboard meanwhile: that is a conflict, reported as one.
func TestUpdateChangedElsewhereBeforeRetry(t *testing.T) {
	f, r := newFakeAPI(t)
	f.intercept = func(method string, n int) (int, bool) {
		if method == http.MethodPut && n == 1 {
			f.edit(map[string]any{"name": "a", "description": "from the dashboard", "enabled": true, "order": 5})
			return http.StatusBadGateway, false
		}
		return 0, false
	}
	_, diags := update(t, r, renamed(), thingV1())
	if !diags.HasError() || !strings.Contains(diags[0].Detail(), "changed outside Terraform") {
		t.Fatalf("diags = %v, want the conflict", diags)
	}
	if want := []string{"PUT 502", "PUT 412", "GET 200"}; !slices.Equal(f.log, want) {
		t.Errorf("requests %v, want %v", f.log, want)
	}
	if f.obj["description"] != "from the dashboard" {
		t.Errorf("the dashboard edit was overwritten: %v", f.obj)
	}
}

// A conflict on the first attempt is reported without reading the object.
func TestUpdateConflict(t *testing.T) {
	f, r := newFakeAPI(t)
	f.edit(map[string]any{"name": "b", "enabled": true, "order": 5, "tags": []any{"x", "y"}})
	_, diags := update(t, r, renamed(), thingV1())
	if !diags.HasError() || !strings.Contains(diags[0].Detail(), "changed outside Terraform") {
		t.Fatalf("diags = %v, want the conflict", diags)
	}
	if want := []string{"PUT 412"}; !slices.Equal(f.log, want) {
		t.Errorf("requests %v, want %v", f.log, want)
	}
}

// A delete that reached the API before the gateway timed out finds nothing
// on the retry, which is success.
func TestDeleteAppliedBeforeRetry(t *testing.T) {
	f, r := newFakeAPI(t)
	f.intercept = func(method string, n int) (int, bool) {
		if method == http.MethodDelete && n == 1 {
			return http.StatusGatewayTimeout, true
		}
		return 0, false
	}
	ctx := context.Background()
	s := thingSchema(ctx)
	state := thingV1()
	req := resource.DeleteRequest{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	if d := req.State.Set(ctx, &state); d.HasError() {
		t.Fatal(d)
	}
	resp := resource.DeleteResponse{State: req.State}
	r.Delete(ctx, req, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if want := []string{"DELETE 504", "DELETE 404"}; !slices.Equal(f.log, want) {
		t.Errorf("requests %v, want %v", f.log, want)
	}
}

func stringValues(vs ...string) []attr.Value {
	out := make([]attr.Value, len(vs))
	for i, v := range vs {
		out[i] = types.StringValue(v)
	}
	return out
}

// toBody sends the writable attributes that are set, and nothing else.
func TestToBody(t *testing.T) {
	m := thing{
		ID: types.StringValue("r1"), WorkspaceID: types.StringValue("ws"),
		Name: types.StringValue("a"), Description: types.StringNull(),
		Enabled: types.BoolValue(false), Order: types.Int64Unknown(), Weight: types.Float64Value(0.5),
		RuleIDs: types.ListValueMust(types.StringType, stringValues("r3", "r2")),
		Tags:    types.SetValueMust(types.StringType, nil),
		Version: types.Int64Value(1),
	}
	got := toBody(&m, thingSpec.Writable)
	want := map[string]any{
		"name": "a", "enabled": false, "weight": 0.5,
		"rule_ids": []string{"r3", "r2"},
		"tags":     []string{}, // tags = [] is sent, and removes every tag
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("toBody = %#v, want %#v", got, want)
	}
}

func TestFromJSON(t *testing.T) {
	var obj map[string]any
	if err := json.Unmarshal([]byte(`{
		"id": "r1", "workspace_id": "ws", "name": "a", "description": null,
		"enabled": false, "order": 3, "weight": 1.5, "rule_ids": ["r3", "r2"],
		"tags": ["y", "x"], "version": 2, "not_an_attribute": "x"
	}`), &obj); err != nil {
		t.Fatal(err)
	}
	var m thing
	m.Order = types.Int64Unknown()
	fromJSON(&m, obj)
	want := thing{
		ID: types.StringValue("r1"), WorkspaceID: types.StringValue("ws"),
		Name: types.StringValue("a"), Description: types.StringNull(),
		Enabled: types.BoolValue(false), Order: types.Int64Value(3), Weight: types.Float64Value(1.5),
		RuleIDs: types.ListValueMust(types.StringType, stringValues("r3", "r2")),
		Tags:    types.SetValueMust(types.StringType, stringValues("x", "y")),
		Version: types.Int64Value(2),
	}
	if !equalThings(m, want) {
		t.Errorf("fromJSON = %+v\nwant %+v", m, want)
	}

	// Left out, or of the wrong type: null, never unknown.
	m = thing{Order: types.Int64Unknown(), Name: types.StringValue("stale")}
	fromJSON(&m, map[string]any{"id": "r1", "name": 7})
	if !m.Order.IsNull() || !m.Name.IsNull() || !m.Description.IsNull() || !m.RuleIDs.IsNull() {
		t.Errorf("absent or mistyped attributes: %+v, want nulls", m)
	}
}

// The API leaves empty collections out: read back, a configured empty one
// stays empty and anything else is null, so neither plans a change.
func TestFromJSONEmptyCollections(t *testing.T) {
	m := thing{
		Tags:    types.SetValueMust(types.StringType, nil),
		RuleIDs: types.ListNull(types.StringType),
	}
	fromJSON(&m, map[string]any{"rule_ids": []any{}})
	if m.Tags.IsNull() || len(m.Tags.Elements()) != 0 {
		t.Errorf("tags = %v, want the configured empty set", m.Tags)
	}
	if !m.RuleIDs.IsNull() {
		t.Errorf("rule_ids = %v, want null", m.RuleIDs)
	}
}

// equalThings compares as Terraform does: sets in any order.
func equalThings(a, b thing) bool {
	fa, fb := fields(&a), fields(&b)
	for name, v := range fa {
		if !v.Interface().(attr.Value).Equal(fb[name].Interface().(attr.Value)) {
			return false
		}
	}
	return true
}

func importState(t *testing.T, id string) (thing, diag.Diagnostics) {
	t.Helper()
	ctx := context.Background()
	s := thingSchema(ctx)
	resp := resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	(&Resource[thing]{spec: thingSpec}).ImportState(ctx, resource.ImportStateRequest{ID: id}, &resp)
	var got thing
	if !resp.Diagnostics.HasError() {
		if d := resp.State.Get(ctx, &got); d.HasError() {
			t.Fatal(d)
		}
	}
	return got, resp.Diagnostics
}

func TestImportState(t *testing.T) {
	got, diags := importState(t, "ws/r1")
	if diags.HasError() {
		t.Fatal(diags)
	}
	if got.WorkspaceID.ValueString() != "ws" || got.ID.ValueString() != "r1" {
		t.Errorf("imported %+v, want workspace_id ws and id r1", got)
	}

	for _, id := range []string{"r1", "ws/r1/x", ""} {
		_, diags := importState(t, id)
		if !diags.HasError() || !strings.Contains(diags[0].Detail(), "expected <workspace_id>/<id>") {
			t.Errorf("import %q: diags = %v, want the expected format", id, diags)
		}
	}
}

func TestExpandPath(t *testing.T) {
	m := thingV1()
	if p, err := expandPath(thingSpec.ItemPath, &m); err != nil || p != "/management/v1/workspaces/ws/things/r1" {
		t.Errorf("expandPath = %q, %v", p, err)
	}
	m.WorkspaceID = types.StringUnknown()
	if _, err := expandPath(thingSpec.ItemPath, &m); err == nil || err.Error() != "workspace_id is not set" {
		t.Errorf("unknown workspace_id: err = %v", err)
	}
}

func TestIfMatch(t *testing.T) {
	m := thingV1()
	if got := ifMatch(&m); got["If-Match"] != `"1"` {
		t.Errorf("ifMatch = %v, want the quoted version", got)
	}
	m.Version = types.Int64Null()
	if got := ifMatch(&m); got != nil {
		t.Errorf("ifMatch without a version = %v, want none", got)
	}
}

// A create retried after a lost response sends the same Idempotency-Key, so
// the API returns what the first attempt created instead of a second one.
func TestCreateRetriesWithItsKey(t *testing.T) {
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		keys = append(keys, req.Header.Get("Idempotency-Key"))
		if len(keys) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"id": "r1", "workspace_id": "ws", "name": "a", "enabled": true, "order": 5, "version": 1})
	}))
	t.Cleanup(srv.Close)
	r := &Resource[thing]{spec: thingSpec, client: &Client{Endpoint: srv.URL, HTTP: srv.Client()}}

	ctx := context.Background()
	s := thingSchema(ctx)
	null := tftypes.NewValue(s.Type().TerraformType(ctx), nil)
	plan := thingV1()
	plan.ID, plan.Version = types.StringUnknown(), types.Int64Unknown()
	req := resource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: null}}
	if d := req.Plan.Set(ctx, &plan); d.HasError() {
		t.Fatal(d)
	}
	resp := resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: null}}
	r.Create(ctx, req, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if len(keys) != 3 || keys[0] == "" || keys[1] != keys[0] || keys[2] != keys[0] {
		t.Errorf("Idempotency-Keys %q, want one key sent three times", keys)
	}
	var got thing
	if d := resp.State.Get(ctx, &got); d.HasError() {
		t.Fatal(d)
	}
	if got.ID.ValueString() != "r1" {
		t.Errorf("state = %+v", got)
	}
}

// A 404 on read means the object was deleted outside Terraform: it leaves
// the state, so the next plan creates it again.
func TestReadDeletedElsewhere(t *testing.T) {
	f, r := newFakeAPI(t)
	f.obj = nil
	ctx := context.Background()
	s := thingSchema(ctx)
	null := tftypes.NewValue(s.Type().TerraformType(ctx), nil)
	state := thingV1()
	req := resource.ReadRequest{State: tfsdk.State{Schema: s, Raw: null}}
	if d := req.State.Set(ctx, &state); d.HasError() {
		t.Fatal(d)
	}
	resp := resource.ReadResponse{State: req.State}
	r.Read(ctx, req, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Errorf("state kept after a 404: %v", resp.State.Raw)
	}
}
