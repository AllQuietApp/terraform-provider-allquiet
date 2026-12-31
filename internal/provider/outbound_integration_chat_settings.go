// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const leftOutStaysAsItIs = " When not set, the value in All Quiet stays as it is."

const dedicatedChannelLeftOutIsKept = " Left out, the stored value is kept."

const archiveDelayLeftOutIsKept = " Left out, the stored value is kept while archive_on_resolve is true; All Quiet stores none while it is false."

func dedicatedChannelFirstValue(value string) string {
	return " All Quiet uses " + value + " when the dedicated channel is first configured." + dedicatedChannelLeftOutIsKept
}

var dedicatedChannelSeverities = []string{"Critical", "Warning", "Minor"}

// All Quiet rewrites any other prefix to this form, and the state would no longer match the configuration.
var dedicatedChannelNamePrefix = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type DiscordSettings struct {
	SelectedChannelIds types.List `tfsdk:"selected_channel_ids"`
}

type discordSettings struct {
	SelectedChannelIds *[]string `json:"selectedChannelIds,omitempty"`
}

type TeamsSettings struct {
	InstallationId                types.String              `tfsdk:"installation_id"`
	ChannelIds                    types.List                `tfsdk:"channel_ids"`
	IsTeamsMessagePayloadReadOnly types.Bool                `tfsdk:"is_teams_message_payload_read_only"`
	TagOnCallMembers              types.Bool                `tfsdk:"tag_on_call_members"`
	DedicatedChannel              *DedicatedChannelSettings `tfsdk:"dedicated_channel"`
}

type teamsSettings struct {
	ChannelIds                    *[]string                 `json:"channelIds,omitempty"`
	IsTeamsMessagePayloadReadOnly *bool                     `json:"isTeamsMessagePayloadReadOnly,omitempty"`
	TagOnCallMembers              *bool                     `json:"tagOnCallMembers,omitempty"`
	DedicatedChannel              *dedicatedChannelSettings `json:"dedicatedChannel,omitempty"`
}

// A request names the installation. An answer never does, so the type of the answer has no place for it.
type teamsSettingsRequest struct {
	InstallationId *string `json:"installationId,omitempty"`
	teamsSettings
}

type GoogleChatSettings struct {
	InstallationId types.String `tfsdk:"installation_id"`
}

type googleChatSettingsRequest struct {
	InstallationId *string `json:"installationId,omitempty"`
}

const teamsInstallationAttribute = "teams_settings.installation_id"
const googleChatInstallationAttribute = "google_chat_settings.installation_id"

func chatInstallationDescription(place string) string {
	return "The installation of the All Quiet app in " + place + " that the integration is created from: the id at the end of the link in the welcome message the app posts after it was added. " +
		"Required to create the integration. Treat it like a password: whoever knows it can connect that chat to a team in All Quiet. " +
		"Write-only: it is never read back from All Quiet, so the state of an imported integration holds none; the first apply with the id of its installation stores it in the state and changes nothing else, and All Quiet refuses another id. " +
		"An integration stays on its installation: another id replaces the integration. " +
		"All Quiet ends an installation when its last integration is deleted; the app then has to be added again, which gives a new id."
}

func chatInstallationIdSchema(place string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: chatInstallationDescription(place),
		Optional:            true,
		Sensitive:           true,
		Validators:          []validator.String{GuidValidator("Not a valid GUID")},
		PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(
			func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
				resp.RequiresReplace = installationIdRequiresReplace(req.StateValue, req.PlanValue)
			},
			"Another installation id than the one in the state replaces the integration.",
			"Another installation id than the one in the state replaces the integration.",
		)},
	}
}

// The state of an imported integration holds no installation id, and neither does one whose configuration never named
// it. Naming it then changes nothing in All Quiet, which accepts the id the integration was created from and refuses
// any other. All Quiet reads the id as a UUID, in which upper and lower case are the same.
func installationIdRequiresReplace(stored types.String, planned types.String) bool {
	if stored.IsNull() || planned.IsNull() {
		return false
	}
	return planned.IsUnknown() || !strings.EqualFold(stored.ValueString(), planned.ValueString())
}

// installationIdMissingToCreate returns the attribute a new integration of the type needs and what to do about it.
func installationIdMissingToCreate(integrationType types.String, teamsInstallationId types.String, googleChatInstallationId types.String) (path.Path, string) {
	if integrationType.IsNull() || integrationType.IsUnknown() {
		return path.Empty(), ""
	}
	switch integrationType.ValueString() {
	case "Teams":
		if teamsInstallationId.IsNull() {
			return path.Root("teams_settings").AtName("installation_id"), installationIdMissingMessage("Microsoft Teams", "a team in Microsoft Teams", teamsInstallationAttribute)
		}
	case "GoogleChat":
		if googleChatInstallationId.IsNull() {
			return path.Root("google_chat_settings").AtName("installation_id"), installationIdMissingMessage("Google Chat", "a Google Chat space", googleChatInstallationAttribute)
		}
	}
	return path.Empty(), ""
}

func installationIdMissingMessage(tool string, place string, attribute string) string {
	return fmt.Sprintf("A %s integration is created from an installation. Add the All Quiet app to %s first, then set %s to the installation id from the link in its welcome message. To manage an integration that exists already, import it.", tool, place, attribute)
}

func googleChatSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "The installation a Google Chat integration is created from. Only applicable when type is 'GoogleChat'. All Quiet returns no settings of such an integration, so an import reads none into the state.",
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"installation_id": chatInstallationIdSchema("a Google Chat space"),
		},
	}
}

func discordSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "The channels of a Discord integration. Only applicable when type is 'Discord'. Without this block Terraform leaves the settings as they are in All Quiet; removing the block does not reset them. An import reads the settings into the state, so the first plan after it shows what your configuration changes or removes; without the block that plan removes them from the state only.",
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"selected_channel_ids": schema.ListAttribute{
				MarkdownDescription: "The Discord channel IDs incidents are posted to. All Quiet refuses channels while the integration is not connected to Discord, so create the integration without them, connect it in the web app and add them afterwards. Only channels the connected bot can see are stored (see the data source `allquiet_outbound_integration_discord_channels`); the apply fails when one was not." + leftOutStaysAsItIs,
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
			},
		},
	}
}

func teamsSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Settings of a Microsoft Teams integration. Only applicable when type is 'Teams'. Such an integration is created from an installation of the All Quiet app in Microsoft Teams, which `installation_id` names. Without this block Terraform leaves the settings as they are in All Quiet; removing the block does not reset them. An import reads the settings into the state, so the first plan after it shows what your configuration changes or removes; without the block that plan removes them from the state only.",
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"installation_id": chatInstallationIdSchema("a team in Microsoft Teams"),
			"channel_ids": schema.ListAttribute{
				MarkdownDescription: "The Microsoft Teams channel IDs incidents are posted to. All Quiet accepts a new ID only when it is a channel of the Microsoft Teams team the integration is installed in (see the data source `allquiet_outbound_integration_teams_installation`)." + leftOutStaysAsItIs,
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
			},
			"is_teams_message_payload_read_only": schema.BoolAttribute{
				MarkdownDescription: "If true, the messages in Microsoft Teams carry no buttons to act on the incident." + leftOutStaysAsItIs,
				Optional:            true,
				Computed:            true,
			},
			"tag_on_call_members": schema.BoolAttribute{
				MarkdownDescription: "If true, on-call members are mentioned in the message." + leftOutStaysAsItIs,
				Optional:            true,
				Computed:            true,
			},
			"dedicated_channel": chatDedicatedChannelSchema("Microsoft Teams"),
		},
	}
}

func chatDedicatedChannelSchema(tool string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: fmt.Sprintf("Settings for creating a dedicated %s channel per incident. Without this block Terraform leaves them as they are in All Quiet; removing the block does not switch them off, set `is_enabled` to false for that.", tool),
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"is_enabled": schema.BoolAttribute{
				MarkdownDescription: fmt.Sprintf("If true, create a dedicated %s channel for each matching incident.", tool),
				Optional:            true,
			},
			"severities": schema.ListAttribute{
				MarkdownDescription: "Incident severities that trigger dedicated channel creation. Allowed values: " + strings.Join(dedicatedChannelSeverities, ", ") + "." + dedicatedChannelFirstValue("Critical"),
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
					listvalidator.UniqueValues(),
					listvalidator.ValueStringsAre(stringvalidator.OneOf(dedicatedChannelSeverities...)),
				},
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
			},
			"channel_name_prefix": schema.StringAttribute{
				MarkdownDescription: "Prefix for dedicated channel names: lower-case letters, digits and single hyphens between them, at most 20 characters." + dedicatedChannelFirstValue("'inc'"),
				Optional:            true,
				Computed:            true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(20),
					stringvalidator.RegexMatches(dedicatedChannelNamePrefix, "must consist of lower-case letters, digits and single hyphens between them"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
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
				MarkdownDescription: "Delay in seconds before archiving dedicated channels after resolve. All Quiet refuses it unless archive_on_resolve is true." + archiveDelayLeftOutIsKept,
				Optional:            true,
				Computed:            true,
				Validators: []validator.Int64{
					int64validator.Between(0, 2592000),
				},
				PlanModifiers: []planmodifier.Int64{archiveDelayFollowsArchiveOnResolve{}},
			},
		},
	}
}

// Terraform plans an attribute that the configuration leaves out as unknown as soon as anything else of the
// integration changes. Unknown is not sent, and All Quiet then replaces the stored value with its own. The other
// attributes of a dedicated channel therefore plan their stored value. The delay cannot: All Quiet stores none
// while archive_on_resolve is false and refuses one that is sent then.
type archiveDelayFollowsArchiveOnResolve struct{}

func (archiveDelayFollowsArchiveOnResolve) Description(_ context.Context) string {
	return "Left out, the stored delay is kept while archive_on_resolve is true and removed when it is false."
}

func (m archiveDelayFollowsArchiveOnResolve) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (archiveDelayFollowsArchiveOnResolve) PlanModifyInt64(ctx context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	archiveOnResolve := req.Path.ParentPath().AtName("archive_on_resolve")

	var configured types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, archiveOnResolve, &configured)...)
	stored := types.BoolNull()
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, archiveOnResolve, &stored)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	resp.PlanValue = plannedArchiveDelay(req.ConfigValue, req.PlanValue, req.StateValue, configured, stored)
}

func plannedArchiveDelay(configuredDelay types.Int64, plannedDelay types.Int64, storedDelay types.Int64, configuredArchiveOnResolve types.Bool, storedArchiveOnResolve types.Bool) types.Int64 {
	if !configuredDelay.IsNull() || !plannedDelay.IsUnknown() {
		return plannedDelay
	}

	archiveOnResolve := configuredArchiveOnResolve
	if archiveOnResolve.IsNull() {
		archiveOnResolve = storedArchiveOnResolve
	}
	if archiveOnResolve.IsNull() || archiveOnResolve.IsUnknown() {
		return plannedDelay
	}
	if !archiveOnResolve.ValueBool() {
		return types.Int64Null()
	}
	if storedDelay.IsNull() {
		return plannedDelay
	}
	return storedDelay
}

// knownStringList returns nil for a null and for an unknown list. ListToStringArray returns an empty list for an
// unknown one, which the API takes as a value.
func knownStringList(list types.List) *[]string {
	if list.IsUnknown() {
		return nil
	}
	return ListToStringArray(list)
}

func knownInt64Pointer(value types.Int64) *int64 {
	if value.IsUnknown() {
		return nil
	}
	return value.ValueInt64Pointer()
}

// An attribute that the configuration leaves out is unknown while the dedicated channel is new and is not sent, so
// that All Quiet fills in its own value. Later the plan holds the value of the state for it.
func mapChatDedicatedChannelToRequest(settings *DedicatedChannelSettings) *dedicatedChannelSettings {
	if settings == nil {
		return nil
	}
	return &dedicatedChannelSettings{
		IsEnabled:             knownBoolPointer(settings.IsEnabled),
		Severities:            knownStringList(settings.Severities),
		ChannelNamePrefix:     knownStringPointer(settings.ChannelNamePrefix),
		IsPrivate:             knownBoolPointer(settings.IsPrivate),
		InviteOnCallMembers:   knownBoolPointer(settings.InviteOnCallMembers),
		ArchiveOnResolve:      knownBoolPointer(settings.ArchiveOnResolve),
		ArchiveDelayInSeconds: knownInt64Pointer(settings.ArchiveDelayInSeconds),
	}
}

func mapDiscordSettingsToRequest(settings *DiscordSettings) *discordSettings {
	if settings == nil {
		return nil
	}
	return &discordSettings{SelectedChannelIds: knownStringList(settings.SelectedChannelIds)}
}

func mapTeamsSettingsToRequest(settings *TeamsSettings) *teamsSettingsRequest {
	if settings == nil {
		return nil
	}
	return &teamsSettingsRequest{
		InstallationId: knownStringPointer(settings.InstallationId),
		teamsSettings: teamsSettings{
			ChannelIds:                    knownStringList(settings.ChannelIds),
			IsTeamsMessagePayloadReadOnly: knownBoolPointer(settings.IsTeamsMessagePayloadReadOnly),
			TagOnCallMembers:              knownBoolPointer(settings.TagOnCallMembers),
			DedicatedChannel:              mapChatDedicatedChannelToRequest(settings.DedicatedChannel),
		},
	}
}

func mapGoogleChatSettingsToRequest(settings *GoogleChatSettings) *googleChatSettingsRequest {
	if settings == nil {
		return nil
	}
	return &googleChatSettingsRequest{InstallationId: knownStringPointer(settings.InstallationId)}
}

// The state holds a block only while the configuration does: All Quiet returns the settings of every Discord and
// Microsoft Teams integration, and keeps dedicated channels that a request leaves out. It returns nothing of Google
// Chat, whose block stays as the configuration wrote it.
func mapChatSettingsResponseToModel(ctx context.Context, response *outboundIntegrationResponse, data *OutboundIntegrationModel, priorMattermostSettings *MattermostSettings) {
	data.DiscordSettings = mapDiscordSettingsResponseToModel(ctx, response.DiscordSettings, data.DiscordSettings)
	data.TeamsSettings = mapTeamsSettingsResponseToModel(ctx, response.TeamsSettings, data.TeamsSettings)

	if response.MattermostSettings == nil || data.MattermostSettings == nil {
		return
	}
	// Without earlier settings this is an import or a data source, which show what All Quiet returns.
	if priorMattermostSettings == nil || priorMattermostSettings.DedicatedChannel != nil {
		data.MattermostSettings.DedicatedChannel = MapDedicatedChannelResponseToModel(ctx, response.MattermostSettings.DedicatedChannel)
	}
}

func mapDiscordSettingsResponseToModel(ctx context.Context, settings *discordSettings, prior *DiscordSettings) *DiscordSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &DiscordSettings{SelectedChannelIds: MapListOrEmpty(ctx, settings.SelectedChannelIds)}
}

func mapTeamsSettingsResponseToModel(ctx context.Context, settings *teamsSettings, prior *TeamsSettings) *TeamsSettings {
	if settings == nil || prior == nil {
		return prior
	}
	result := &TeamsSettings{
		InstallationId:                prior.InstallationId,
		ChannelIds:                    MapListOrEmpty(ctx, settings.ChannelIds),
		IsTeamsMessagePayloadReadOnly: types.BoolPointerValue(settings.IsTeamsMessagePayloadReadOnly),
		TagOnCallMembers:              types.BoolPointerValue(settings.TagOnCallMembers),
	}
	if prior.DedicatedChannel != nil {
		result.DedicatedChannel = MapDedicatedChannelResponseToModel(ctx, settings.DedicatedChannel)
	}
	return result
}

// A data source has no configuration, so it shows the chat settings All Quiet returns.
func showChatSettingsInDataSource(response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	if response.DiscordSettings != nil {
		data.DiscordSettings = &DiscordSettings{}
	}
	if response.TeamsSettings != nil {
		data.TeamsSettings = &TeamsSettings{DedicatedChannel: &DedicatedChannelSettings{}}
	}
}

// All Quiet stores of the requested Discord channels only those the connected bot can see and answers without an
// error. Terraform would report the difference as a bug of the provider.
func ensureDiscordChannelsWereStored(plan *OutboundIntegrationModel, response *outboundIntegrationResponse) error {
	if plan.DiscordSettings == nil || response.DiscordSettings == nil {
		return nil
	}
	requested := knownStringList(plan.DiscordSettings.SelectedChannelIds)
	if requested == nil {
		return nil
	}
	stored := []string{}
	if response.DiscordSettings.SelectedChannelIds != nil {
		stored = *response.DiscordSettings.SelectedChannelIds
	}

	notStored := []string{}
	for _, channelId := range *requested {
		if !slices.Contains(stored, channelId) {
			notStored = append(notStored, channelId)
		}
	}
	if len(notStored) == 0 {
		return nil
	}
	return fmt.Errorf("All Quiet did not store these Discord channels, because the connected bot cannot see them: %s. The data source allquiet_outbound_integration_discord_channels lists the channels it can see", strings.Join(notStored, ", "))
}
