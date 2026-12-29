// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ datasource.DataSource = &OnCallOverridesDataSource{}
var _ datasource.DataSourceWithConfigValidators = &OnCallOverridesDataSource{}

func NewOnCallOverridesDataSource() datasource.DataSource {
	return &OnCallOverridesDataSource{}
}

// OnCallOverridesDataSource defines the data source implementation.
type OnCallOverridesDataSource struct {
	client *AllQuietAPIClient
}

// OnCallOverridesDataSourceModel describes the data source data model.
type OnCallOverridesDataSourceModel struct {
	UserId          types.String                    `tfsdk:"user_id"`
	TeamId          types.String                    `tfsdk:"team_id"`
	NotEndedBefore  types.String                    `tfsdk:"not_ended_before"`
	StartsBefore    types.String                    `tfsdk:"starts_before"`
	OnCallOverrides []OnCallOverrideDataSourceModel `tfsdk:"on_call_overrides"`
}

type OnCallOverrideDataSourceModel struct {
	Id                 types.String `tfsdk:"id"`
	UserId             types.String `tfsdk:"user_id"`
	TeamId             types.String `tfsdk:"team_id"`
	EscalationTier     types.Int64  `tfsdk:"escalation_tier"`
	Type               types.String `tfsdk:"type"`
	Start              types.String `tfsdk:"start"`
	End                types.String `tfsdk:"end"`
	ReplacementUserIds types.List   `tfsdk:"replacement_user_ids"`
}

func (d *OnCallOverridesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_on_call_overrides"
}

func (d *OnCallOverridesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// This description is used by the documentation generator and the language server.
		MarkdownDescription: "The on-call overrides of a user, or of the members of a team. Exactly one of `user_id` and `team_id` must be provided.",
		Attributes: map[string]schema.Attribute{
			"user_id": schema.StringAttribute{
				MarkdownDescription: "ID of the user whose overrides are listed, also those that have ended. Exactly one of `user_id` and `team_id` must be provided.",
				Optional:            true,
			},
			"team_id": schema.StringAttribute{
				MarkdownDescription: "ID of a team. Lists the overrides of its active members that apply to it: those for this team and those for every team of the user. Exactly one of `user_id` and `team_id` must be provided.",
				Optional:            true,
				Validators:          []validator.String{GuidValidator("Not a valid GUID")},
			},
			"not_ended_before": schema.StringAttribute{
				MarkdownDescription: "Only with `team_id`: only overrides that have not ended before this time in UTC, in the form YYYY-MM-DDTHH:MM:SSZ. When not set, the time of the request is used, so overrides that have ended are not listed.",
				Optional:            true,
				Validators:          []validator.String{DateTimeValidator("Not a valid date / time"), stringvalidator.AlsoRequires(path.MatchRoot("team_id"))},
			},
			"starts_before": schema.StringAttribute{
				MarkdownDescription: "Only with `team_id`: only overrides that start before this time in UTC, in the form YYYY-MM-DDTHH:MM:SSZ. When not set, the start of an override does not matter.",
				Optional:            true,
				Validators:          []validator.String{DateTimeValidator("Not a valid date / time"), stringvalidator.AlsoRequires(path.MatchRoot("team_id"))},
			},
			"on_call_overrides": schema.ListNestedAttribute{
				MarkdownDescription: "List of on call overrides",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "On call override ID",
							Computed:            true,
						},
						"user_id": schema.StringAttribute{
							MarkdownDescription: "User ID",
							Computed:            true,
						},
						"team_id": schema.StringAttribute{
							MarkdownDescription: "ID of the team the override is limited to. Empty for an override that applies to every team of the user.",
							Computed:            true,
						},
						"escalation_tier": schema.Int64Attribute{
							MarkdownDescription: "The escalation tier of the team the override applies to, starting with 0 for the first tier. Empty for an override that applies to all tiers.",
							Computed:            true,
						},
						"type": schema.StringAttribute{
							MarkdownDescription: "Type of the override",
							Computed:            true,
						},
						"start": schema.StringAttribute{
							MarkdownDescription: "Start date and time of the override",
							Computed:            true,
						},
						"end": schema.StringAttribute{
							MarkdownDescription: "End date and time of the override",
							Computed:            true,
						},
						"replacement_user_ids": schema.ListAttribute{
							MarkdownDescription: "Replacement user IDs",
							Computed:            true,
							ElementType:         types.StringType,
						},
					},
				},
			},
		},
	}
}

func (d *OnCallOverridesDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return exactlyOneOf("user_id", "team_id")
}

func (d *OnCallOverridesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *OnCallOverridesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OnCallOverridesDataSourceModel

	// Read Terraform configuration data into the model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	onCallOverrides, err := listAll[onCallOverrideDataSourceResponse](ctx, d.client, getOnCallOverridesUrl(&data), "onCallOverrides")
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to get on-call overrides, got error: %s", err))
		return
	}

	mapOnCallOverridesResponseToDataSourceModel(ctx, onCallOverrides, &data)

	tflog.Trace(ctx, "read a data source")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func mapOnCallOverridesResponseToDataSourceModel(ctx context.Context, onCallOverrides []onCallOverrideDataSourceResponse, data *OnCallOverridesDataSourceModel) {
	data.OnCallOverrides = []OnCallOverrideDataSourceModel{}
	for _, onCallOverride := range onCallOverrides {
		data.OnCallOverrides = append(data.OnCallOverrides, OnCallOverrideDataSourceModel{
			Id:                 types.StringValue(onCallOverride.Id),
			UserId:             types.StringValue(onCallOverride.UserId),
			TeamId:             types.StringPointerValue(onCallOverride.TeamId),
			EscalationTier:     types.Int64PointerValue(onCallOverride.EscalationTier),
			Type:               types.StringValue(onCallOverride.Type),
			Start:              types.StringValue(onCallOverride.Start),
			End:                types.StringValue(onCallOverride.End),
			ReplacementUserIds: MapNullableList(ctx, onCallOverride.ReplacementUserIds),
		})
	}
}
