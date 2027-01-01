// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ resource.Resource = &OutboundIntegration{}
var _ resource.ResourceWithImportState = &OutboundIntegration{}
var _ resource.ResourceWithModifyPlan = &OutboundIntegration{}

func NewOutboundIntegration() resource.Resource {
	return &OutboundIntegration{}
}

type OutboundIntegration struct {
	client *AllQuietAPIClient
}

type OutboundIntegrationModel struct {
	Id                          types.String            `tfsdk:"id"`
	DisplayName                 types.String            `tfsdk:"display_name"`
	TeamId                      types.String            `tfsdk:"team_id"`
	Type                        types.String            `tfsdk:"type"`
	TriggersOnlyOnForwarded     types.Bool              `tfsdk:"triggers_only_on_forwarded"`
	SkipUpdatingAfterForwarding types.Bool              `tfsdk:"skip_updating_after_forwarding"`
	AnonymizeOutboundLogs       types.Bool              `tfsdk:"anonymize_outbound_logs"`
	TeamConnectionSettings      *TeamConnectionSettings `tfsdk:"team_connection_settings"`
	SlackSettings               *SlackSettings          `tfsdk:"slack_settings"`
	MattermostSettings          *MattermostSettings     `tfsdk:"mattermost_settings"`
	WebhookSettings             *WebhookSettings        `tfsdk:"webhook_settings"`
	ServiceNowSettings          *ServiceNowSettings     `tfsdk:"servicenow_settings"`
	DiscordSettings             *DiscordSettings        `tfsdk:"discord_settings"`
	TeamsSettings               *TeamsSettings          `tfsdk:"teams_settings"`
	GoogleChatSettings          *GoogleChatSettings     `tfsdk:"google_chat_settings"`
	ConfluenceSettings          *ConfluenceSettings     `tfsdk:"confluence_settings"`
	NotionSettings              *NotionSettings         `tfsdk:"notion_settings"`
	GoogleDocsSettings          *DriveFolderSettings    `tfsdk:"google_docs_settings"`
	GoogleSheetsSettings        *DriveFolderSettings    `tfsdk:"google_sheets_settings"`
	JiraSettings                *JiraSettings           `tfsdk:"jira_settings"`
	LinearSettings              *LinearSettings         `tfsdk:"linear_settings"`
	GitHubSettings              *GitHubSettings         `tfsdk:"github_settings"`
	GitLabSettings              *GitLabSettings         `tfsdk:"gitlab_settings"`
	SalesforceSettings          *SalesforceSettings     `tfsdk:"salesforce_settings"`
	HasValidConfiguration       types.Bool              `tfsdk:"has_valid_configuration"`
	IsConnected                 types.Bool              `tfsdk:"is_connected"`
	InstalledAt                 types.String            `tfsdk:"installed_at"`
	ConnectedAccountId          types.String            `tfsdk:"connected_account_id"`
	ConnectedAccountName        types.String            `tfsdk:"connected_account_name"`
	ConnectedAccountUrl         types.String            `tfsdk:"connected_account_url"`
}

func (r *OutboundIntegration) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_outbound_integration"
}

func (r *OutboundIntegration) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The `outbound_integration` resource represents an outbound integration in All Quiet. Outbound integrations are used to send alerts to external systems like Slack or Discord.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "The display name of the integration",
				Required:            true,
			},
			"team_id": schema.StringAttribute{
				MarkdownDescription: "The team id of the integration",
				Required:            true,
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "The type of the integration. See all types here: https://allquiet.app/api/public/v1/outbound-integration/types",
				Required:            true,
			},
			"triggers_only_on_forwarded": schema.BoolAttribute{
				MarkdownDescription: "If true, the integration will only trigger once explicitly forwarded.",
				Optional:            true,
				Computed:            true,
			},
			"skip_updating_after_forwarding": schema.BoolAttribute{
				MarkdownDescription: "If true, the integration will not trigger on updates, once it has been forwarded.",
				Optional:            true,
				Computed:            true,
			},
			"anonymize_outbound_logs": schema.BoolAttribute{
				MarkdownDescription: "If true, the logs of the requests to the provider hold no content of the incident. When not set, the value in All Quiet stays as it is.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"has_valid_configuration": schema.BoolAttribute{
				MarkdownDescription: "Whether the integration is configured completely enough to deliver. `false`, for example, while a type that needs a connection is not connected yet.",
				Computed:            true,
			},
			"is_connected": schema.BoolAttribute{
				MarkdownDescription: "Whether All Quiet is connected to the provider, for example to the Slack workspace. Terraform cannot make the connection: an administrator makes it in the All Quiet web app or with a one-time link from the Public API, and the next refresh shows it. Not set for types that need no connection.",
				Computed:            true,
			},
			"installed_at": schema.StringAttribute{
				MarkdownDescription: "When the connection to the provider was made (RFC3339 format). Not set while the integration is not connected.",
				Computed:            true,
			},
			"connected_account_id": schema.StringAttribute{
				MarkdownDescription: "The provider's id of the connected account, for example the Slack workspace id. Not set for providers that report none.",
				Computed:            true,
			},
			"connected_account_name": schema.StringAttribute{
				MarkdownDescription: "The provider's name of the connected account, for example the Slack workspace name. Not set for providers that report none.",
				Computed:            true,
			},
			"connected_account_url": schema.StringAttribute{
				MarkdownDescription: "The address of the connected account where it is specific to the customer, for example the Salesforce instance URL.",
				Computed:            true,
			},
			"team_connection_settings": schema.SingleNestedAttribute{
				MarkdownDescription: "The team connection settings for the integration",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"team_connection_mode": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: "The team connection mode for the integration. Possible values are: " + strings.Join(ValidTeamConnectionModes, ", "),
						Validators:          []validator.String{stringvalidator.OneOf(ValidTeamConnectionModes...)},
					},
					"team_ids": schema.ListAttribute{
						MarkdownDescription: "The team ids for the integration. If not provided, team_connection_mode must be set to 'OrganizationTeams'.",
						Optional:            true,
						ElementType:         types.StringType,
						Validators: []validator.List{
							listvalidator.ValueStringsAre(GuidValidator("Not a valid GUID")),
						},
					},
				},
			},
			"slack_settings": schema.SingleNestedAttribute{
				MarkdownDescription: "Slack-specific settings for the integration. Only applicable when type is 'Slack'.",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"selected_channel_ids": schema.ListAttribute{
						MarkdownDescription: "List of Slack channel IDs to send notifications to. Either this or severity_based_channel_settings must be provided, but not both.",
						Optional:            true,
						ElementType:         types.StringType,
					},
					"severity_based_channel_settings": schema.SingleNestedAttribute{
						MarkdownDescription: "Severity-based channel routing. All three severity lists are required. An empty list disables notifications for that severity; a list of IDs sends only to those channels. Either this or selected_channel_ids must be provided, but not both.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"selected_channel_ids_minor": schema.ListAttribute{
								MarkdownDescription: "Slack channel IDs for minor severity. Set to an empty list to disable notifications for this severity.",
								Required:            true,
								ElementType:         types.StringType,
							},
							"selected_channel_ids_warning": schema.ListAttribute{
								MarkdownDescription: "Slack channel IDs for warning severity. Set to an empty list to disable notifications for this severity.",
								Required:            true,
								ElementType:         types.StringType,
							},
							"selected_channel_ids_critical": schema.ListAttribute{
								MarkdownDescription: "Slack channel IDs for critical severity. Set to an empty list to disable notifications for this severity.",
								Required:            true,
								ElementType:         types.StringType,
							},
						},
					},
					"on_call_reminder_schedule_settings": schema.SingleNestedAttribute{
						MarkdownDescription: "Schedule settings for on-call reminders.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"run_time": schema.StringAttribute{
								MarkdownDescription: "The time to run the reminder in HH:mm format (e.g., '09:00').",
								Optional:            true,
							},
							"days_of_week": schema.ListAttribute{
								MarkdownDescription: "List of days of the week for the reminder schedule (e.g., ['Monday', 'Wednesday']).",
								Optional:            true,
								ElementType:         types.StringType,
							},
						},
					},
					"on_call_reminder_channel_ids": schema.ListAttribute{
						MarkdownDescription: "List of Slack channel IDs for on-call reminders.",
						Optional:            true,
						ElementType:         types.StringType,
					},
					"tag_on_call_members": schema.BoolAttribute{
						MarkdownDescription: "If true, tag on-call members in Slack notifications.",
						Optional:            true,
					},
					"disable_tag_on_call_members_in_on_call_message": schema.BoolAttribute{
						MarkdownDescription: "If true, on-call members are not tagged in the message that says who is on call.",
						Optional:            true,
					},
					"is_slack_message_payload_read_only": schema.BoolAttribute{
						MarkdownDescription: "If true, the Slack message payload will be read-only.",
						Optional:            true,
					},
					"hide_activity_history": schema.BoolAttribute{
						MarkdownDescription: "If true, hide activity history in Slack notifications.",
						Optional:            true,
					},
					"dedicated_channel": schema.SingleNestedAttribute{
						MarkdownDescription: "Settings for creating a dedicated Slack channel per incident.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"is_enabled": schema.BoolAttribute{
								MarkdownDescription: "If true, create a dedicated Slack channel for each matching incident.",
								Optional:            true,
							},
							"severities": schema.ListAttribute{
								MarkdownDescription: "Incident severities that trigger dedicated channel creation. Allowed values: Critical, Warning, Minor." + dedicatedChannelFirstValue("Critical"),
								Optional:            true,
								Computed:            true,
								ElementType:         types.StringType,
								Validators: []validator.List{
									listvalidator.ValueStringsAre(stringvalidator.OneOf("Critical", "Warning", "Minor")),
								},
								PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
							},
							"channel_name_prefix": schema.StringAttribute{
								MarkdownDescription: "Prefix for dedicated channel names." + dedicatedChannelFirstValue("'inc'"),
								Optional:            true,
								Computed:            true,
								PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
							},
							"is_private": schema.BoolAttribute{
								MarkdownDescription: "If true, create dedicated channels as private." + dedicatedChannelFirstValue("true"),
								Optional:            true,
								Computed:            true,
								PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
							},
							"invite_on_call_members": schema.BoolAttribute{
								MarkdownDescription: "If true, invite on-call members to dedicated channels." + dedicatedChannelFirstValue("true"),
								Optional:            true,
								Computed:            true,
								PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
							},
							"archive_on_resolve": schema.BoolAttribute{
								MarkdownDescription: "If true, archive dedicated channels when incidents are resolved." + dedicatedChannelFirstValue("false"),
								Optional:            true,
								Computed:            true,
								PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
							},
							"archive_delay_in_seconds": schema.Int64Attribute{
								MarkdownDescription: "Delay in seconds before archiving dedicated channels after resolve. Only valid when archive_on_resolve is true." + archiveDelayLeftOutIsKept,
								Optional:            true,
								Computed:            true,
								Validators: []validator.Int64{
									int64validator.Between(0, 2592000),
								},
								PlanModifiers: []planmodifier.Int64{archiveDelayFollowsArchiveOnResolve{}},
							},
						},
					},
				},
			},
			"mattermost_settings": schema.SingleNestedAttribute{
				MarkdownDescription: "Mattermost-specific settings for the integration. Only applicable when type is 'Mattermost'.",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"send_incidents_to_mattermost": schema.BoolAttribute{
						MarkdownDescription: "If true, incidents will be sent to Mattermost.",
						Required:            true,
					},
					"create_incidents_from_mattermost": schema.BoolAttribute{
						MarkdownDescription: "If true, incidents can be created from Mattermost.",
						Required:            true,
					},
					"base_url": schema.StringAttribute{
						MarkdownDescription: "The Mattermost server URL (e.g. https://your-mattermost-server.com). All Quiet changes the URL of an integration that has a bot token only when the same apply sends `bot_token`, so keep the token in the configuration.",
						Optional:            true,
					},
					"bot_token": schema.StringAttribute{
						MarkdownDescription: "The Mattermost bot token. Write-only: it is never read back from All Quiet. Removing the attribute clears it. It must be set when `base_url` changes; without it the apply fails with \"Enter the Mattermost bot token again when the server URL changes.\"",
						Optional:            true,
						Sensitive:           true,
					},
					"slash_command_token": schema.StringAttribute{
						MarkdownDescription: "The Mattermost slash command token. Write-only: it is never read back from All Quiet. Removing the attribute clears it.",
						Optional:            true,
						Sensitive:           true,
					},
					"selected_channel_ids": schema.ListAttribute{
						MarkdownDescription: "List of Mattermost channel IDs to send notifications to. Either this or severity_based_channel_settings must be provided, but not both.",
						Optional:            true,
						ElementType:         types.StringType,
					},
					"severity_based_channel_settings": schema.SingleNestedAttribute{
						MarkdownDescription: "Severity-based channel routing. All three severity lists are required. An empty list disables notifications for that severity; a list of IDs sends only to those channels. Either this or selected_channel_ids must be provided, but not both.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"selected_channel_ids_minor": schema.ListAttribute{
								MarkdownDescription: "Mattermost channel IDs for minor severity. Set to an empty list to disable notifications for this severity.",
								Required:            true,
								ElementType:         types.StringType,
							},
							"selected_channel_ids_warning": schema.ListAttribute{
								MarkdownDescription: "Mattermost channel IDs for warning severity. Set to an empty list to disable notifications for this severity.",
								Required:            true,
								ElementType:         types.StringType,
							},
							"selected_channel_ids_critical": schema.ListAttribute{
								MarkdownDescription: "Mattermost channel IDs for critical severity. Set to an empty list to disable notifications for this severity.",
								Required:            true,
								ElementType:         types.StringType,
							},
						},
					},
					"slash_command_url": schema.StringAttribute{
						MarkdownDescription: "The address to enter in Mattermost as the request URL of the slash command.",
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"selected_team_id": schema.StringAttribute{
						MarkdownDescription: "The Mattermost team ID.",
						Optional:            true,
					},
					"is_message_read_only": schema.BoolAttribute{
						MarkdownDescription: "If true, the Mattermost message will be read-only.",
						Optional:            true,
					},
					"dedicated_channel": chatDedicatedChannelSchema("Mattermost"),
				},
			},
			"webhook_settings":    webhookSettingsSchema(),
			"servicenow_settings": serviceNowSettingsSchema(),
			"discord_settings":    discordSettingsSchema(),
			"teams_settings":      teamsSettingsSchema(),

			"google_chat_settings": googleChatSettingsSchema(),

			"confluence_settings":    confluenceSettingsSchema(),
			"notion_settings":        notionSettingsSchema(),
			"google_docs_settings":   googleDriveFolderSettingsSchema("Google Docs", "GoogleDocs"),
			"google_sheets_settings": googleDriveFolderSettingsSchema("Google Sheets", "GoogleSheets"),
			"jira_settings":          jiraSettingsSchema(),
			"linear_settings":        linearSettingsSchema(),
			"github_settings":        gitHubSettingsSchema(),
			"gitlab_settings":        gitLabSettingsSchema(),
			"salesforce_settings":    salesforceSettingsSchema(),
		},
	}
}

func (r *OutboundIntegration) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *OutboundIntegration) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data OutboundIntegrationModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	integrationResponse, err := r.client.CreateOutboundIntegrationResource(ctx, &data)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create integration resource, got error: %s", err))
		return
	}

	loginHostError := ensureSalesforceLoginHostWasStoredAsConfigured(&data, integrationResponse)
	mapOutboundIntegrationResponseToModel(ctx, integrationResponse, &data)

	tflog.Trace(ctx, "created integration resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	if loginHostError != nil {
		resp.Diagnostics.AddAttributeError(path.Root("salesforce_settings").AtName("login_host"), "Client Error", loginHostError.Error())
	}
}

func (r *OutboundIntegration) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data OutboundIntegrationModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	integrationResponse, err := r.client.GetOutboundIntegrationResource(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to get integration resource, got error: %s", err))
		return
	}

	if integrationResponse == nil {
		resp.Diagnostics.AddError("Client Error", "Unable to get integration resource, got nil response")
		return
	}

	mapOutboundIntegrationResponseToState(ctx, integrationResponse, &data)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *OutboundIntegration) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data OutboundIntegrationModel
	var priorState OutboundIntegrationModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &priorState)...)

	if resp.Diagnostics.HasError() {
		return
	}

	integrationResponse, err := r.client.UpdateOutboundIntegrationResource(ctx, data.Id.ValueString(), &data, &priorState)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update integration resource, got error: %s", err))
		return
	}

	loginHostError := ensureSalesforceLoginHostWasStoredAsConfigured(&data, integrationResponse)
	mapOutboundIntegrationResponseToModel(ctx, integrationResponse, &data)

	tflog.Trace(ctx, "updated integration resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
	if loginHostError != nil {
		resp.Diagnostics.AddAttributeError(path.Root("salesforce_settings").AtName("login_host"), "Client Error", loginHostError.Error())
	}
}

func (r *OutboundIntegration) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data OutboundIntegrationModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteOutboundIntegrationResource(ctx, data.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update integration resource, got error: %s", err))
		return
	}

	tflog.Trace(ctx, "deleted integration resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *OutboundIntegration) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// The state of an import holds the id and nothing else. It gets every settings block All Quiet returns, so that the
// first plan shows what the configuration changes or removes. Later the state holds a block only while the
// configuration does.
func mapOutboundIntegrationResponseToState(ctx context.Context, response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	if data.DisplayName.IsNull() {
		mapOutboundIntegrationResponseWithReturnedSettings(ctx, response, data)
		return
	}
	mapOutboundIntegrationResponseToModel(ctx, response, data)
	dropOutboundCredentialsRemovedElsewhere(response, data)
}

// The settings blocks that stay in All Quiet when the configuration has none.
var outboundSettingsKeptWithoutABlock = []string{
	"webhook_settings", "servicenow_settings", "discord_settings", "teams_settings", "google_chat_settings",
	"confluence_settings", "notion_settings", "google_docs_settings", "google_sheets_settings",
	"jira_settings", "linear_settings", "github_settings", "gitlab_settings", "salesforce_settings",
}

// Terraform shows a block that the state holds and the configuration does not as removed, which it is only from the
// state: after an import, and after the block was taken out of the configuration.
func (r *OutboundIntegration) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	if req.State.Raw.IsNull() {
		refuseAChatIntegrationWithoutItsInstallation(ctx, req, resp)
		return
	}

	refuseAnUnknownInstallationIdAndWarnOfAReplacement(ctx, req, resp)

	r.warnThatAStoredSalesforceLoginHostIsReset(ctx, req, resp)

	for _, block := range outboundSettingsKeptWithoutABlock {
		var stored, configured types.Object
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(block), &stored)...)
		resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(block), &configured)...)
		if resp.Diagnostics.HasError() {
			return
		}
		if !stored.IsNull() && configured.IsNull() {
			resp.Diagnostics.AddAttributeWarning(path.Root(block), "The settings stay as they are in All Quiet",
				"The configuration has no "+block+" block, so applying removes the block from the Terraform state only. All Quiet keeps the settings. To change them, set them in a "+block+" block.")
		}
	}
}

func refuseAnUnknownInstallationIdAndWarnOfAReplacement(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	teams := path.Root("teams_settings").AtName("installation_id")
	googleChat := path.Root("google_chat_settings").AtName("installation_id")
	var storedTeams, plannedTeams, storedGoogleChat, plannedGoogleChat types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, teams, &storedTeams)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, teams, &plannedTeams)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, googleChat, &storedGoogleChat)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, googleChat, &plannedGoogleChat)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// No attribute path: Terraform may print the line of the configuration that a path points to, and that line
	// holds the new id when it is written there.
	if message := installationIdNotKnownYet(storedTeams, plannedTeams, storedGoogleChat, plannedGoogleChat); message != "" {
		resp.Diagnostics.AddError(installationIdNotKnownYetSummary, message)
		return
	}
	if message := installationThatMayEnd(storedTeams, plannedTeams, storedGoogleChat, plannedGoogleChat); message != "" {
		resp.Diagnostics.AddWarning(installationMayEndSummary, message)
	}
}

// All Quiet refuses the same in the apply. The plan says it earlier, and names the attribute.
func refuseAChatIntegrationWithoutItsInstallation(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var integrationType, teamsInstallationId, googleChatInstallationId types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("type"), &integrationType)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("teams_settings").AtName("installation_id"), &teamsInstallationId)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("google_chat_settings").AtName("installation_id"), &googleChatInstallationId)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if attribute, message := installationIdMissingToCreate(integrationType, teamsInstallationId, googleChatInstallationId); message != "" {
		resp.Diagnostics.AddAttributeError(attribute, "The installation id is missing", message)
	}
}

// The state holds salesforce_settings only while the configuration has the block, so the plan that adds the block
// shows no login host that goes. All Quiet is asked for the stored one, which the plan of a resource otherwise never does.
func (r *OutboundIntegration) warnThatAStoredSalesforceLoginHostIsReset(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	var storedSettings, configuredSettings types.Object
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("salesforce_settings"), &storedSettings)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("salesforce_settings"), &configuredSettings)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() || !storedSettings.IsNull() || configuredSettings.IsNull() || configuredSettings.IsUnknown() {
		return
	}
	var configuredLoginHost types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("salesforce_settings").AtName("login_host"), &configuredLoginHost)...)
	if resp.Diagnostics.HasError() || !configuredLoginHost.IsNull() {
		return
	}

	if r.client == nil || id.IsNull() || id.IsUnknown() {
		resp.Diagnostics.AddWarning(salesforceLoginHostResetSummary, salesforceLoginHostMayBeResetMessage)
		return
	}
	integration, err := r.client.GetOutboundIntegrationResource(ctx, id.ValueString())
	if err != nil || integration == nil {
		resp.Diagnostics.AddWarning(salesforceLoginHostResetSummary, salesforceLoginHostMayBeResetMessage)
		return
	}
	if integration.SalesforceSettings != nil && integration.SalesforceSettings.LoginHost != nil {
		resp.Diagnostics.AddWarning(salesforceLoginHostResetSummary, salesforceLoginHostIsResetMessage(*integration.SalesforceSettings.LoginHost))
	}
}

func mapOutboundIntegrationResponseToModel(ctx context.Context, response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	priorMattermostSettings := data.MattermostSettings

	data.Id = types.StringValue(response.Id)
	data.DisplayName = types.StringValue(response.DisplayName)
	data.TeamId = types.StringValue(response.TeamId)
	data.Type = types.StringValue(response.Type)
	data.TriggersOnlyOnForwarded = types.BoolPointerValue(response.TriggersOnlyOnForwarded)
	data.SkipUpdatingAfterForwarding = types.BoolPointerValue(response.SkipUpdatingAfterForwarding)
	data.AnonymizeOutboundLogs = types.BoolPointerValue(response.AnonymizeOutboundLogs)

	if response.TeamConnectionSettings != nil {
		data.TeamConnectionSettings = &TeamConnectionSettings{
			TeamConnectionMode: types.StringValue(response.TeamConnectionSettings.TeamConnectionMode),
			TeamIds:            MapNullableList(ctx, response.TeamConnectionSettings.TeamIds),
		}
	}

	data.SlackSettings = MapSlackSettingsResponseToModel(ctx, response.SlackSettings)
	data.MattermostSettings = MapMattermostSettingsResponseToModel(ctx, response.MattermostSettings, data.MattermostSettings)
	data.WebhookSettings = mapWebhookSettingsResponseToModel(response.WebhookSettings, data.WebhookSettings)
	data.ServiceNowSettings = mapServiceNowSettingsResponseToModel(response.ServiceNowSettings, data.ServiceNowSettings)
	mapChatSettingsResponseToModel(ctx, response, data, priorMattermostSettings)
	mapDocumentSettingsResponseToModel(response, data)
	mapTicketSettingsResponseToModel(response, data)
	data.HasValidConfiguration = types.BoolPointerValue(response.HasValidConfiguration)
	mapOutboundIntegrationConnectionToModel(response.Connection, data)
}

func mapOutboundIntegrationConnectionToModel(connection *outboundIntegrationConnection, data *OutboundIntegrationModel) {
	if connection == nil {
		connection = &outboundIntegrationConnection{}
	}
	account := connection.Provider
	if account == nil {
		account = &outboundIntegrationConnectionProvider{}
	}

	isConnected := connection.IsConnected
	if isConnected == nil {
		isConnected = connection.HasAccessToken
	}

	data.IsConnected = types.BoolPointerValue(isConnected)
	data.InstalledAt = types.StringPointerValue(connection.InstalledAt)
	data.ConnectedAccountId = types.StringPointerValue(account.Id)
	data.ConnectedAccountName = types.StringPointerValue(account.Name)
	data.ConnectedAccountUrl = types.StringPointerValue(account.Url)
}

type SlackSettings struct {
	SelectedChannelIds                     types.List                    `tfsdk:"selected_channel_ids"`
	SeverityBasedChannelSettings           *SeverityBasedChannelSettings `tfsdk:"severity_based_channel_settings"`
	OnCallReminderScheduleSettings         *ReminderScheduleSettings     `tfsdk:"on_call_reminder_schedule_settings"`
	OnCallReminderChannelIds               types.List                    `tfsdk:"on_call_reminder_channel_ids"`
	TagOnCallMembers                       types.Bool                    `tfsdk:"tag_on_call_members"`
	DisableTagOnCallMembersInOnCallMessage types.Bool                    `tfsdk:"disable_tag_on_call_members_in_on_call_message"`
	IsSlackMessagePayloadReadOnly          types.Bool                    `tfsdk:"is_slack_message_payload_read_only"`
	HideActivityHistory                    types.Bool                    `tfsdk:"hide_activity_history"`
	DedicatedChannel                       *DedicatedChannelSettings     `tfsdk:"dedicated_channel"`
}

type DedicatedChannelSettings struct {
	IsEnabled             types.Bool   `tfsdk:"is_enabled"`
	Severities            types.List   `tfsdk:"severities"`
	ChannelNamePrefix     types.String `tfsdk:"channel_name_prefix"`
	IsPrivate             types.Bool   `tfsdk:"is_private"`
	InviteOnCallMembers   types.Bool   `tfsdk:"invite_on_call_members"`
	ArchiveOnResolve      types.Bool   `tfsdk:"archive_on_resolve"`
	ArchiveDelayInSeconds types.Int64  `tfsdk:"archive_delay_in_seconds"`
}

type SeverityBasedChannelSettings struct {
	SelectedChannelIdsMinor    types.List `tfsdk:"selected_channel_ids_minor"`
	SelectedChannelIdsWarning  types.List `tfsdk:"selected_channel_ids_warning"`
	SelectedChannelIdsCritical types.List `tfsdk:"selected_channel_ids_critical"`
}

type ReminderScheduleSettings struct {
	RunTime    types.String `tfsdk:"run_time"`
	DaysOfWeek types.List   `tfsdk:"days_of_week"`
}

type MattermostSettings struct {
	SendIncidentsToMattermost     types.Bool                              `tfsdk:"send_incidents_to_mattermost"`
	CreateIncidentsFromMattermost types.Bool                              `tfsdk:"create_incidents_from_mattermost"`
	BaseUrl                       types.String                            `tfsdk:"base_url"`
	BotToken                      types.String                            `tfsdk:"bot_token"`
	SlashCommandToken             types.String                            `tfsdk:"slash_command_token"`
	SelectedChannelIds            types.List                              `tfsdk:"selected_channel_ids"`
	SeverityBasedChannelSettings  *MattermostSeverityBasedChannelSettings `tfsdk:"severity_based_channel_settings"`
	SlashCommandUrl               types.String                            `tfsdk:"slash_command_url"`
	SelectedTeamId                types.String                            `tfsdk:"selected_team_id"`
	IsMessageReadOnly             types.Bool                              `tfsdk:"is_message_read_only"`
	DedicatedChannel              *DedicatedChannelSettings               `tfsdk:"dedicated_channel"`
}

type MattermostSeverityBasedChannelSettings struct {
	SelectedChannelIdsMinor    types.List `tfsdk:"selected_channel_ids_minor"`
	SelectedChannelIdsWarning  types.List `tfsdk:"selected_channel_ids_warning"`
	SelectedChannelIdsCritical types.List `tfsdk:"selected_channel_ids_critical"`
}

type slackSettings struct {
	SelectedChannelIds                     *[]string                     `json:"selectedChannelIds"`
	SeverityBasedChannelSettings           *severityBasedChannelSettings `json:"severityBasedChannelSettings"`
	OnCallReminderScheduleSettings         *reminderScheduleSettings     `json:"onCallReminderScheduleSettings"`
	OnCallReminderChannelIds               *[]string                     `json:"onCallReminderChannelIds"`
	TagOnCallMembers                       *bool                         `json:"tagOnCallMembers"`
	DisableTagOnCallMembersInOnCallMessage *bool                         `json:"disableTagOnCallMembersInOnCallMessage"`
	IsSlackMessagePayloadReadOnly          *bool                         `json:"isSlackMessagePayloadReadOnly"`
	HideActivityHistory                    *bool                         `json:"hideActivityHistory"`
	DedicatedChannel                       *dedicatedChannelSettings     `json:"dedicatedChannel"`
}

type dedicatedChannelSettings struct {
	IsEnabled             *bool     `json:"isEnabled"`
	Severities            *[]string `json:"severities"`
	ChannelNamePrefix     *string   `json:"channelNamePrefix"`
	IsPrivate             *bool     `json:"isPrivate"`
	InviteOnCallMembers   *bool     `json:"inviteOnCallMembers"`
	ArchiveOnResolve      *bool     `json:"archiveOnResolve"`
	ArchiveDelayInSeconds *int64    `json:"archiveDelayInSeconds"`
}

type severityBasedChannelSettings struct {
	SelectedChannelIdsMinor    *[]string `json:"selectedChannelIdsMinor"`
	SelectedChannelIdsWarning  *[]string `json:"selectedChannelIdsWarning"`
	SelectedChannelIdsCritical *[]string `json:"selectedChannelIdsCritical"`
}

type reminderScheduleSettings struct {
	RunTime    *string   `json:"runTime"`
	DaysOfWeek *[]string `json:"daysOfWeek"`
}

type mattermostSettings struct {
	SendIncidentsToMattermost     *bool                                   `json:"sendIncidentsToMattermost"`
	CreateIncidentsFromMattermost *bool                                   `json:"createIncidentsFromMattermost"`
	BaseUrl                       *string                                 `json:"baseUrl"`
	BotToken                      *string                                 `json:"botToken"`
	SlashCommandToken             *string                                 `json:"slashCommandToken"`
	SlashCommandUrl               *string                                 `json:"slashCommandUrl,omitempty"`
	HasBotToken                   *bool                                   `json:"hasBotToken,omitempty"`
	HasSlashCommandToken          *bool                                   `json:"hasSlashCommandToken,omitempty"`
	SelectedChannelIds            *[]string                               `json:"selectedChannelIds"`
	SeverityBasedChannelSettings  *mattermostSeverityBasedChannelSettings `json:"severityBasedChannelSettings"`
	SelectedTeamId                *string                                 `json:"selectedTeamId"`
	IsMessageReadOnly             *bool                                   `json:"isMessageReadOnly"`
	DedicatedChannel              *dedicatedChannelSettings               `json:"dedicatedChannel,omitempty"`
}

type mattermostSeverityBasedChannelSettings struct {
	SelectedChannelIdsMinor    *[]string `json:"selectedChannelIdsMinor"`
	SelectedChannelIdsWarning  *[]string `json:"selectedChannelIdsWarning"`
	SelectedChannelIdsCritical *[]string `json:"selectedChannelIdsCritical"`
}

func MapSlackSettingsToRequest(settings *SlackSettings) *slackSettings {
	if settings == nil {
		return nil
	}

	result := &slackSettings{
		SelectedChannelIds:                     ListToStringArray(settings.SelectedChannelIds),
		OnCallReminderChannelIds:               ListToStringArray(settings.OnCallReminderChannelIds),
		TagOnCallMembers:                       settings.TagOnCallMembers.ValueBoolPointer(),
		DisableTagOnCallMembersInOnCallMessage: settings.DisableTagOnCallMembersInOnCallMessage.ValueBoolPointer(),
		IsSlackMessagePayloadReadOnly:          settings.IsSlackMessagePayloadReadOnly.ValueBoolPointer(),
		HideActivityHistory:                    settings.HideActivityHistory.ValueBoolPointer(),
	}

	if settings.SeverityBasedChannelSettings != nil {
		result.SeverityBasedChannelSettings = &severityBasedChannelSettings{
			SelectedChannelIdsMinor:    ListToStringArray(settings.SeverityBasedChannelSettings.SelectedChannelIdsMinor),
			SelectedChannelIdsWarning:  ListToStringArray(settings.SeverityBasedChannelSettings.SelectedChannelIdsWarning),
			SelectedChannelIdsCritical: ListToStringArray(settings.SeverityBasedChannelSettings.SelectedChannelIdsCritical),
		}
	}

	if settings.OnCallReminderScheduleSettings != nil {
		var runTime *string
		if !settings.OnCallReminderScheduleSettings.RunTime.IsNull() && !settings.OnCallReminderScheduleSettings.RunTime.IsUnknown() {
			runTimeStr := settings.OnCallReminderScheduleSettings.RunTime.ValueString()
			runTime = &runTimeStr
		}
		result.OnCallReminderScheduleSettings = &reminderScheduleSettings{
			RunTime:    runTime,
			DaysOfWeek: ListToStringArray(settings.OnCallReminderScheduleSettings.DaysOfWeek),
		}
	}

	result.DedicatedChannel = mapChatDedicatedChannelToRequest(settings.DedicatedChannel)

	return result
}

func MapMattermostSettingsToRequest(settings *MattermostSettings) *mattermostSettings {
	if settings == nil {
		return nil
	}

	result := &mattermostSettings{
		SendIncidentsToMattermost:     settings.SendIncidentsToMattermost.ValueBoolPointer(),
		CreateIncidentsFromMattermost: settings.CreateIncidentsFromMattermost.ValueBoolPointer(),
		IsMessageReadOnly:             settings.IsMessageReadOnly.ValueBoolPointer(),
	}

	if !settings.BaseUrl.IsNull() && !settings.BaseUrl.IsUnknown() {
		s := settings.BaseUrl.ValueString()
		result.BaseUrl = &s
	}
	if !settings.BotToken.IsNull() && !settings.BotToken.IsUnknown() {
		s := settings.BotToken.ValueString()
		result.BotToken = &s
	}
	if !settings.SlashCommandToken.IsNull() && !settings.SlashCommandToken.IsUnknown() {
		s := settings.SlashCommandToken.ValueString()
		result.SlashCommandToken = &s
	}
	if !settings.SelectedTeamId.IsNull() && !settings.SelectedTeamId.IsUnknown() {
		s := settings.SelectedTeamId.ValueString()
		result.SelectedTeamId = &s
	}

	result.SelectedChannelIds = ListToStringArray(settings.SelectedChannelIds)

	if settings.SeverityBasedChannelSettings != nil {
		result.SeverityBasedChannelSettings = &mattermostSeverityBasedChannelSettings{
			SelectedChannelIdsMinor:    ListToStringArray(settings.SeverityBasedChannelSettings.SelectedChannelIdsMinor),
			SelectedChannelIdsWarning:  ListToStringArray(settings.SeverityBasedChannelSettings.SelectedChannelIdsWarning),
			SelectedChannelIdsCritical: ListToStringArray(settings.SeverityBasedChannelSettings.SelectedChannelIdsCritical),
		}
	}

	result.DedicatedChannel = mapChatDedicatedChannelToRequest(settings.DedicatedChannel)

	return result
}

func MapMattermostSettingsResponseToModel(ctx context.Context, settings *mattermostSettings, prior *MattermostSettings) *MattermostSettings {
	if settings == nil {
		return nil
	}

	// Only treat booleans as "has" when true, so API response { sendIncidentsToMattermost: false, ... } with nothing else set maps to nil (plan was null)
	hasSendIncidents := settings.SendIncidentsToMattermost != nil && *settings.SendIncidentsToMattermost
	hasCreateIncidents := settings.CreateIncidentsFromMattermost != nil && *settings.CreateIncidentsFromMattermost
	hasBaseUrl := settings.BaseUrl != nil && *settings.BaseUrl != ""
	hasPrior := prior != nil
	hasSelectedChannelIds := settings.SelectedChannelIds != nil && len(*settings.SelectedChannelIds) > 0
	hasSeverityBased := settings.SeverityBasedChannelSettings != nil
	hasSelectedTeamId := settings.SelectedTeamId != nil && *settings.SelectedTeamId != ""
	hasIsMessageReadOnly := settings.IsMessageReadOnly != nil

	if !hasSendIncidents && !hasCreateIncidents && !hasBaseUrl && !hasPrior && !hasSelectedChannelIds && !hasSeverityBased && !hasSelectedTeamId && !hasIsMessageReadOnly {
		return nil
	}

	if prior == nil {
		prior = &MattermostSettings{}
	}

	result := &MattermostSettings{
		SendIncidentsToMattermost:     types.BoolPointerValue(settings.SendIncidentsToMattermost),
		CreateIncidentsFromMattermost: types.BoolPointerValue(settings.CreateIncidentsFromMattermost),
		BaseUrl:                       types.StringPointerValue(settings.BaseUrl),
		BotToken:                      prior.BotToken,
		SlashCommandToken:             prior.SlashCommandToken,
		SelectedChannelIds:            MapNullableList(ctx, settings.SelectedChannelIds),
		SelectedTeamId:                types.StringPointerValue(settings.SelectedTeamId),
		SlashCommandUrl:               types.StringPointerValue(settings.SlashCommandUrl),
		IsMessageReadOnly:             types.BoolPointerValue(settings.IsMessageReadOnly),
	}

	if settings.SeverityBasedChannelSettings != nil {
		result.SeverityBasedChannelSettings = &MattermostSeverityBasedChannelSettings{
			SelectedChannelIdsMinor:    MapListOrEmpty(ctx, settings.SeverityBasedChannelSettings.SelectedChannelIdsMinor),
			SelectedChannelIdsWarning:  MapListOrEmpty(ctx, settings.SeverityBasedChannelSettings.SelectedChannelIdsWarning),
			SelectedChannelIdsCritical: MapListOrEmpty(ctx, settings.SeverityBasedChannelSettings.SelectedChannelIdsCritical),
		}
	}

	return result
}

func MapSlackSettingsResponseToModel(ctx context.Context, settings *slackSettings) *SlackSettings {
	if settings == nil {
		return nil
	}

	hasSelectedChannelIds := settings.SelectedChannelIds != nil && len(*settings.SelectedChannelIds) > 0
	hasSeverityBased := settings.SeverityBasedChannelSettings != nil
	hasOnCallReminderChannelIds := settings.OnCallReminderChannelIds != nil && len(*settings.OnCallReminderChannelIds) > 0
	hasOnCallReminderSchedule := settings.OnCallReminderScheduleSettings != nil &&
		(settings.OnCallReminderScheduleSettings.RunTime != nil || (settings.OnCallReminderScheduleSettings.DaysOfWeek != nil && len(*settings.OnCallReminderScheduleSettings.DaysOfWeek) > 0))
	hasTagOnCallMembers := settings.TagOnCallMembers != nil || settings.DisableTagOnCallMembersInOnCallMessage != nil
	hasIsSlackMessagePayloadReadOnly := settings.IsSlackMessagePayloadReadOnly != nil
	hasHideActivityHistory := settings.HideActivityHistory != nil
	hasDedicatedChannel := settings.DedicatedChannel != nil && hasDedicatedChannelSettings(settings.DedicatedChannel)

	if !hasSelectedChannelIds && !hasSeverityBased && !hasOnCallReminderChannelIds && !hasOnCallReminderSchedule && !hasTagOnCallMembers && !hasIsSlackMessagePayloadReadOnly && !hasHideActivityHistory && !hasDedicatedChannel {
		return nil
	}

	result := &SlackSettings{
		SelectedChannelIds:                     MapNullableList(ctx, settings.SelectedChannelIds),
		OnCallReminderChannelIds:               MapNullableList(ctx, settings.OnCallReminderChannelIds),
		TagOnCallMembers:                       types.BoolPointerValue(settings.TagOnCallMembers),
		DisableTagOnCallMembersInOnCallMessage: types.BoolPointerValue(settings.DisableTagOnCallMembersInOnCallMessage),
		IsSlackMessagePayloadReadOnly:          types.BoolPointerValue(settings.IsSlackMessagePayloadReadOnly),
		HideActivityHistory:                    types.BoolPointerValue(settings.HideActivityHistory),
	}

	if settings.SeverityBasedChannelSettings != nil {
		result.SeverityBasedChannelSettings = &SeverityBasedChannelSettings{
			SelectedChannelIdsMinor:    MapListOrEmpty(ctx, settings.SeverityBasedChannelSettings.SelectedChannelIdsMinor),
			SelectedChannelIdsWarning:  MapListOrEmpty(ctx, settings.SeverityBasedChannelSettings.SelectedChannelIdsWarning),
			SelectedChannelIdsCritical: MapListOrEmpty(ctx, settings.SeverityBasedChannelSettings.SelectedChannelIdsCritical),
		}
	}

	if settings.OnCallReminderScheduleSettings != nil {
		runTime := types.StringPointerValue(settings.OnCallReminderScheduleSettings.RunTime)
		result.OnCallReminderScheduleSettings = &ReminderScheduleSettings{
			RunTime:    runTime,
			DaysOfWeek: MapNullableList(ctx, settings.OnCallReminderScheduleSettings.DaysOfWeek),
		}
	}

	if settings.DedicatedChannel != nil {
		result.DedicatedChannel = MapDedicatedChannelResponseToModel(ctx, settings.DedicatedChannel)
	}

	return result
}

func hasDedicatedChannelSettings(settings *dedicatedChannelSettings) bool {
	if settings == nil {
		return false
	}

	return settings.IsEnabled != nil ||
		settings.Severities != nil ||
		settings.ChannelNamePrefix != nil ||
		settings.IsPrivate != nil ||
		settings.InviteOnCallMembers != nil ||
		settings.ArchiveOnResolve != nil ||
		settings.ArchiveDelayInSeconds != nil
}

func MapDedicatedChannelResponseToModel(ctx context.Context, settings *dedicatedChannelSettings) *DedicatedChannelSettings {
	if settings == nil {
		return nil
	}

	return &DedicatedChannelSettings{
		IsEnabled:             types.BoolPointerValue(settings.IsEnabled),
		Severities:            MapNullableList(ctx, settings.Severities),
		ChannelNamePrefix:     types.StringPointerValue(settings.ChannelNamePrefix),
		IsPrivate:             types.BoolPointerValue(settings.IsPrivate),
		InviteOnCallMembers:   types.BoolPointerValue(settings.InviteOnCallMembers),
		ArchiveOnResolve:      types.BoolPointerValue(settings.ArchiveOnResolve),
		ArchiveDelayInSeconds: types.Int64PointerValue(settings.ArchiveDelayInSeconds),
	}
}
