// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package crud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

type thingList struct {
	WorkspaceID types.String `tfsdk:"workspace_id"`
	Name        types.String `tfsdk:"name"`
	Things      types.List   `tfsdk:"things"`
	IDs         types.List   `tfsdk:"ids"`
}

var thingItem = map[string]attr.Type{"id": types.StringType, "name": types.StringType}

func thingListSchema(context.Context) schema.Schema {
	return schema.Schema{Attributes: map[string]schema.Attribute{
		"workspace_id": schema.StringAttribute{Required: true},
		"name":         schema.StringAttribute{Optional: true},
		"things":       schema.ListNestedAttribute{Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{"id": schema.StringAttribute{Computed: true}, "name": schema.StringAttribute{Computed: true}}}},
		"ids":          schema.ListAttribute{Computed: true, ElementType: types.StringType},
	}}
}

// A list data source reads every page, sending its filters with each, and
// returns the items in order with their IDs.
func TestListDataSourceReadsEveryPage(t *testing.T) {
	var queries []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		queries = append(queries, req.URL.Query())
		page := map[string]any{"items": []any{map[string]any{"id": "a", "name": "x"}}, "next_page_token": "p2"}
		if req.URL.Query().Get("page_token") == "p2" {
			page = map[string]any{"items": []any{map[string]any{"id": "b", "name": "x", "extra": true}}}
		}
		json.NewEncoder(w).Encode(page)
	}))
	t.Cleanup(srv.Close)
	d := &DataSource[thingList]{
		spec: DataSourceSpec{TypeName: "things", Path: "/management/v1/workspaces/{workspace_id}/things",
			Items: "things", Filters: []string{"name"}, Schema: thingListSchema},
		client: &Client{Endpoint: srv.URL, HTTP: srv.Client()},
	}

	ctx := context.Background()
	s := thingListSchema(ctx)
	null := tftypes.NewValue(s.Type().TerraformType(ctx), nil)
	cfg := thingList{WorkspaceID: types.StringValue("ws"), Name: types.StringValue("x"),
		Things: types.ListNull(types.ObjectType{AttrTypes: thingItem}), IDs: types.ListNull(types.StringType)}
	in := tfsdk.State{Schema: s, Raw: null}
	if diags := in.Set(ctx, &cfg); diags.HasError() {
		t.Fatal(diags)
	}
	req := datasource.ReadRequest{Config: tfsdk.Config{Schema: s, Raw: in.Raw}}
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: s, Raw: null}}
	d.Read(ctx, req, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if len(queries) != 2 || queries[0].Get("name") != "x" || queries[1].Get("name") != "x" || queries[1].Get("page_token") != "p2" {
		t.Errorf("queries %v, want the filter on both pages and the token on the second", queries)
	}
	var got thingList
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatal(diags)
	}
	if ids := got.IDs.Elements(); len(ids) != 2 || ids[0].(types.String).ValueString() != "a" || ids[1].(types.String).ValueString() != "b" {
		t.Errorf("ids = %v", got.IDs)
	}
	if len(got.Things.Elements()) != 2 {
		t.Errorf("things = %v", got.Things)
	}
}
