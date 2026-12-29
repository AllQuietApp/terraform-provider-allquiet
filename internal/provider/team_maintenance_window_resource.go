package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &TeamMaintenanceWindow{}
var _ resource.ResourceWithImportState = &TeamMaintenanceWindow{}

func NewTeamMaintenanceWindow() resource.Resource {
	return &TeamMaintenanceWindow{}
}

type TeamMaintenanceWindow struct {
	client *AllQuietAPIClient
}

type TeamMaintenanceWindowModel struct {
	Id             types.String `tfsdk:"id"`
	TeamId         types.String `tfsdk:"team_id"`
	Type           types.String `tfsdk:"type"`
	Start          types.String `tfsdk:"start"`
	End            types.String `tfsdk:"end"`
	EscalationTier types.Int64  `tfsdk:"escalation_tier"`
}

func (r *TeamMaintenanceWindow) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team_maintenance_window"
}

func (r *TeamMaintenanceWindow) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A window during which a team is in maintenance or muted. The API key needs the permission to update the team. Deleting a window that is running ends it.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"team_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Id of the team the window applies to. All Quiet does not move a window to another team, so another team replaces the window.",
				Validators:          []validator.String{GuidValidator("Not a valid GUID")},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Type of the window. Possible values are: " + strings.Join(ValidMaintenanceWindowTypes, ", "),
				Validators:          []validator.String{stringvalidator.OneOf(ValidMaintenanceWindowTypes...)},
			},
			"start": schema.StringAttribute{
				Required:    true,
				Description: "Start of the window in UTC, in the form YYYY-MM-DDTHH:MM:SSZ, for example 2035-01-13T22:00:00Z. It must lie before `end` and at most two years ahead. All Quiet refuses to change the start of a window that is already running.",
				Validators:  []validator.String{DateTimeWithFractionValidator("Not a valid date / time", fractionDigitsOfOverridesAndMaintenanceWindows)},
			},
			"end": schema.StringAttribute{
				Required:    true,
				Description: "End of the window in UTC, in the form YYYY-MM-DDTHH:MM:SSZ, for example 2035-01-14T02:00:00Z. It must lie at most two years ahead, and the end of a window that is already running must lie in the future.",
				Validators:  []validator.String{DateTimeWithFractionValidator("Not a valid date / time", fractionDigitsOfOverridesAndMaintenanceWindows)},
			},
			"escalation_tier": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "The escalation tier of the team the window applies to, starting with 0 for the first tier. When not set, the window applies to the whole team, and removing the attribute from the configuration changes the window to that.",
				Validators:          []validator.Int64{int64validator.Between(0, 99)},
			},
		},
	}
}

func (r *TeamMaintenanceWindow) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*AllQuietAPIClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *AllQuietAPIClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

func (r *TeamMaintenanceWindow) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data TeamMaintenanceWindowModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	window, err := r.client.CreateTeamMaintenanceWindowResource(ctx, &data)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create team maintenance window resource, got error: %s", err))
		return
	}

	mapTeamMaintenanceWindowResponseToModel(window, &data)
	tflog.Trace(ctx, "created team maintenance window resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *TeamMaintenanceWindow) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data TeamMaintenanceWindowModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	window, err := r.client.GetTeamMaintenanceWindowResource(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to get team maintenance window resource, got error: %s", err))
		return
	}

	mapTeamMaintenanceWindowResponseToModel(window, &data)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *TeamMaintenanceWindow) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data TeamMaintenanceWindowModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	window, err := r.client.UpdateTeamMaintenanceWindowResource(ctx, data.Id.ValueString(), &data)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update team maintenance window resource, got error: %s", err))
		return
	}

	mapTeamMaintenanceWindowResponseToModel(window, &data)
	tflog.Trace(ctx, "updated team maintenance window resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *TeamMaintenanceWindow) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data TeamMaintenanceWindowModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeleteTeamMaintenanceWindowResource(ctx, data.Id.ValueString()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete team maintenance window resource, got error: %s", err))
		return
	}

	tflog.Trace(ctx, "deleted team maintenance window resource")
}

func (r *TeamMaintenanceWindow) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func mapTeamMaintenanceWindowResponseToModel(response *teamMaintenanceWindowResponse, data *TeamMaintenanceWindowModel) {
	data.Id = types.StringValue(response.Id)
	data.TeamId = types.StringValue(response.TeamId)
	data.Type = types.StringPointerValue(response.Type)
	data.Start = types.StringPointerValue(response.Start)
	data.End = types.StringPointerValue(response.End)
	data.EscalationTier = types.Int64PointerValue(response.EscalationTier)
}
