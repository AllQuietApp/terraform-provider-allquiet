// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ datasource.DataSource = &UserDataSource{}

func NewUserDataSource() datasource.DataSource {
	return &UserDataSource{}
}

// UserDataSource defines the data source implementation.
type UserDataSource struct {
	client *AllQuietAPIClient
}

// UserDataSourceModel describes the data source data model.
type UserDataSourceModel struct {
	Id             types.String `tfsdk:"id"`
	Email          types.String `tfsdk:"email"`
	DisplayName    types.String `tfsdk:"display_name"`
	ScimExternalId types.String `tfsdk:"scim_external_id"`
	PhoneNumber    types.String `tfsdk:"phone_number"`
	TimeZoneId     types.String `tfsdk:"time_zone_id"`
	// ALL-3246 begin
	EmailConfirmed     types.Bool   `tfsdk:"email_confirmed"`
	IsProvisioned      types.Bool   `tfsdk:"is_provisioned"`
	ProvisioningSource types.String `tfsdk:"provisioning_source"`
	// ALL-3246 end

	OnCallReminder     types.Bool `tfsdk:"on_call_reminder"`
	OnCallReminderPush types.Bool `tfsdk:"on_call_reminder_push"`
}

func (d *UserDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (d *UserDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// This description is used by the documentation generator and the language server.
		MarkdownDescription: "User data source",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "User ID",
				Computed:            true,
			},
			"email": schema.StringAttribute{
				MarkdownDescription: "Email address of the user to look up",
				Optional:            true,
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Display name of the user to look up, used when `email` is not set. It must be the whole name, in the same upper and lower case. Only users that your organization provisioned (with Terraform, the Public API or SCIM) are found by name, and the lookup fails when several of them have this name. A display name is not unique and its holder can change it, so the same name can later lead to another user: where the result decides who gets access, a membership or a role for example, look the user up by `email` or use the id.",
				Optional:            true,
			},
			"scim_external_id": schema.StringAttribute{
				MarkdownDescription: "If the user was provisioned by SCIM, this is the SCIM external ID of the user to look up",
				Optional:            true,
			},
			"phone_number": schema.StringAttribute{
				MarkdownDescription: userPhoneNumberReadDescription,
				Computed:            true,
				Sensitive:           true,
			},
			"time_zone_id": schema.StringAttribute{
				MarkdownDescription: userTimeZoneReadDescription,
				Computed:            true,
			},
			// ALL-3246 begin
			"email_confirmed": schema.BoolAttribute{
				MarkdownDescription: userEmailConfirmedDescription,
				Computed:            true,
			},
			"is_provisioned": schema.BoolAttribute{
				MarkdownDescription: userIsProvisionedDescription,
				Computed:            true,
			},
			"provisioning_source": schema.StringAttribute{
				MarkdownDescription: userProvisioningSourceDescription,
				Computed:            true,
			},
			// ALL-3246 end
			"on_call_reminder": schema.BoolAttribute{
				MarkdownDescription: "If true, All Quiet reminds the user by email before an on-call shift starts. Empty when All Quiet does not show the reminders of this user to the API key: it shows them to an organization-wide API key of the organization that provisioned the user and to a personal access token of the user, not for a user who is only a member of the organization.",
				Computed:            true,
			},
			"on_call_reminder_push": schema.BoolAttribute{
				MarkdownDescription: "If true, All Quiet reminds the user with a push notification of the mobile app before an on-call shift starts. Empty when All Quiet does not show the reminders of this user to the API key: it shows them to an organization-wide API key of the organization that provisioned the user and to a personal access token of the user, not for a user who is only a member of the organization.",
				Computed:            true,
			},
		},
	}
}

func (d *UserDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *UserDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data UserDataSourceModel

	// Read Terraform configuration data into the model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	userResponse, err := d.client.GetUserDataSource(ctx, &data, &resp.Diagnostics)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to get user resource, got error: %s", err))
		return
	}

	if userResponse == nil {
		resp.Diagnostics.AddError("Client Error", "Did not find a user with the provided id, email, display name, or scim external id")
		return
	}

	mapUserResponseToDataSourceModel(userResponse, &data)

	tflog.Trace(ctx, "read a data source")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func mapUserResponseToDataSourceModel(userResponse *userDataSourceResponse, data *UserDataSourceModel) {
	data.Id = types.StringValue(userResponse.Id)
	data.Email = types.StringValue(userResponse.Email)
	data.DisplayName = types.StringValue(userResponse.DisplayName)
	data.ScimExternalId = types.StringValue(userResponse.ScimExternalId)
	data.PhoneNumber = types.StringPointerValue(userResponse.PhoneNumber)
	data.TimeZoneId = types.StringPointerValue(userResponse.TimeZoneId)
	// ALL-3246 begin
	data.EmailConfirmed = types.BoolPointerValue(userResponse.EmailConfirmed)
	data.IsProvisioned = types.BoolPointerValue(userResponse.IsProvisioned)
	data.ProvisioningSource = types.StringPointerValue(userResponse.ProvisioningSource)
	// ALL-3246 end
	if userResponse.NotificationSettings != nil {
		data.OnCallReminder = types.BoolValue(userResponse.NotificationSettings.OnCallReminder)
		data.OnCallReminderPush = types.BoolValue(userResponse.NotificationSettings.OnCallReminderPush)
	} else {
		data.OnCallReminder = types.BoolNull()
		data.OnCallReminderPush = types.BoolNull()
	}
}
