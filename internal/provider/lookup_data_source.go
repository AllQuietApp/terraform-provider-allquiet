package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

var _ datasource.DataSourceWithConfigure = &lookupDataSource[OrganizationModel]{}
var _ datasource.DataSourceWithConfigValidators = &lookupDataSource[OrganizationModel]{}

// lookupDataSource reads the configuration into M, lets read complete it and stores the result.
type lookupDataSource[M any] struct {
	name       string
	schema     schema.Schema
	validators []datasource.ConfigValidator
	read       func(ctx context.Context, client *AllQuietAPIClient, data *M) error
	client     *AllQuietAPIClient
}

func (d *lookupDataSource[M]) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + d.name
}

func (d *lookupDataSource[M]) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.schema
}

func (d *lookupDataSource[M]) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return d.validators
}

func (d *lookupDataSource[M]) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*AllQuietAPIClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *AllQuietAPIClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	d.client = client
}

func (d *lookupDataSource[M]) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data M
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := d.read(ctx, d.client, &data); err != nil {
		resp.Diagnostics.AddError("Unable to read the data source", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func exactlyOneOf(attributes ...string) []datasource.ConfigValidator {
	expressions := make([]path.Expression, len(attributes))
	for i, attribute := range attributes {
		expressions[i] = path.MatchRoot(attribute)
	}
	return []datasource.ConfigValidator{datasourcevalidator.ExactlyOneOf(expressions...)}
}

const listPageSize = 100

// listAll reads every page of a list endpoint. itemsName is the property that holds the items.
func listAll[T any](ctx context.Context, client *AllQuietAPIClient, listPath string, itemsName string) ([]T, error) {
	all := []T{}
	for {
		pagePath := AddQueryParam(listPath, "limit", strconv.Itoa(listPageSize))
		pagePath = AddQueryParam(pagePath, "offset", strconv.Itoa(len(all)))
		page, err := getJSON[map[string]json.RawMessage](ctx, client, pagePath)
		if err != nil {
			return nil, err
		}

		var items []T
		if err := json.Unmarshal((*page)[itemsName], &items); err != nil {
			return nil, fmt.Errorf("unexpected answer of %s: %w", listPath, err)
		}
		all = append(all, items...)

		var hasMore bool
		if raw, ok := (*page)["hasMore"]; ok {
			if err := json.Unmarshal(raw, &hasMore); err != nil {
				return nil, fmt.Errorf("unexpected answer of %s: %w", listPath, err)
			}
		}
		if !hasMore || len(items) == 0 {
			return all, nil
		}
	}
}

// findOne returns the only item of a list endpoint that matches.
func findOne[T any](ctx context.Context, client *AllQuietAPIClient, listPath string, itemsName string, wanted string, matches func(T) bool) (*T, error) {
	items, err := listAll[T](ctx, client, listPath, itemsName)
	if err != nil {
		return nil, err
	}

	var found *T
	for i := range items {
		if !matches(items[i]) {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("found more than one %s, look it up by id instead", wanted)
		}
		found = &items[i]
	}
	if found == nil {
		return nil, fmt.Errorf("found no %s", wanted)
	}
	return found, nil
}
