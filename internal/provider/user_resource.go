// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &User{}
var _ resource.ResourceWithImportState = &User{}
var _ resource.ResourceWithValidateConfig = &User{}
var _ resource.ResourceWithModifyPlan = &User{}

const userIncidentNotificationSettingsRemovalMessage = "incident_notification_settings on allquiet_user has been removed. " +
	"Use the dedicated allquiet_user_incident_notification_settings resource instead. " +
	"See https://registry.terraform.io/providers/AllQuietApp/allquiet/latest/docs/resources/user_incident_notification_settings " +
	"for an example."

const userPhoneNumberRemovalMessage = "phone_number on allquiet_user has been removed. " +
	"It is now part of the dedicated allquiet_user_incident_notification_settings resource so SMS and voice notifications " +
	"stay aligned with notification preferences. " +
	"See https://registry.terraform.io/providers/AllQuietApp/allquiet/latest/docs/resources/user_incident_notification_settings " +
	"for an example."

func NewUser() resource.Resource {
	return &User{}
}

type User struct {
	client *AllQuietAPIClient
}

type UserModel struct {
	Id                                    types.String                       `tfsdk:"id"`
	DisplayName                           types.String                       `tfsdk:"display_name"`
	Email                                 types.String                       `tfsdk:"email"`
	UserName                              types.String                       `tfsdk:"user_name"`
	CalendarPublishingSettings            types.Object                       `tfsdk:"calendar_publishing_settings"`
	PhoneNumber                           types.String                       `tfsdk:"phone_number"`
	TimeZoneId                            types.String                       `tfsdk:"time_zone_id"`
	DisableWeeklyIncidentEngagementReport types.Bool                         `tfsdk:"disable_weekly_incident_engagement_report"`
	IncidentNotificationSettings          *IncidentNotificationSettingsModel `tfsdk:"incident_notification_settings"`
	// ALL-3246 begin
	EmailConfirmed     types.Bool   `tfsdk:"email_confirmed"`
	IsProvisioned      types.Bool   `tfsdk:"is_provisioned"`
	ProvisioningSource types.String `tfsdk:"provisioning_source"`
	// ALL-3246 end
	OnCallReminder     types.Bool `tfsdk:"on_call_reminder"`
	OnCallReminderPush types.Bool `tfsdk:"on_call_reminder_push"`
}

const userOnCallReminderLeftOutDescription = " If you leave this out, a new user gets the reminder and an existing user keeps what is stored, including a choice the user made in the web app or the mobile app. Removing the attribute from the configuration therefore keeps the stored value as well. All Quiet shows and accepts the reminders only for a user that the organization of the API key provisioned, and for the own user of a personal access token. For any other user, for example one who is only a member of the organization, the attribute stays empty while it is left out, and a configured value fails the apply with the reason of All Quiet."

// UseStateForUnknown does nothing while the state holds no value, which is the case when All Quiet does not show
// the reminders to the API key. Terraform would then plan a left-out reminder as unknown with every other change.
type onCallReminderStaysEmptyWhileNoneIsShown struct{}

func (onCallReminderStaysEmptyWhileNoneIsShown) Description(_ context.Context) string {
	return "Left out, a reminder that All Quiet does not show stays empty."
}

func (m onCallReminderStaysEmptyWhileNoneIsShown) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (onCallReminderStaysEmptyWhileNoneIsShown) PlanModifyBool(_ context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	userIsBeingCreated := req.State.Raw.IsNull()
	if userIsBeingCreated || !req.ConfigValue.IsNull() || !resp.PlanValue.IsUnknown() || !req.StateValue.IsNull() {
		return
	}

	resp.PlanValue = types.BoolNull()
}

func userOnCallReminderSchemaAttribute(description string) schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: description + userOnCallReminderLeftOutDescription,
		Optional:            true,
		Computed:            true,
		PlanModifiers: []planmodifier.Bool{
			boolplanmodifier.UseStateForUnknown(),
			onCallReminderStaysEmptyWhileNoneIsShown{},
		},
	}
}

// A left-out reminder is planned with the value of the state. Sending that value would overwrite a choice the user
// made after the last refresh, so the request holds only what the configuration names.
func keepOnlyTheConfiguredOnCallReminders(ctx context.Context, config tfsdk.Config, plan *UserModel) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	var onCallReminder, onCallReminderPush types.Bool
	diagnostics.Append(config.GetAttribute(ctx, path.Root("on_call_reminder"), &onCallReminder)...)
	diagnostics.Append(config.GetAttribute(ctx, path.Root("on_call_reminder_push"), &onCallReminderPush)...)
	if diagnostics.HasError() {
		return diagnostics
	}
	if onCallReminder.IsNull() {
		plan.OnCallReminder = types.BoolNull()
	}
	if onCallReminderPush.IsNull() {
		plan.OnCallReminderPush = types.BoolNull()
	}
	return diagnostics
}

func mapUserOnCallRemindersResponseToModel(response *userOnCallRemindersResponse, data *UserModel) {
	if response == nil {
		data.OnCallReminder = types.BoolNull()
		data.OnCallReminderPush = types.BoolNull()
		return
	}
	data.OnCallReminder = types.BoolValue(response.OnCallReminder)
	data.OnCallReminderPush = types.BoolValue(response.OnCallReminderPush)
}

type IncidentNotificationSettingsModel struct {
	ShouldSendSMS types.Bool  `tfsdk:"should_send_sms"`
	DelayInMinSMS types.Int64 `tfsdk:"delay_in_min_sms"`
	SeveritiesSMS types.List  `tfsdk:"severities_sms"`

	ShouldCallVoice types.Bool  `tfsdk:"should_call_voice"`
	DelayInMinVoice types.Int64 `tfsdk:"delay_in_min_voice"`
	SeveritiesVoice types.List  `tfsdk:"severities_voice"`

	ShouldSendPush types.Bool  `tfsdk:"should_send_push"`
	DelayInMinPush types.Int64 `tfsdk:"delay_in_min_push"`
	SeveritiesPush types.List  `tfsdk:"severities_push"`

	ShouldSendEmail types.Bool  `tfsdk:"should_send_email"`
	DelayInMinEmail types.Int64 `tfsdk:"delay_in_min_email"`
	SeveritiesEmail types.List  `tfsdk:"severities_email"`

	DisabledIntentsEmail types.List `tfsdk:"disabled_intents_email"`
	DisabledIntentsVoice types.List `tfsdk:"disabled_intents_voice"`
	DisabledIntentsPush  types.List `tfsdk:"disabled_intents_push"`
	DisabledIntentsSMS   types.List `tfsdk:"disabled_intents_sms"`
}

func (r *User) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (r *User) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// This description is used by the documentation generator and the language server.
		MarkdownDescription: "The user resource represents a user in All Quiet. Users can be members of users and receive notifications for incidents." + userManagedWithDescription,

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "The display name of the user",
				Required:            true,
				Sensitive:           true,
			},
			"email": schema.StringAttribute{
				MarkdownDescription: "The email of the user",
				Required:            true,
				Validators: []validator.String{stringvalidator.RegexMatches(
					regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`),
					"must contain email matching the pattern '^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\\.[a-zA-Z]{2,}$'",
				)},
				Sensitive: true,
			},
			"user_name": schema.StringAttribute{
				MarkdownDescription: "The user name. When not set, All Quiet chooses it. It can only be set when the user is created.",
				Optional:            true,
				Computed:            true,
				Sensitive:           true,
				Validators:          []validator.String{stringvalidator.LengthBetween(1, 100)},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"calendar_publishing_settings": calendarPublishingSettingsSchemaAttribute(),
			"phone_number": schema.StringAttribute{
				MarkdownDescription: "Deprecated: this attribute has moved to the dedicated `allquiet_user_incident_notification_settings` resource. " +
					"Setting it on `allquiet_user` is no longer supported and will result in a plan-time error. " +
					"Existing data on the backend is preserved when you remove this attribute.",
				DeprecationMessage: "Use the phone_number attribute on allquiet_user_incident_notification_settings instead.",
				Optional:           true,
				Validators: []validator.String{stringvalidator.RegexMatches(
					regexp.MustCompile(`^\+\d+$`),
					"must contain phone number in international format matching the pattern '^\\+\\d+$'",
				)},
				Sensitive: true,
			},
			"time_zone_id": schema.StringAttribute{
				MarkdownDescription: "The timezone id, defaults to 'UTC' if not provided. Find all timezone ids [here](https://allquiet.app/api/public/v1/timezone)",
				Optional:            true,
				Default:             stringdefault.StaticString("UTC"),
				Computed:            true,
			},
			"disable_weekly_incident_engagement_report": schema.BoolAttribute{
				MarkdownDescription: "When true, the user will not receive the weekly incident engagement summary by email.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			// ALL-3246 begin
			"email_confirmed": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: userEmailConfirmedDescription,
			},
			"is_provisioned": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: userIsProvisionedDescription,
			},
			"provisioning_source": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: userProvisioningSourceDescription,
			},
			// ALL-3246 end
			"incident_notification_settings": schema.SingleNestedAttribute{
				MarkdownDescription: "Deprecated: this attribute has been split out into the dedicated `allquiet_user_incident_notification_settings` resource. " +
					"Setting it on `allquiet_user` is no longer supported and will result in a plan-time error. " +
					"Existing data on the backend is preserved when you remove this block.",
				DeprecationMessage: "Use the dedicated allquiet_user_incident_notification_settings resource instead.",
				Optional:           true,
				Attributes: map[string]schema.Attribute{
					"should_send_sms": schema.BoolAttribute{
						Required:            true,
						MarkdownDescription: "Should send SMS notifications",
					},
					"delay_in_min_sms": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "Delay in minutes for SMS notifications",
						Validators:          []validator.Int64{int64validator.Between(0, 60)},
					},
					"severities_sms": schema.ListAttribute{
						Required:            true,
						MarkdownDescription: "Severities for SMS notifications. Possible values are: " + strings.Join(ValidSeverities, ", "),
						ElementType:         types.StringType,
						Validators: []validator.List{
							listvalidator.ValueStringsAre(SeverityValidator("Not a valid severity")),
						},
					},

					"should_call_voice": schema.BoolAttribute{
						Required:            true,
						MarkdownDescription: "Should send Voice Call notifications",
					},
					"delay_in_min_voice": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "Delay in minutes for Voice Call notifications",
						Validators:          []validator.Int64{int64validator.Between(0, 60)},
					},
					"severities_voice": schema.ListAttribute{
						Required:            true,
						MarkdownDescription: "Severities for Voice Call notifications. Possible values are: " + strings.Join(ValidSeverities, ", "),
						ElementType:         types.StringType,
						Validators: []validator.List{
							listvalidator.ValueStringsAre(SeverityValidator("Not a valid severity")),
						},
					},

					"should_send_push": schema.BoolAttribute{
						Required:            true,
						MarkdownDescription: "Should send Push notifications",
					},
					"delay_in_min_push": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "Delay in minutes for Push notifications",
						Validators:          []validator.Int64{int64validator.Between(0, 60)},
					},
					"severities_push": schema.ListAttribute{
						Required:            true,
						MarkdownDescription: "Severities for Push notifications. Possible values are: " + strings.Join(ValidSeverities, ", "),
						ElementType:         types.StringType,
						Validators: []validator.List{
							listvalidator.ValueStringsAre(SeverityValidator("Not a valid severity")),
						},
					},

					"should_send_email": schema.BoolAttribute{
						Required:            true,
						MarkdownDescription: "Should send Email notifications",
					},
					"delay_in_min_email": schema.Int64Attribute{
						Required:            true,
						MarkdownDescription: "Delay in minutes for Email notifications",
						Validators:          []validator.Int64{int64validator.Between(0, 60)},
					},
					"severities_email": schema.ListAttribute{
						Required:            true,
						MarkdownDescription: "Severities for Email notifications. Possible values are: " + strings.Join(ValidSeverities, ", "),
						ElementType:         types.StringType,
						Validators: []validator.List{
							listvalidator.ValueStringsAre(SeverityValidator("Not a valid severity")),
						},
					},
					"disabled_intents_email": schema.ListAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Disabled intents for Email notifications. Possible values are: " + strings.Join(ValidIntents, ", "),
						ElementType:         types.StringType,
						Validators:          []validator.List{listvalidator.ValueStringsAre(IntentValidator("Not a valid intent"))},
					},
					"disabled_intents_voice": schema.ListAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Disabled intents for Voice Call notifications. Possible values are: " + strings.Join(ValidIntents, ", "),
						ElementType:         types.StringType,
						Validators:          []validator.List{listvalidator.ValueStringsAre(IntentValidator("Not a valid intent"))},
					},
					"disabled_intents_push": schema.ListAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Disabled intents for Push notifications. Possible values are: " + strings.Join(ValidIntents, ", "),
						ElementType:         types.StringType,
						Validators:          []validator.List{listvalidator.ValueStringsAre(IntentValidator("Not a valid intent"))},
					},
					"disabled_intents_sms": schema.ListAttribute{
						Optional:            true,
						Computed:            true,
						MarkdownDescription: "Disabled intents for SMS notifications. Possible values are: " + strings.Join(ValidIntents, ", "),
						ElementType:         types.StringType,
						Validators:          []validator.List{listvalidator.ValueStringsAre(IntentValidator("Not a valid intent"))},
					},
				},
			},
			"on_call_reminder":      userOnCallReminderSchemaAttribute("If true, All Quiet reminds the user by email before an on-call shift starts."),
			"on_call_reminder_push": userOnCallReminderSchemaAttribute("If true, All Quiet reminds the user with a push notification of the mobile app before an on-call shift starts."),
		},
	}
}

func (r *User) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data UserModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.IncidentNotificationSettings != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("incident_notification_settings"),
			"incident_notification_settings is no longer supported on allquiet_user",
			userIncidentNotificationSettingsRemovalMessage,
		)
	}

	if !data.PhoneNumber.IsNull() && !data.PhoneNumber.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("phone_number"),
			"phone_number is no longer supported on allquiet_user",
			userPhoneNumberRemovalMessage,
		)
	}
}

func (r *User) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var stored, configured types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("user_name"), &stored)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("user_name"), &configured)...)

	var storedEmail, plannedEmail types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("email"), &storedEmail)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("email"), &plannedEmail)...)
	if configured.IsNull() && !plannedEmail.Equal(storedEmail) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("user_name"), types.StringUnknown())...)
	}

	if configured.IsNull() || configured.IsUnknown() || stored.IsNull() || configured.Equal(stored) {
		return
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("user_name"),
		"user_name cannot be changed",
		"All Quiet takes the user name only when the user is created. Keep the current value or remove the attribute.",
	)
}

func (r *User) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = client
}

func (r *User) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data UserModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(keepOnlyTheConfiguredOnCallReminders(ctx, req.Config, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	userResponse, err := r.client.CreateUserResource(ctx, &data, &resp.Diagnostics)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create user resource, got error: %s", err))
		return
	}
	mapUserResponseToModel(userResponse, &data)

	tflog.Trace(ctx, "created user resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *User) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data UserModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	userResponse, err := r.client.GetUserResource(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to get user resource, got error: %s", err))
		return
	}

	if userResponse == nil {
		resp.Diagnostics.AddError("Client Error", "Unable to get user resource, got nil response")
		return
	}

	mapUserResponseToModel(userResponse, &data)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *User) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data UserModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(keepOnlyTheConfiguredOnCallReminders(ctx, req.Config, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	userResponse, err := r.client.UpdateUserResource(ctx, data.Id.ValueString(), &data, &resp.Diagnostics)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update user resource, got error: %s", err))
		return
	}

	mapUserResponseToModel(userResponse, &data)

	tflog.Trace(ctx, "updated user resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *User) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data UserModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteUserResource(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete user resource, got error: %s", err))
		return
	}

	tflog.Trace(ctx, "deleted user resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *User) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func mapUserResponseToModel(response *userResponse, data *UserModel) {
	data.Id = types.StringValue(response.Id)
	data.DisplayName = types.StringValue(response.DisplayName)
	data.Email = types.StringValue(response.Email)
	data.CalendarPublishingSettings = mapCalendarPublishingSettingsResponseToModel(response.CalendarPublishingSettings)
	if response.UserName != nil || data.UserName.IsUnknown() {
		data.UserName = types.StringPointerValue(response.UserName)
	}
	data.TimeZoneId = types.StringValue(response.TimeZoneId)
	data.DisableWeeklyIncidentEngagementReport = types.BoolValue(response.DisableWeeklyIncidentEngagementReport)
	mapUserOnCallRemindersResponseToModel(response.NotificationSettings, data)

	// ALL-3246 begin
	data.EmailConfirmed = types.BoolPointerValue(response.EmailConfirmed)
	data.IsProvisioned = types.BoolPointerValue(response.IsProvisioned)
	data.ProvisioningSource = types.StringPointerValue(response.ProvisioningSource)
	// ALL-3246 end

	// Phone number and notification settings are owned by the dedicated
	// allquiet_user_incident_notification_settings resource. Drop them from the
	// user model so existing state rolls forward to null on the next refresh/apply.
	data.PhoneNumber = types.StringNull()
	data.IncidentNotificationSettings = nil
}
