package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The limit holds for the lookups of every tool.
const lookupRateLimit = " All Quiet answers at most 30 lookups a minute per integration; above that the provider waits and tries again."

const chatLookupNeedsAConnection = " The integration must be connected in the All Quiet web app first, and the API key needs the Administrator role in the team of the integration." + lookupRateLimit

const (
	mattermostLookupPageSize = 200
	mattermostLookupLastPage = 10000
)

func chatLookupIntegrationId(tool string) schema.StringAttribute {
	return schema.StringAttribute{
		Required:            true,
		MarkdownDescription: fmt.Sprintf("ID of the %s integration (`allquiet_outbound_integration`)", tool),
	}
}

func chatLookupPath(outboundIntegrationId types.String, lookup string) string {
	return fmt.Sprintf("/outbound-integration/%s/%s", url.PathEscape(outboundIntegrationId.ValueString()), lookup)
}

type SlackChannelModel struct {
	Id           string  `tfsdk:"id" json:"id"`
	Name         string  `tfsdk:"name" json:"name"`
	IsPrivate    bool    `tfsdk:"is_private" json:"isPrivate"`
	IsAnonymized bool    `tfsdk:"is_anonymized" json:"isAnonymized"`
	WorkspaceId  *string `tfsdk:"workspace_id" json:"workspaceId"`
}

type SlackChannelsModel struct {
	OutboundIntegrationId types.String        `tfsdk:"outbound_integration_id" json:"-"`
	Channels              []SlackChannelModel `tfsdk:"channels" json:"channels"`
}

func NewOutboundIntegrationSlackChannelsDataSource() datasource.DataSource {
	return &lookupDataSource[SlackChannelsModel]{
		name: "outbound_integration_slack_channels",
		schema: schema.Schema{
			MarkdownDescription: "The Slack channels a Slack integration can post to: the channels the All Quiet app is a member of, without the dedicated incident channels. A private channel comes without its name unless the user of a personal access token is a member of it in Slack; with an organization API key every private channel comes without its name (`is_anonymized`), so select it by its ID." + chatLookupNeedsAConnection,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": chatLookupIntegrationId("Slack"),
				"channels": readOnlyList("List of channels", map[string]schema.Attribute{
					"id":            readOnlyString("The value for the channel lists of `slack_settings`"),
					"name":          readOnlyString("Name of the channel. A fixed placeholder when `is_anonymized` is true."),
					"is_private":    schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the channel is private"},
					"is_anonymized": schema.BoolAttribute{Computed: true, MarkdownDescription: "True for a private channel whose name the API key may not see"},
					"workspace_id":  readOnlyString("The Slack workspace of the channel, for an app that is installed for a Slack organization"),
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *SlackChannelsModel) error {
			response, err := getJSON[SlackChannelsModel](ctx, client, chatLookupPath(data.OutboundIntegrationId, "slack/channels"))
			if err != nil {
				return err
			}
			data.Channels = orEmpty(response.Channels)
			return nil
		},
	}
}

type ChatChannelModel struct {
	Id   string `tfsdk:"id" json:"id"`
	Name string `tfsdk:"name" json:"name"`
}

type DiscordServerModel struct {
	Id       string             `tfsdk:"id" json:"id"`
	Name     string             `tfsdk:"name" json:"name"`
	Channels []ChatChannelModel `tfsdk:"channels" json:"channels"`
}

type DiscordChannelsModel struct {
	OutboundIntegrationId types.String         `tfsdk:"outbound_integration_id" json:"-"`
	Servers               []DiscordServerModel `tfsdk:"servers" json:"servers"`
}

func NewOutboundIntegrationDiscordChannelsDataSource() datasource.DataSource {
	return &lookupDataSource[DiscordChannelsModel]{
		name: "outbound_integration_discord_channels",
		schema: schema.Schema{
			MarkdownDescription: "The Discord servers of the connected account with the text channels the All Quiet bot can see. Only these channels can be selected in `discord_settings`." + chatLookupNeedsAConnection,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": chatLookupIntegrationId("Discord"),
				"servers": readOnlyList("List of servers", map[string]schema.Attribute{
					"id":   readOnlyString("Discord ID of the server"),
					"name": readOnlyString("Name of the server"),
					"channels": readOnlyList("The text channels of the server", map[string]schema.Attribute{
						"id":   readOnlyString("The value for `discord_settings.selected_channel_ids`"),
						"name": readOnlyString("Name of the channel"),
					}),
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *DiscordChannelsModel) error {
			response, err := getJSON[DiscordChannelsModel](ctx, client, chatLookupPath(data.OutboundIntegrationId, "discord/channels"))
			if err != nil {
				return err
			}
			data.Servers = orEmpty(response.Servers)
			for i := range data.Servers {
				data.Servers[i].Channels = orEmpty(data.Servers[i].Channels)
			}
			return nil
		},
	}
}

type MattermostTeamModel struct {
	Id            string `tfsdk:"id" json:"id"`
	Name          string `tfsdk:"name" json:"name"`
	IsUnavailable bool   `tfsdk:"is_unavailable" json:"isUnavailable"`
}

type MattermostTeamsModel struct {
	OutboundIntegrationId types.String          `tfsdk:"outbound_integration_id"`
	Search                types.String          `tfsdk:"search"`
	Teams                 []MattermostTeamModel `tfsdk:"teams"`
}

func NewOutboundIntegrationMattermostTeamsDataSource() datasource.DataSource {
	return &lookupDataSource[MattermostTeamsModel]{
		name: "outbound_integration_mattermost_teams",
		schema: schema.Schema{
			MarkdownDescription: "The Mattermost teams the bot of a Mattermost integration is a member of. All Quiet reads them from the server with the `base_url` and `bot_token` of `mattermost_settings`, so both must be set on the integration first. The API key needs the Administrator role in the team of the integration." + lookupRateLimit,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": chatLookupIntegrationId("Mattermost"),
				"search":                  schema.StringAttribute{Optional: true, MarkdownDescription: "Only teams whose name contains this text"},
				"teams": readOnlyList("List of teams", map[string]schema.Attribute{
					"id":             readOnlyString("The value for `mattermost_settings.selected_team_id`"),
					"name":           readOnlyString("Name of the team"),
					"is_unavailable": schema.BoolAttribute{Computed: true, MarkdownDescription: "True when the bot is no longer a member of the team"},
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *MattermostTeamsModel) error {
			lookupPath := chatLookupPath(data.OutboundIntegrationId, "mattermost/teams")
			teams, err := mattermostLookupPages[MattermostTeamModel](ctx, client, withSearch(lookupPath, data.Search), "teams")
			data.Teams = teams
			return err
		},
	}
}

type MattermostChannelModel struct {
	Id            string `tfsdk:"id" json:"id"`
	Name          string `tfsdk:"name" json:"name"`
	IsArchived    bool   `tfsdk:"is_archived" json:"isArchived"`
	IsUnavailable bool   `tfsdk:"is_unavailable" json:"isUnavailable"`
}

type MattermostChannelsModel struct {
	OutboundIntegrationId types.String             `tfsdk:"outbound_integration_id"`
	TeamId                types.String             `tfsdk:"team_id"`
	Search                types.String             `tfsdk:"search"`
	Channels              []MattermostChannelModel `tfsdk:"channels"`
}

func NewOutboundIntegrationMattermostChannelsDataSource() datasource.DataSource {
	return &lookupDataSource[MattermostChannelsModel]{
		name: "outbound_integration_mattermost_channels",
		schema: schema.Schema{
			MarkdownDescription: "The public and private channels of a Mattermost team that a Mattermost integration can post to, without the dedicated incident channels. All Quiet reads them from the server with the `base_url` and `bot_token` of `mattermost_settings`, so both must be set on the integration first. The API key needs the Administrator role in the team of the integration." + lookupRateLimit,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": chatLookupIntegrationId("Mattermost"),
				"team_id": schema.StringAttribute{
					Required:            true,
					MarkdownDescription: "ID of the Mattermost team (see the data source `allquiet_outbound_integration_mattermost_teams`). This is not an All Quiet team.",
				},
				"search": schema.StringAttribute{
					Optional:            true,
					MarkdownDescription: "Only channels whose name contains this text, which needs at least three characters",
					Validators:          []validator.String{stringvalidator.LengthAtLeast(3)},
				},
				"channels": readOnlyList("List of channels", map[string]schema.Attribute{
					"id":             readOnlyString("The value for the channel lists of `mattermost_settings`"),
					"name":           readOnlyString("Name of the channel"),
					"is_archived":    schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the channel is archived"},
					"is_unavailable": schema.BoolAttribute{Computed: true, MarkdownDescription: "True when the bot can no longer reach the channel"},
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *MattermostChannelsModel) error {
			lookupPath := AddQueryParam(chatLookupPath(data.OutboundIntegrationId, "mattermost/channels"), "teamId", data.TeamId.ValueString())
			channels, err := mattermostLookupPages[MattermostChannelModel](ctx, client, withSearch(lookupPath, data.Search), "channels")
			data.Channels = channels
			return err
		},
	}
}

type TeamsInstallationModel struct {
	OutboundIntegrationId  types.String       `tfsdk:"outbound_integration_id"`
	TeamId                 types.String       `tfsdk:"team_id"`
	TeamName               types.String       `tfsdk:"team_name"`
	Channels               []ChatChannelModel `tfsdk:"channels"`
	CanArchiveChannels     types.Bool         `tfsdk:"can_archive_channels"`
	CanTagOnCallMembers    types.Bool         `tfsdk:"can_tag_on_call_members"`
	CanNotifyOnCallMembers types.Bool         `tfsdk:"can_notify_on_call_members"`
}

type teamsInstallationResponse struct {
	Team                   ChatChannelModel   `json:"team"`
	Channels               []ChatChannelModel `json:"channels"`
	CanArchiveChannels     *bool              `json:"canArchiveChannels"`
	CanTagOnCallMembers    *bool              `json:"canTagOnCallMembers"`
	CanNotifyOnCallMembers *bool              `json:"canNotifyOnCallMembers"`
}

func NewOutboundIntegrationTeamsInstallationDataSource() datasource.DataSource {
	return &lookupDataSource[TeamsInstallationModel]{
		name: "outbound_integration_teams_installation",
		schema: schema.Schema{
			MarkdownDescription: "The Microsoft Teams team a Microsoft Teams integration is connected to, its channels without the dedicated incident channels, and what the permissions granted in Microsoft Teams allow. The integration is created by installing the All Quiet app in Microsoft Teams, and the API key needs the Administrator role in the All Quiet team of the integration." + lookupRateLimit,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": chatLookupIntegrationId("Microsoft Teams"),
				"team_id":                 readOnlyString("Microsoft Teams ID of the connected team. This is not an All Quiet team."),
				"team_name":               readOnlyString("Name of the connected team in Microsoft Teams"),
				"channels": readOnlyList("The channels of the connected team", map[string]schema.Attribute{
					"id":   readOnlyString("The value for `teams_settings.channel_ids`"),
					"name": readOnlyString("Name of the channel"),
				}),
				"can_archive_channels":       schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the granted permissions allow archiving dedicated incident channels. Not set when it could not be determined."},
				"can_tag_on_call_members":    schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the granted permissions allow tagging on-call members. Not set when it could not be determined."},
				"can_notify_on_call_members": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the granted permissions allow notifying on-call members. Not set when it could not be determined."},
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *TeamsInstallationModel) error {
			response, err := getJSON[teamsInstallationResponse](ctx, client, chatLookupPath(data.OutboundIntegrationId, "teams/installation"))
			if err != nil {
				return err
			}
			data.TeamId = types.StringValue(response.Team.Id)
			data.TeamName = types.StringValue(response.Team.Name)
			data.Channels = orEmpty(response.Channels)
			data.CanArchiveChannels = types.BoolPointerValue(response.CanArchiveChannels)
			data.CanTagOnCallMembers = types.BoolPointerValue(response.CanTagOnCallMembers)
			data.CanNotifyOnCallMembers = types.BoolPointerValue(response.CanNotifyOnCallMembers)
			return nil
		},
	}
}

// A list that All Quiet returns empty or leaves out is an empty list in the state, not a missing one.
func orEmpty[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}

func withSearch(lookupPath string, search types.String) string {
	if search.IsNull() || search.ValueString() == "" {
		return lookupPath
	}
	return AddQueryParam(lookupPath, "search", search.ValueString())
}

// mattermostLookupPages reads every page of a Mattermost lookup, which counts pages and not offsets.
func mattermostLookupPages[T any](ctx context.Context, client *AllQuietAPIClient, lookupPath string, itemsName string) ([]T, error) {
	all := []T{}
	for page := 0; page <= mattermostLookupLastPage; page++ {
		pagePath := AddQueryParam(lookupPath, "page", strconv.Itoa(page))
		pagePath = AddQueryParam(pagePath, "limit", strconv.Itoa(mattermostLookupPageSize))
		answer, err := getJSON[map[string]json.RawMessage](ctx, client, pagePath)
		if err != nil {
			return nil, err
		}

		var items []T
		if raw, ok := (*answer)[itemsName]; ok {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, fmt.Errorf("unexpected answer of %s: %w", lookupPath, err)
			}
		}
		all = append(all, items...)

		var hasMore bool
		if raw, ok := (*answer)["hasMore"]; ok {
			if err := json.Unmarshal(raw, &hasMore); err != nil {
				return nil, fmt.Errorf("unexpected answer of %s: %w", lookupPath, err)
			}
		}
		// A page can be empty although there is more: All Quiet filters a page after it has read it.
		if !hasMore {
			break
		}
	}
	return all, nil
}
