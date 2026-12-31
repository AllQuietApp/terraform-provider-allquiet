package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type outboundIntegrationResponse struct {
	Id                          string
	DisplayName                 string
	TeamId                      string
	Type                        string
	TriggersOnlyOnForwarded     *bool
	SkipUpdatingAfterForwarding *bool
	AnonymizeOutboundLogs       *bool `json:"anonymizeOutboundLogs"`
	TeamConnectionSettings      *teamConnectionSettings
	SlackSettings               *slackSettings                 `json:"slackSettings"`
	MattermostSettings          *mattermostSettings            `json:"mattermostSettings"`
	WebhookSettings             *webhookSettings               `json:"webhookSettings"`
	ServiceNowSettings          *serviceNowSettings            `json:"serviceNowSettings"`
	DiscordSettings             *discordSettings               `json:"discordSettings"`
	TeamsSettings               *teamsSettings                 `json:"teamsSettings"`
	ConfluenceSettings          *confluenceSettings            `json:"confluenceSettings"`
	NotionSettings              *notionSettings                `json:"notionSettings"`
	GoogleDocsSettings          *driveFolderSettings           `json:"googleDocsSettings"`
	GoogleSheetsSettings        *driveFolderSettings           `json:"googleSheetsSettings"`
	JiraSettings                *jiraSettings                  `json:"jiraSettings"`
	LinearSettings              *linearSettings                `json:"linearSettings"`
	GitHubSettings              *gitHubSettings                `json:"gitHubSettings"`
	GitLabSettings              *gitLabSettings                `json:"gitLabSettings"`
	SalesforceSettings          *salesforceSettings            `json:"salesforceSettings"`
	HasValidConfiguration       *bool                          `json:"hasValidConfiguration"`
	Connection                  *outboundIntegrationConnection `json:"connection"`
}

type outboundIntegrationConnection struct {
	InstalledAt    *string                                `json:"installedAt"`
	HasAccessToken *bool                                  `json:"hasAccessToken"`
	IsConnected    *bool                                  `json:"isConnected"`
	Provider       *outboundIntegrationConnectionProvider `json:"provider"`
}

type outboundIntegrationConnectionProvider struct {
	Id   *string `json:"id"`
	Name *string `json:"name"`
	Url  *string `json:"url"`
}

type outboundIntegrationCreateRequest struct {
	DisplayName                 string                     `json:"displayName"`
	TeamId                      string                     `json:"teamId"`
	Type                        string                     `json:"type"`
	TriggersOnlyOnForwarded     *bool                      `json:"triggersOnlyOnForwarded"`
	SkipUpdatingAfterForwarding *bool                      `json:"skipUpdatingAfterForwarding"`
	AnonymizeOutboundLogs       *bool                      `json:"anonymizeOutboundLogs"`
	TeamConnectionSettings      *teamConnectionSettings    `json:"teamConnectionSettings"`
	SlackSettings               *slackSettings             `json:"slackSettings"`
	MattermostSettings          *mattermostSettings        `json:"mattermostSettings"`
	WebhookSettings             *webhookSettings           `json:"webhookSettings,omitempty"`
	ServiceNowSettings          *serviceNowSettings        `json:"serviceNowSettings,omitempty"`
	DiscordSettings             *discordSettings           `json:"discordSettings,omitempty"`
	TeamsSettings               *teamsSettingsRequest      `json:"teamsSettings,omitempty"`
	GoogleChatSettings          *googleChatSettingsRequest `json:"googleChatSettings,omitempty"`
	ConfluenceSettings          *confluenceSettings        `json:"confluenceSettings,omitempty"`
	NotionSettings              *notionSettings            `json:"notionSettings,omitempty"`
	GoogleDocsSettings          *driveFolderSettings       `json:"googleDocsSettings,omitempty"`
	GoogleSheetsSettings        *driveFolderSettings       `json:"googleSheetsSettings,omitempty"`
	JiraSettings                *jiraSettings              `json:"jiraSettings,omitempty"`
	LinearSettings              *linearSettings            `json:"linearSettings,omitempty"`
	GitHubSettings              *gitHubSettings            `json:"gitHubSettings,omitempty"`
	GitLabSettings              *gitLabSettings            `json:"gitLabSettings,omitempty"`
	SalesforceSettings          *salesforceSettings        `json:"salesforceSettings,omitempty"`
}

func mapOutboundIntegrationCreateRequest(plan *OutboundIntegrationModel) *outboundIntegrationCreateRequest {
	return &outboundIntegrationCreateRequest{
		DisplayName:                 plan.DisplayName.ValueString(),
		TeamId:                      plan.TeamId.ValueString(),
		Type:                        plan.Type.ValueString(),
		TriggersOnlyOnForwarded:     knownBoolPointer(plan.TriggersOnlyOnForwarded),
		SkipUpdatingAfterForwarding: knownBoolPointer(plan.SkipUpdatingAfterForwarding),
		AnonymizeOutboundLogs:       knownBoolPointer(plan.AnonymizeOutboundLogs),
		TeamConnectionSettings:      MapTeamConnectionSettingsToRequest(plan.TeamConnectionSettings),
		SlackSettings:               MapSlackSettingsToRequest(plan.SlackSettings),
		MattermostSettings:          MapMattermostSettingsToRequest(plan.MattermostSettings),
		WebhookSettings:             mapWebhookSettingsToRequest(plan.WebhookSettings),
		ServiceNowSettings:          mapServiceNowSettingsToRequest(plan.ServiceNowSettings),
		DiscordSettings:             mapDiscordSettingsToRequest(plan.DiscordSettings),
		TeamsSettings:               mapTeamsSettingsToRequest(plan.TeamsSettings),
		GoogleChatSettings:          mapGoogleChatSettingsToRequest(plan.GoogleChatSettings),
		ConfluenceSettings:          mapConfluenceSettingsToRequest(plan.ConfluenceSettings),
		NotionSettings:              mapNotionSettingsToRequest(plan.NotionSettings),
		GoogleDocsSettings:          mapGoogleDriveFolderSettingsToRequest(plan.GoogleDocsSettings),
		GoogleSheetsSettings:        mapGoogleDriveFolderSettingsToRequest(plan.GoogleSheetsSettings),
		JiraSettings:                mapJiraSettingsToRequest(plan.JiraSettings),
		LinearSettings:              mapLinearSettingsToRequest(plan.LinearSettings),
		GitHubSettings:              mapGitHubSettingsToRequest(plan.GitHubSettings),
		GitLabSettings:              mapGitLabSettingsToRequest(plan.GitLabSettings),
		SalesforceSettings:          mapSalesforceSettingsToRequest(plan.SalesforceSettings),
	}
}
func (c *AllQuietAPIClient) CreateOutboundIntegrationResource(ctx context.Context, data *OutboundIntegrationModel) (*outboundIntegrationResponse, error) {
	reqBody := mapOutboundIntegrationCreateRequest(data)

	url := "/outbound-integration"
	httpResp, err := c.post(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if err := ensureCreateSuccess(httpResp, nil); err != nil {
		return nil, err
	}

	var result outboundIntegrationResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) DeleteOutboundIntegrationResource(ctx context.Context, id string) error {
	url := fmt.Sprintf("/outbound-integration/%s", url.PathEscape(id))
	httpResp, err := c.delete(ctx, url)
	if err != nil {
		return err
	}
	defer httpResp.Body.Close()

	if err := ensureDeleteSuccess(httpResp); err != nil {
		return err
	}

	return nil
}

func (c *AllQuietAPIClient) UpdateOutboundIntegrationResource(ctx context.Context, id string, data *OutboundIntegrationModel, priorState *OutboundIntegrationModel) (*outboundIntegrationResponse, error) {
	reqBody := mapOutboundIntegrationCreateRequest(data)
	clearOutboundCredentialsMissingInPlan(reqBody, data, priorState)

	url := fmt.Sprintf("/outbound-integration/%s", url.PathEscape(id))
	httpResp, err := c.put(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result outboundIntegrationResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}
	if err := ensureDiscordChannelsWereStored(data, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) GetOutboundIntegrationResource(ctx context.Context, id string) (*outboundIntegrationResponse, error) {
	url := fmt.Sprintf("/outbound-integration/%s", url.PathEscape(id))
	httpResp, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result outboundIntegrationResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}
