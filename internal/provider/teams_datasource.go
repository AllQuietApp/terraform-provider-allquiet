// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ datasource.DataSource = &TeamsDataSource{}

func NewTeamsDataSource() datasource.DataSource {
	return &TeamsDataSource{}
}

// TeamsDataSource defines the data source implementation.
type TeamsDataSource struct {
	client *AllQuietAPIClient
}

// TeamsDataSourceModel describes the data source data model.
type TeamsDataSourceModel struct {
	DisplayName     types.String          `tfsdk:"display_name"`
	OrganizationIds types.List            `tfsdk:"organization_ids"`
	Labels          types.List            `tfsdk:"labels"`
	Role            types.String          `tfsdk:"role"`
	Teams           []TeamDataSourceModel `tfsdk:"teams"`
}

func (d *TeamsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_teams"
}

func (d *TeamsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// This description is used by the documentation generator and the language server.
		MarkdownDescription: "The teams the API key can read. Every filter that is set must match; without a filter all of them are listed.",
		Attributes: map[string]schema.Attribute{
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Display name of the team to look up",
				Optional:            true,
			},
			"organization_ids": schema.ListAttribute{
				MarkdownDescription: "Only teams of these organizations. An organization the API key cannot read matches nothing. When not set, the teams of every organization of the API key are listed.",
				Optional:            true,
				ElementType:         types.StringType,
				Validators: []validator.List{
					listvalidator.SizeAtMost(1000),
					listvalidator.ValueStringsAre(GuidValidator("Not a valid GUID")),
				},
			},
			"labels": schema.ListAttribute{
				MarkdownDescription: "Only teams that carry at least one of these labels. The match is exact and case-sensitive. When not set, the labels of a team do not matter.",
				Optional:            true,
				ElementType:         types.StringType,
				Validators: []validator.List{
					listvalidator.SizeAtMost(1000),
					listvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 255)),
				},
			},
			"role": schema.StringAttribute{
				MarkdownDescription: "Only teams in which the user of the API key holds at least this role. An organization API key holds every role in the teams it reaches. When not set, the role does not matter. Possible values are: " + strings.Join(ValidTeamMembershipRoles, ", "),
				Optional:            true,
				Validators:          []validator.String{stringvalidator.OneOf(ValidTeamMembershipRoles...)},
			},
			"teams": schema.ListNestedAttribute{
				MarkdownDescription: "List of teams",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "Team ID",
							Computed:            true,
						},
						"organization_id": schema.StringAttribute{
							MarkdownDescription: teamOrganizationIdDataSourceDescription,
							Computed:            true,
						},
						"display_name": schema.StringAttribute{
							MarkdownDescription: "Display name of the team",
							Computed:            true,
						},
						"time_zone_id": schema.StringAttribute{
							MarkdownDescription: "The timezone id. Find all timezone ids [here](https://allquiet.app/api/public/v1/timezone)",
							Computed:            true,
						},
						"labels": schema.ListAttribute{
							MarkdownDescription: "Labels of the team",
							Computed:            true,
							ElementType:         types.StringType,
							Optional:            true,
						},
						"incident_engagement_report_settings": incidentEngagementReportSettingsDataSourceAttribute(),
						"calendar_publishing_settings":        calendarPublishingSettingsDataSourceAttribute(),
					},
				},
			},
		},
	}
}

func (d *TeamsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*AllQuietAPIClient)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *http.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	d.client = client
}

func (d *TeamsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data TeamsDataSourceModel

	// Read Terraform configuration data into the model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	teams, err := listAll[teamResponse](ctx, d.client, getTeamsUrl(&data), "teams")
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to get team resource, got error: %s", err))
		return
	}

	mapTeamsResponseToDataSourceModel(ctx, teams, &data)

	tflog.Trace(ctx, "read a data source")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func mapTeamsResponseToDataSourceModel(ctx context.Context, teams []teamResponse, data *TeamsDataSourceModel) {
	data.Teams = make([]TeamDataSourceModel, 0, len(teams))

	for _, team := range teams {
		var item TeamDataSourceModel
		mapTeamResponseToDataSourceModel(ctx, &team, &item)
		data.Teams = append(data.Teams, item)
	}
}
