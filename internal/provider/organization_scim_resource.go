package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &OrganizationScim{}
var _ resource.ResourceWithImportState = &OrganizationScim{}

func NewOrganizationScim() resource.Resource {
	return &OrganizationScim{}
}

type OrganizationScim struct {
	client *AllQuietAPIClient
}

type OrganizationScimModel struct {
	Id                                        types.String `tfsdk:"id"`
	OrganizationId                            types.String `tfsdk:"organization_id"`
	AllowPhoneNumberChangeEvenWhenProvisioned types.Bool   `tfsdk:"allow_phone_number_change_even_when_provisioned"`
	RequirePhoneNumberConfirmation            types.Bool   `tfsdk:"require_phone_number_confirmation"`
	BaseUrl                                   types.String `tfsdk:"base_url"`
}

func (r *OrganizationScim) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_scim"
}

func (r *OrganizationScim) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "SCIM user provisioning of an organization: creating the resource switches it on, and its arguments are the settings.\n\n" + ownerTokenNote + "\n\n" +
			"The organization needs an active single sign-on first (`allquiet_organization_single_sign_on` with `status` `Active`); until then All Quiet refuses to switch SCIM on.\n\n" +
			"**Destroy.** SCIM cannot be switched off through the API. Destroying the resource removes it from the state and leaves SCIM on in All Quiet, with a warning.\n\n" +
			"Import the resource with the id of the organization.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id of the organization",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Id of the organization. Declare this resource once per organization.",
				Validators:          []validator.String{GuidValidator("Not a valid GUID")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"allow_phone_number_change_even_when_provisioned": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Whether users may change their phone number themselves although the identity provider provisions them. Defaults to `false`.",
			},
			"require_phone_number_confirmation": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Whether a phone number that the identity provider sets must be confirmed by the user before All Quiet uses it. Defaults to `false`.",
			},
			"base_url": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The SCIM base URL to enter at the identity provider. It is not marked sensitive: it holds the id of the SCIM endpoint, which grants nothing without an API key of the organization.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *OrganizationScim) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *OrganizationScim) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OrganizationScimModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state := r.save(ctx, plan, "SCIM was not switched on", &resp.Diagnostics); state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

func (r *OrganizationScim) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan OrganizationScimModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state := r.save(ctx, plan, "The SCIM settings were not saved", &resp.Diagnostics); state != nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

func (r *OrganizationScim) save(ctx context.Context, plan OrganizationScimModel, failure string, diagnostics *diag.Diagnostics) *OrganizationScimModel {
	setup, err := r.client.SaveScimSetup(ctx, plan.OrganizationId.ValueString(), &scimSetupBody{
		AllowPhoneNumberChangeEvenWhenProvisioned: plan.AllowPhoneNumberChangeEvenWhenProvisioned.ValueBool(),
		RequirePhoneNumberConfirmation:            plan.RequirePhoneNumberConfirmation.ValueBool(),
	})
	if err != nil {
		addOwnerTokenError(diagnostics, failure, err)
		return nil
	}
	return scimSetupState(plan.OrganizationId, setup)
}

func scimSetupState(organizationId types.String, setup *scimSetupResponse) *OrganizationScimModel {
	return &OrganizationScimModel{
		Id:             organizationId,
		OrganizationId: organizationId,
		AllowPhoneNumberChangeEvenWhenProvisioned: types.BoolValue(setup.AllowPhoneNumberChangeEvenWhenProvisioned),
		RequirePhoneNumberConfirmation:            types.BoolValue(setup.RequirePhoneNumberConfirmation),
		BaseUrl:                                   types.StringPointerValue(setup.BaseUrl),
	}
}

func (r *OrganizationScim) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OrganizationScimModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	setup, err := r.client.ReadScimSetup(ctx, state.OrganizationId.ValueString())
	if err != nil {
		addOwnerTokenError(&resp.Diagnostics, "The SCIM settings could not be read", err)
		return
	}
	if !setup.Enabled {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, scimSetupState(state.OrganizationId, setup))...)
}

func (r *OrganizationScim) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning(
		"SCIM stays switched on in All Quiet",
		"SCIM cannot be switched off through the API. The resource left the state; the identity provider can still provision users and groups, and the SCIM settings and the group mapping stay as they are.",
	)
}

func (r *OrganizationScim) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), req.ID)...)
}
