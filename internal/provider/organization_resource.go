package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithConfigure = &Organization{}
var _ resource.ResourceWithImportState = &Organization{}

func NewOrganization() resource.Resource {
	return &Organization{}
}

type Organization struct {
	client *AllQuietAPIClient
}

type OrganizationModel struct {
	Id                 types.String `tfsdk:"id"`
	DisplayName        types.String `tfsdk:"display_name"`
	RootOrganizationId types.String `tfsdk:"root_organization_id"`

	IsRootOrganization          types.Bool   `tfsdk:"is_root_organization"`
	RootOrganizationDisplayName types.String `tfsdk:"root_organization_display_name"`
	BillableUserId              types.String `tfsdk:"billable_user_id"`
	CreatedAt                   types.String `tfsdk:"created_at"`
	UpdatedAt                   types.String `tfsdk:"updated_at"`
}

const (
	organizationRootIdDescription          = "The organization that this one belongs to. Empty for a root organization. Read-only: an organization that Terraform creates belongs to the root organization of the API key, and All Quiet does not move an organization under another one."
	organizationIsRootDescription          = "`true` for a root organization, `false` for a sub-organization"
	organizationRootDisplayNameDescription = "Display name of the organization in `root_organization_id`. Empty for a root organization."
	organizationBillableUserDescription    = "Id of the user who pays for the organization. Empty when the organization has none."
	organizationCreatedAtDescription       = "When the organization was created (RFC3339 format)"
	organizationUpdatedAtDescription       = "When the organization was last changed (RFC3339 format). Not set for an organization that was never changed."
)

func (r *Organization) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization"
}

func (r *Organization) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `A sub-organization of the organization that the API key belongs to. The key must belong to a root organization and must not be limited to teams.

~> **Set the organization of every provider block.** As soon as the first sub-organization exists, the key covers several organizations, and All Quiet refuses to create or change teams, users, services and status pages without an organization. Before you apply the first ` + "`allquiet_organization`" + `, set ` + "`organization_id`" + ` on the provider, and use a second provider with an ` + "`alias`" + ` for the sub-organization, as in the example.

~> **Destroying this resource deletes the organization.** Its teams are kept, but no longer belong to an organization. The root organization can be imported and renamed, but not destroyed.

Creating an organization takes a few seconds longer than other resources, until the API key covers it.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"display_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The display name of the organization",
				Validators:          []validator.String{stringvalidator.LengthBetween(1, 255)},
			},
			"root_organization_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: organizationRootIdDescription,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"is_root_organization": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: organizationIsRootDescription,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"root_organization_display_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: organizationRootDisplayNameDescription,
			},
			"billable_user_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: organizationBillableUserDescription,
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: organizationCreatedAtDescription,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: organizationUpdatedAtDescription,
			},
		},
	}
}

func (r *Organization) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *Organization) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data OrganizationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	organization, err := r.client.CreateOrganization(ctx, data.DisplayName.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create organization, got error: %s", err))
		return
	}
	mapOrganizationResponseToModel(organization, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)

	if err := waitForOrganizationScope(ctx); err != nil {
		resp.Diagnostics.AddError("Client Error", err.Error())
	}
}

func (r *Organization) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data OrganizationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	organization, err := r.client.GetOrganization(ctx, data.Id.ValueString())
	if errors.Is(err, errNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read organization, got error: %s", err))
		return
	}
	mapOrganizationResponseToModel(organization, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *Organization) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data OrganizationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	organization, err := r.client.UpdateOrganization(ctx, data.Id.ValueString(), data.DisplayName.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update organization, got error: %s", err))
		return
	}
	mapOrganizationResponseToModel(organization, &data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *Organization) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data OrganizationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if isRootOrganization(data.RootOrganizationId) {
		resp.Diagnostics.AddError("Root Organization Not Deleted", "The root organization is not deleted by Terraform. To stop managing it, remove it from the state with `terraform state rm`.")
		return
	}

	if err := r.client.DeleteOrganization(ctx, data.Id.ValueString()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete organization, got error: %s", err))
	}
}

// isRootOrganization takes root_organization_id of the state, which All Quiet leaves empty for a root organization.
func isRootOrganization(rootOrganizationId types.String) bool {
	return rootOrganizationId.ValueString() == ""
}

func (r *Organization) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func mapOrganizationResponseToModel(response *organizationResponse, data *OrganizationModel) {
	data.Id = types.StringValue(response.Id)
	data.DisplayName = types.StringValue(response.DisplayName)
	data.RootOrganizationId = types.StringPointerValue(response.RootOrganizationId)
	data.IsRootOrganization = types.BoolValue(response.IsRootOrganization)
	data.RootOrganizationDisplayName = types.StringNull()
	if response.RootOrganization != nil {
		data.RootOrganizationDisplayName = types.StringPointerValue(response.RootOrganization.DisplayName)
	}
	data.BillableUserId = types.StringPointerValue(response.BillableUserId)
	data.CreatedAt = types.StringPointerValue(response.CreatedAt)
	data.UpdatedAt = types.StringPointerValue(response.UpdatedAt)
}
