// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package crud

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"reflect"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

// DataSourceSpec is everything the runtime needs about one data source; the
// list is in internal/provider/resources_gen.go.
type DataSourceSpec struct {
	// TypeName is the data source name without the provider prefix.
	TypeName string
	// Path is the lookup path; its {placeholders} are the data source's
	// required arguments, e.g. /management/v1/continents/{code}.
	Path string
	// Items is set for a list data source: the attribute the listed items go
	// in (e.g. rules); the runtime reads every page. Filters are the
	// attributes sent as query parameters when set.
	Items   string
	Filters []string
	Schema  func(context.Context) schema.Schema
}

// DataSource implements datasource.DataSource for model type M (see Resource
// for the field types it supports).
type DataSource[M any] struct {
	spec   DataSourceSpec
	client *Client
}

var _ datasource.DataSourceWithConfigure = (*DataSource[struct{}])(nil)

// NewDataSource returns the data source for spec.
func NewDataSource[M any](spec DataSourceSpec) datasource.DataSource {
	return &DataSource[M]{spec: spec}
}

func (d *DataSource[M]) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.spec.TypeName
}

func (d *DataSource[M]) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.spec.Schema(ctx)
}

func (d *DataSource[M]) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *crud.Client, got %T", req.ProviderData))
		return
	}
	d.client = c
}

func (d *DataSource[M]) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m M
	if resp.Diagnostics.Append(req.Config.Get(ctx, &m)...); resp.Diagnostics.HasError() {
		return
	}
	p, err := expandPath(d.spec.Path, &m)
	if err != nil {
		resp.Diagnostics.AddError("Invalid configuration", err.Error())
		return
	}
	if d.spec.Items != "" {
		d.readList(ctx, p, &m, resp)
		return
	}
	res, err := d.client.Do(ctx, http.MethodGet, p, nil, nil)
	if err != nil {
		d.apiError(resp, err)
		return
	}
	fromJSON(&m, res.Body)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (d *DataSource[M]) apiError(resp *datasource.ReadResponse, err error) {
	summary := "Could not read " + d.spec.TypeName
	var prob *Problem
	if errors.As(err, &prob) && prob.Code != "" {
		summary += ": " + prob.Code
	}
	resp.Diagnostics.AddError(summary, err.Error())
}

// listPageSize is the API's maximum page size.
const listPageSize = 100

// readList fetches every page of a list operation with the configured
// filters, and fills the items attribute and ids.
func (d *DataSource[M]) readList(ctx context.Context, path string, m *M, resp *datasource.ReadResponse) {
	q := url.Values{}
	f := fields(m)
	for _, name := range d.spec.Filters {
		switch v := f[name].Interface().(type) {
		case types.String:
			if !v.IsNull() && !v.IsUnknown() {
				q.Set(name, v.ValueString())
			}
		case types.Bool:
			if !v.IsNull() && !v.IsUnknown() {
				q.Set(name, strconv.FormatBool(v.ValueBool()))
			}
		case types.Set:
			if !v.IsNull() && !v.IsUnknown() {
				for _, s := range stringElements(v.Elements()) {
					q.Add(name, s)
				}
			}
		case types.List:
			if !v.IsNull() && !v.IsUnknown() {
				for _, s := range stringElements(v.Elements()) {
					q.Add(name, s)
				}
			}
		}
	}
	q.Set("page_size", strconv.Itoa(listPageSize))

	var items []any
	ids := []attr.Value{}
	for {
		res, err := d.client.Do(ctx, http.MethodGet, path+"?"+q.Encode(), nil, nil)
		if err != nil {
			d.apiError(resp, err)
			return
		}
		page, _ := res.Body["items"].([]any)
		for _, it := range page {
			items = append(items, it)
			if obj, ok := it.(map[string]any); ok {
				if id, ok := obj["id"].(string); ok {
					ids = append(ids, types.StringValue(id))
				}
			}
		}
		next, _ := res.Body["next_page_token"].(string)
		if next == "" {
			break
		}
		q.Set("page_token", next)
	}

	itemsType := d.spec.Schema(ctx).Attributes[d.spec.Items].GetType()
	tv, err := jsonToTerraform(itemsType.TerraformType(ctx), items)
	if err != nil {
		resp.Diagnostics.AddError("Unexpected API response", err.Error())
		return
	}
	value, err := itemsType.ValueFromTerraform(ctx, tv)
	if err != nil {
		resp.Diagnostics.AddError("Unexpected API response", err.Error())
		return
	}
	if err := setField(f, d.spec.Items, value); err != nil {
		resp.Diagnostics.AddError("Internal error", err.Error())
		return
	}
	if err := setField(f, "ids", types.ListValueMust(types.StringType, ids)); err != nil {
		resp.Diagnostics.AddError("Internal error", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func setField(f map[string]reflect.Value, name string, v attr.Value) error {
	fv, ok := f[name]
	if !ok {
		return fmt.Errorf("model has no %s attribute", name)
	}
	rv := reflect.ValueOf(v)
	if !rv.Type().AssignableTo(fv.Type()) {
		return fmt.Errorf("%s: cannot assign %s to %s", name, rv.Type(), fv.Type())
	}
	fv.Set(rv)
	return nil
}

// jsonToTerraform converts decoded JSON to a value of type t. Absent values
// become nulls, so every attribute of a nested object is set.
func jsonToTerraform(t tftypes.Type, raw any) (tftypes.Value, error) {
	if raw == nil {
		return tftypes.NewValue(t, nil), nil
	}
	switch {
	case t.Is(tftypes.String):
		s, ok := raw.(string)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("want a string, got %T", raw)
		}
		return tftypes.NewValue(t, s), nil
	case t.Is(tftypes.Number):
		n, ok := raw.(float64)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("want a number, got %T", raw)
		}
		return tftypes.NewValue(t, new(big.Float).SetFloat64(n)), nil
	case t.Is(tftypes.Bool):
		b, ok := raw.(bool)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("want a bool, got %T", raw)
		}
		return tftypes.NewValue(t, b), nil
	case t.Is(tftypes.List{}), t.Is(tftypes.Set{}):
		arr, ok := raw.([]any)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("want an array, got %T", raw)
		}
		var elem tftypes.Type
		if l, ok := t.(tftypes.List); ok {
			elem = l.ElementType
		} else {
			elem = t.(tftypes.Set).ElementType
		}
		vals := make([]tftypes.Value, 0, len(arr))
		for _, x := range arr {
			v, err := jsonToTerraform(elem, x)
			if err != nil {
				return tftypes.Value{}, err
			}
			vals = append(vals, v)
		}
		return tftypes.NewValue(t, vals), nil
	case t.Is(tftypes.Object{}):
		obj, ok := raw.(map[string]any)
		if !ok {
			return tftypes.Value{}, fmt.Errorf("want an object, got %T", raw)
		}
		ot := t.(tftypes.Object)
		vals := make(map[string]tftypes.Value, len(ot.AttributeTypes))
		for name, at := range ot.AttributeTypes {
			v, err := jsonToTerraform(at, obj[name])
			if err != nil {
				return tftypes.Value{}, fmt.Errorf("%s: %w", name, err)
			}
			vals[name] = v
		}
		return tftypes.NewValue(t, vals), nil
	}
	return tftypes.Value{}, fmt.Errorf("unsupported type %s", t)
}
