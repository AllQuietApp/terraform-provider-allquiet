package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &ServiceMaintenance{}
var _ resource.ResourceWithImportState = &ServiceMaintenance{}

func NewServiceMaintenance() resource.Resource {
	return &ServiceMaintenance{}
}

type ServiceMaintenance struct {
	client *AllQuietAPIClient
}

type ServiceMaintenanceModel struct {
	Id                types.String `tfsdk:"id"`
	DisplayName       types.String `tfsdk:"display_name"`
	PublicDescription types.String `tfsdk:"public_description"`
	ServiceIds        types.List   `tfsdk:"service_ids"`
	Start             types.String `tfsdk:"start"`
	End               types.String `tfsdk:"end"`
	TimeZoneId        types.String `tfsdk:"time_zone_id"`
}

func (r *ServiceMaintenance) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_maintenance"
}

func (r *ServiceMaintenance) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The `service_maintenance` resource represents a maintenance of one or more services, as it is shown on the status pages of these services.\n\n" +
			"~> **Applying a maintenance notifies the subscribers of the status pages.** They get a message when a maintenance that starts in the future is created, when its start or end changes, when it starts, when it ends, and when it is deleted before its end. " +
			"This includes `terraform destroy`. A change to another attribute sends no message.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The title of the maintenance. It is shown on the status page.",
				Validators:          []validator.String{stringvalidator.LengthBetween(1, 1920)},
			},
			"public_description": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The message to the visitors and subscribers of the status page.",
				Validators:          []validator.String{stringvalidator.LengthAtMost(10000)},
			},
			"service_ids": schema.ListAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The ids of the services that the maintenance affects.",
				Validators:          []validator.List{listvalidator.ValueStringsAre(GuidValidator("Not a valid GUID"))},
			},
			"start": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Start of the maintenance in UTC, in the form `YYYY-MM-DDTHH:MM:SSZ` without fractions of a second, for example `2035-01-13T22:00:00Z`.",
				Validators:          []validator.String{DateTimeValidator("Not a valid date")},
			},
			"end": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "End of the maintenance in UTC, in the form `YYYY-MM-DDTHH:MM:SSZ` without fractions of a second, for example `2035-01-14T02:00:00Z`.",
				Validators:          []validator.String{DateTimeValidator("Not a valid date")},
			},
			"time_zone_id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The time zone in which the period is shown, for example `Europe/Berlin`. `UTC` when a maintenance is created without one. It does not change the meaning of `start` and `end`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *ServiceMaintenance) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ServiceMaintenance) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ServiceMaintenanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	response, err := r.client.CreateServiceMaintenance(ctx, &data)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create service maintenance, got error: %s", err))
		return
	}

	mapServiceMaintenanceResponseToModel(ctx, response, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ServiceMaintenance) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ServiceMaintenanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	response, err := r.client.GetServiceMaintenance(ctx, data.Id.ValueString())
	if errors.Is(err, errNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read service maintenance, got error: %s", err))
		return
	}

	mapServiceMaintenanceResponseToModel(ctx, response, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ServiceMaintenance) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data ServiceMaintenanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	response, err := r.client.UpdateServiceMaintenance(ctx, data.Id.ValueString(), &data)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update service maintenance, got error: %s", err))
		return
	}

	mapServiceMaintenanceResponseToModel(ctx, response, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ServiceMaintenance) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ServiceMaintenanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.DeleteServiceMaintenance(ctx, data.Id.ValueString()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete service maintenance, got error: %s", err))
	}
}

func (r *ServiceMaintenance) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func mapServiceMaintenanceResponseToModel(ctx context.Context, response *serviceMaintenanceResponse, data *ServiceMaintenanceModel) {
	data.Id = types.StringValue(response.Id)
	data.DisplayName = types.StringValue(response.DisplayName)
	data.PublicDescription = types.StringPointerValue(response.PublicDescription)
	data.ServiceIds = MapNullableList(ctx, response.ServiceIds)
	data.Start = types.StringPointerValue(response.Start)
	data.End = types.StringPointerValue(response.End)
	data.TimeZoneId = types.StringPointerValue(response.TimeZoneId)
}
