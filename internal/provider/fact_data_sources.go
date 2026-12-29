package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func readOnlyString(description string) schema.StringAttribute {
	return schema.StringAttribute{Computed: true, MarkdownDescription: description}
}

func readOnlyList(description string, attributes map[string]schema.Attribute) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{Computed: true, MarkdownDescription: description, NestedObject: schema.NestedAttributeObject{Attributes: attributes}}
}

type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

type IntegrationTypeModel struct {
	Id                                string  `tfsdk:"id" json:"id"`
	DisplayName                       string  `tfsdk:"display_name" json:"displayName"`
	Category                          *string `tfsdk:"category" json:"category"`
	CreatedThroughOutboundIntegration bool    `tfsdk:"created_through_outbound_integration" json:"createdThroughOutboundIntegration"`
	SettingsBlock                     *string `tfsdk:"settings_block" json:"settingsBlock"`
}

type IntegrationTypesModel struct {
	Category         types.String           `tfsdk:"category"`
	ExcludedCategory types.String           `tfsdk:"excluded_category"`
	Types            []IntegrationTypeModel `tfsdk:"types"`
}

func readIntegrationTypes(ctx context.Context, client *AllQuietAPIClient, data *IntegrationTypesModel) error {
	typesPath := "/inbound-integration/types"
	if !data.Category.IsNull() {
		typesPath = AddQueryParam(typesPath, "category", data.Category.ValueString())
	}
	if !data.ExcludedCategory.IsNull() {
		typesPath = AddQueryParam(typesPath, "excludedCategory", data.ExcludedCategory.ValueString())
	}

	response, err := getJSON[itemsResponse[IntegrationTypeModel]](ctx, client, typesPath)
	if err != nil {
		return err
	}
	data.Types = response.Items
	for i := range data.Types {
		data.Types[i].SettingsBlock = integrationSettingsBlockName(data.Types[i].SettingsBlock)
	}
	return nil
}

func NewIntegrationTypesDataSource() datasource.DataSource {
	return &lookupDataSource[IntegrationTypesModel]{
		name: "integration_types",
		validators: []datasource.ConfigValidator{
			datasourcevalidator.Conflicting(path.MatchRoot("category"), path.MatchRoot("excluded_category")),
		},
		schema: schema.Schema{
			MarkdownDescription: "The types that `allquiet_integration` supports",
			Attributes: map[string]schema.Attribute{
				"category": schema.StringAttribute{
					Optional:            true,
					MarkdownDescription: "Lists only the types of this category, for example `CallRoutingNumber`. Left out, the types of every category and those without category are listed.",
				},
				"excluded_category": schema.StringAttribute{
					Optional:            true,
					MarkdownDescription: "Leaves the types of this category out. Cannot be combined with `category`. Left out, no type is left out.",
				},
				"types": readOnlyList("List of types", map[string]schema.Attribute{
					"id":           readOnlyString("The value for `type` of `allquiet_integration`"),
					"display_name": readOnlyString("Display name of the type"),
					"category":     readOnlyString("The category of the type, for example `CallRoutingNumber`. Not set for a type without category."),
					"created_through_outbound_integration": schema.BoolAttribute{
						Computed:            true,
						MarkdownDescription: "`true` for a type whose integrations come into being when the outbound integration of the same tool is connected",
					},
					"settings_block": readOnlyString("The block of `integration_settings` of `allquiet_integration` that holds the settings of the type, for example `http_monitoring`. Not set for a type without settings of its own."),
				}),
			},
		},
		read: readIntegrationTypes,
	}
}

type OutboundIntegrationTypeModel struct {
	Id               string  `tfsdk:"id" json:"id"`
	DisplayName      string  `tfsdk:"display_name" json:"displayName"`
	ConnectionMethod *string `tfsdk:"connection_method" json:"connectionMethod"`
}

type OutboundIntegrationTypesModel struct {
	Types []OutboundIntegrationTypeModel `tfsdk:"types"`
}

func NewOutboundIntegrationTypesDataSource() datasource.DataSource {
	return &lookupDataSource[OutboundIntegrationTypesModel]{
		name: "outbound_integration_types",
		schema: schema.Schema{
			MarkdownDescription: "The types that `allquiet_outbound_integration` supports",
			Attributes: map[string]schema.Attribute{
				"types": readOnlyList("List of types", map[string]schema.Attribute{
					"id":                readOnlyString("The value for `type` of `allquiet_outbound_integration`"),
					"display_name":      readOnlyString("Display name of the type"),
					"connection_method": readOnlyString("How an integration of this type is connected to the other service, for example `OAuth`"),
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *OutboundIntegrationTypesModel) error {
			response, err := getJSON[itemsResponse[OutboundIntegrationTypeModel]](ctx, client, "/outbound-integration/types")
			if err != nil {
				return err
			}
			data.Types = response.Items
			return nil
		},
	}
}

type TimeZoneModel struct {
	Id          string `tfsdk:"id" json:"id"`
	DisplayName string `tfsdk:"display_name" json:"displayName"`
	UtcOffset   string `tfsdk:"utc_offset" json:"utcOffset"`
}

type TimeZonesModel struct {
	TimeZones []TimeZoneModel `tfsdk:"time_zones"`
}

func NewTimeZonesDataSource() datasource.DataSource {
	return &lookupDataSource[TimeZonesModel]{
		name: "time_zones",
		schema: schema.Schema{
			MarkdownDescription: "The time zones that All Quiet supports",
			Attributes: map[string]schema.Attribute{
				"time_zones": readOnlyList("List of time zones", map[string]schema.Attribute{
					"id":           readOnlyString("The value for `time_zone_id` of teams, users and status pages"),
					"display_name": readOnlyString("Display name of the time zone"),
					"utc_offset":   readOnlyString("Offset of the standard time to UTC, for example `01:00:00`"),
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *TimeZonesModel) error {
			response, err := getJSON[itemsResponse[TimeZoneModel]](ctx, client, "/timezone")
			if err != nil {
				return err
			}
			data.TimeZones = response.Items
			return nil
		},
	}
}

type IpAddressesModel struct {
	IpAddresses []string `tfsdk:"ip_addresses" json:"ips"`
}

func NewIpAddressesDataSource() datasource.DataSource {
	return &lookupDataSource[IpAddressesModel]{
		name: "ip_addresses",
		schema: schema.Schema{
			MarkdownDescription: "The IP addresses that All Quiet sends requests from, for example to allow them in a firewall",
			Attributes: map[string]schema.Attribute{
				"ip_addresses": schema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "List of IP addresses"},
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *IpAddressesModel) error {
			response, err := getJSON[IpAddressesModel](ctx, client, "/metadata/ips")
			if err != nil {
				return err
			}
			*data = *response
			return nil
		},
	}
}

type ApiKeyOrganizationModel struct {
	Id          string `tfsdk:"id" json:"id"`
	DisplayName string `tfsdk:"display_name" json:"displayName"`
}

type ApiKeyTeamModel struct {
	Id             string  `tfsdk:"id" json:"id"`
	DisplayName    string  `tfsdk:"display_name" json:"displayName"`
	OrganizationId *string `tfsdk:"organization_id" json:"organizationId"`
}

type ApiKeyPermissionsModel struct {
	Resource    string   `tfsdk:"resource" json:"resource"`
	Permissions []string `tfsdk:"permissions" json:"permissions"`
}

type ApiKeyModel struct {
	IsUnrestricted                *bool                     `tfsdk:"is_unrestricted" json:"isUnrestricted"`
	HasOrganizationWideTeamAccess *bool                     `tfsdk:"has_organization_wide_team_access" json:"hasOrganizationWideTeamAccess"`
	Organizations                 []ApiKeyOrganizationModel `tfsdk:"organizations" json:"allowedOrganizations"`
	Teams                         []ApiKeyTeamModel         `tfsdk:"teams" json:"effectiveTeams"`
	Permissions                   []ApiKeyPermissionsModel  `tfsdk:"permissions" json:"resourceScopes"`
}

func NewApiKeyDataSource() datasource.DataSource {
	return &lookupDataSource[ApiKeyModel]{
		name: "api_key",
		schema: schema.Schema{
			MarkdownDescription: "What the API key of the provider may access. The key itself is not part of it.",
			Attributes: map[string]schema.Attribute{
				"is_unrestricted":                   schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the key has every permission in its organizations"},
				"has_organization_wide_team_access": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the key may access every team of its organizations. `teams` is empty then."},
				"organizations": readOnlyList("The organizations that the key covers", map[string]schema.Attribute{
					"id":           readOnlyString("Organization ID"),
					"display_name": readOnlyString("Display name of the organization"),
				}),
				"teams": readOnlyList("The teams that the key is limited to", map[string]schema.Attribute{
					"id":              readOnlyString("Team ID"),
					"display_name":    readOnlyString("Display name of the team"),
					"organization_id": readOnlyString("ID of the organization that the team belongs to"),
				}),
				"permissions": readOnlyList("The permissions of the key per resource of the API", map[string]schema.Attribute{
					"resource":    readOnlyString("Name of the resource"),
					"permissions": schema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Allowed actions, for example `get`, `list` or `create`"},
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *ApiKeyModel) error {
			response, err := getJSON[ApiKeyModel](ctx, client, "/auth/me")
			if err != nil {
				return err
			}
			*data = *response
			return nil
		},
	}
}
