package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Attributes of resources that the API never returns.
var neverReturnedAttributes = []string{
	"auth_token",
	"basic_authentication_password",
	"bearer_authentication_token",
	"bot_token",
	"installation_id",
	"password_protection_password",
	"slash_command_token",
	"token",
	"webhook_secret",
}

// managedDataSource describes a data source that offers what the resource of the same name manages.
type managedDataSource[M any, R any] struct {
	resource resource.Resource
	name     string
	noun     string
	// itemsName is the property of the list endpoint that holds the items.
	itemsName string
	// filters maps the attributes that narrow down a display name to the query parameters of the list endpoint.
	filters  map[string]string
	filtered func(data *M) map[string]types.String
	lookup   func(data *M) (id types.String, displayName types.String)
	listPath string
	get      func(client *AllQuietAPIClient, ctx context.Context, id string) (*R, error)
	named    func(response R) (id string, displayName string)
	write    func(ctx context.Context, response *R, data *M)
	// more holds what the data source shows beyond the attributes of the resource.
	more map[string]schema.Attribute
}

func (d managedDataSource[M, R]) create() datasource.DataSource {
	attributes := attributesOfResource(d.resource)
	attributes["id"] = schema.StringAttribute{
		MarkdownDescription: fmt.Sprintf("Id of the %s to look up. Provide either `id` or `display_name`.", d.noun),
		Optional:            true,
		Computed:            true,
	}
	attributes["display_name"] = schema.StringAttribute{
		MarkdownDescription: fmt.Sprintf("Display name of the %s to look up. Fails when more than one has this name.", d.noun),
		Optional:            true,
		Computed:            true,
	}
	for name, attribute := range d.more {
		attributes[name] = attribute
	}
	for name := range d.filters {
		attributes[name] = schema.StringAttribute{
			MarkdownDescription: strings.TrimSuffix(attributes[name].GetMarkdownDescription(), ".") + ". Narrows down `display_name` when it is set.",
			Optional:            true,
			Computed:            true,
		}
	}

	return &lookupDataSource[M]{
		name:       d.name,
		validators: exactlyOneOf("id", "display_name"),
		schema: schema.Schema{
			MarkdownDescription: fmt.Sprintf("Looks up one %s by its id or display name", d.noun),
			Attributes:          attributes,
		},
		read: d.read,
	}
}

func (d managedDataSource[M, R]) read(ctx context.Context, client *AllQuietAPIClient, data *M) error {
	id, displayName := d.lookup(data)
	if id.IsNull() {
		listPath := AddQueryParam(d.listPath, "displayName", displayName.ValueString())
		if d.filtered != nil {
			for name, value := range d.filtered(data) {
				if !value.IsNull() {
					listPath = AddQueryParam(listPath, d.filters[name], value.ValueString())
				}
			}
		}
		found, err := findOne(ctx, client, listPath, d.itemsName,
			fmt.Sprintf("%s with the display name %q", d.noun, displayName.ValueString()),
			func(response R) bool {
				_, name := d.named(response)
				return name == displayName.ValueString()
			})
		if err != nil {
			return err
		}
		foundId, _ := d.named(*found)
		id = types.StringValue(foundId)
	}

	response, err := d.get(client, ctx, id.ValueString())
	if err != nil {
		return err
	}
	d.write(ctx, response, data)
	return nil
}

func attributesOfResource(managed resource.Resource) map[string]schema.Attribute {
	var response resource.SchemaResponse
	managed.Schema(context.Background(), resource.SchemaRequest{}, &response)
	return readOnlyAttributes(response.Schema.Attributes)
}

func readOnlyAttributes(attributes map[string]resourceschema.Attribute) map[string]schema.Attribute {
	result := make(map[string]schema.Attribute, len(attributes))
	for name, attribute := range attributes {
		description := attribute.GetMarkdownDescription()
		if slices.Contains(neverReturnedAttributes, name) {
			description = "Always empty, because All Quiet does not return it."
		}
		result[name] = readOnlyAttribute(name, attribute, description)
	}
	return result
}

func readOnlyAttribute(name string, attribute resourceschema.Attribute, description string) schema.Attribute {
	switch typed := attribute.(type) {
	case resourceschema.StringAttribute:
		return schema.StringAttribute{Computed: true, MarkdownDescription: description, Sensitive: typed.Sensitive}
	case resourceschema.BoolAttribute:
		return schema.BoolAttribute{Computed: true, MarkdownDescription: description, Sensitive: typed.Sensitive}
	case resourceschema.Int64Attribute:
		return schema.Int64Attribute{Computed: true, MarkdownDescription: description, Sensitive: typed.Sensitive}
	case resourceschema.ListAttribute:
		return schema.ListAttribute{Computed: true, MarkdownDescription: description, Sensitive: typed.Sensitive, ElementType: typed.ElementType}
	case resourceschema.MapAttribute:
		return schema.MapAttribute{Computed: true, MarkdownDescription: description, Sensitive: typed.Sensitive, ElementType: typed.ElementType}
	case resourceschema.SingleNestedAttribute:
		return schema.SingleNestedAttribute{Computed: true, MarkdownDescription: description, Sensitive: typed.Sensitive, Attributes: readOnlyAttributes(typed.Attributes)}
	case resourceschema.ListNestedAttribute:
		return schema.ListNestedAttribute{Computed: true, MarkdownDescription: description, Sensitive: typed.Sensitive, NestedObject: schema.NestedAttributeObject{Attributes: readOnlyAttributes(typed.NestedObject.Attributes)}}
	default:
		panic(fmt.Sprintf("the attribute %s has the type %T, which data sources do not support yet", name, attribute))
	}
}
