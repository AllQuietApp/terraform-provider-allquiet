// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func outboundSettingsUpdateJSON(t *testing.T, plan *OutboundIntegrationModel, prior *OutboundIntegrationModel) string {
	t.Helper()
	request := mapOutboundIntegrationCreateRequest(plan)
	clearOutboundCredentialsMissingInPlan(request, plan, prior)
	return requestJSON(t, request)
}

func readOutboundSettings(t *testing.T, body string, state *OutboundIntegrationModel) *OutboundIntegrationModel {
	t.Helper()
	var response outboundIntegrationResponse
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	mapOutboundIntegrationResponseToModel(context.Background(), &response, state)
	dropOutboundCredentialsRemovedElsewhere(&response, state)
	return state
}

func TestWebhookSettingsUpdate_TheSigningSecretInTheRequest(t *testing.T) {
	signed := &WebhookSettings{
		Template:      types.StringValue("template"),
		Model:         types.StringValue("{}"),
		SigningMethod: types.StringValue("HMAC_SHA256_AllQuiet"),
		SigningSecret: types.StringValue("EXAMPLE_SECRET_SIGNING"),
	}
	withoutSecret := &WebhookSettings{Template: signed.Template, Model: signed.Model, SigningMethod: signed.SigningMethod}

	cases := map[string]struct {
		plan    *WebhookSettings
		prior   *WebhookSettings
		want    string
		notWant string
	}{
		"sent while configured":              {signed, signed, `"signingSecret":"EXAMPLE_SECRET_SIGNING"`, ""},
		"cleared when the attribute is gone": {withoutSecret, signed, `"signingSecret":""`, ""},
		"left out when never supplied":       {withoutSecret, withoutSecret, `"signingSecret":null`, ""},
		"no settings when the block is gone": {nil, signed, `"displayName"`, "webhookSettings"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := outboundSettingsUpdateJSON(t, &OutboundIntegrationModel{WebhookSettings: tc.plan}, &OutboundIntegrationModel{WebhookSettings: tc.prior})
			if !strings.Contains(body, tc.want) {
				t.Errorf("request does not contain %s", tc.want)
			}
			if tc.notWant != "" && strings.Contains(body, tc.notWant) {
				t.Errorf("request contains %s", tc.notWant)
			}
		})
	}
}

func TestServiceNowSettingsUpdate_ThePasswordIsNeverSentEmpty(t *testing.T) {
	supplied := &ServiceNowSettings{Username: types.StringValue("integration.user"), Password: types.StringValue("EXAMPLE_SECRET_SERVICENOW")}
	withoutPassword := &ServiceNowSettings{Username: supplied.Username}

	sent := outboundSettingsUpdateJSON(t, &OutboundIntegrationModel{ServiceNowSettings: supplied}, &OutboundIntegrationModel{ServiceNowSettings: supplied})
	if !strings.Contains(sent, `"password":"EXAMPLE_SECRET_SERVICENOW"`) {
		t.Error("expected the configured password in the request")
	}

	removed := outboundSettingsUpdateJSON(t, &OutboundIntegrationModel{ServiceNowSettings: withoutPassword}, &OutboundIntegrationModel{ServiceNowSettings: supplied})
	if strings.Contains(removed, `"password"`) {
		t.Error("expected no password in the request, All Quiet refuses an empty one")
	}
}

func TestOutboundSettingsRead_TheStateHoldsABlockOnlyWhileTheConfigurationDoes(t *testing.T) {
	body := `{"webhookSettings":{"template":"returned","model":"{}","hasSigningSecret":false},"serviceNowSettings":{"username":"returned.user","tableName":"incident","hasPassword":true}}`

	unmanaged := readOutboundSettings(t, body, &OutboundIntegrationModel{})
	if unmanaged.WebhookSettings != nil || unmanaged.ServiceNowSettings != nil {
		t.Fatal("expected no settings in the state of a configuration without the blocks")
	}

	managed := readOutboundSettings(t, body, &OutboundIntegrationModel{
		WebhookSettings:    &WebhookSettings{Template: types.StringValue("configured"), SigningSecret: types.StringValue("EXAMPLE_SECRET_SIGNING")},
		ServiceNowSettings: &ServiceNowSettings{Username: types.StringValue("configured.user"), Password: types.StringValue("EXAMPLE_SECRET_SERVICENOW")},
	})
	if managed.WebhookSettings.Template.ValueString() != "returned" || managed.ServiceNowSettings.Username.ValueString() != "returned.user" {
		t.Error("expected the returned template and user name in the state")
	}
	if !managed.WebhookSettings.SigningSecret.IsNull() {
		t.Error("expected a signing secret that was removed elsewhere to leave the state")
	}
	if managed.ServiceNowSettings.Password.ValueString() != "EXAMPLE_SECRET_SERVICENOW" {
		t.Error("expected the configured password to stay in the state while it is set")
	}
}

func TestOutboundSettingsRead_ValuesAllQuietDoesNotReturnStayAsConfigured(t *testing.T) {
	state := readOutboundSettings(t, `{"webhookSettings":{"hasSigningSecret":true},"serviceNowSettings":{"instanceUrl":"https://example.service-now.com","hasPassword":false}}`, &OutboundIntegrationModel{
		WebhookSettings:    &WebhookSettings{Template: types.StringValue("configured"), Model: types.StringValue("{}")},
		ServiceNowSettings: &ServiceNowSettings{InstanceUrl: types.StringValue("https://example.service-now.com/"), Username: types.StringValue("configured.user")},
	})

	if state.WebhookSettings.Template.ValueString() != "configured" || state.ServiceNowSettings.Username.ValueString() != "configured.user" {
		t.Error("expected template and user name of the configuration for a key that may not read them")
	}
	if state.ServiceNowSettings.InstanceUrl.ValueString() != "https://example.service-now.com/" {
		t.Error("expected the instance URL as the configuration spells it")
	}
}

func TestOutboundDataSource_ShowsTheReturnedSettingsWithoutCredentials(t *testing.T) {
	var response outboundIntegrationResponse
	body := `{"webhookSettings":{"template":"returned","model":"{}","signingMethod":"HMAC_SHA256_AllQuiet","hasSigningSecret":true},"serviceNowSettings":{"username":"returned.user","tableName":"incident","hasPassword":true}}`
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	data := &OutboundIntegrationModel{}

	mapOutboundIntegrationResponseWithReturnedSettings(context.Background(), &response, data)

	if data.WebhookSettings == nil || data.WebhookSettings.Template.ValueString() != "returned" || data.WebhookSettings.SigningMethod.ValueString() != "HMAC_SHA256_AllQuiet" {
		t.Fatal("expected the returned webhook settings")
	}
	if data.ServiceNowSettings == nil || data.ServiceNowSettings.TableName.ValueString() != "incident" {
		t.Fatal("expected the returned ServiceNow settings")
	}
	if !data.WebhookSettings.SigningSecret.IsNull() || !data.ServiceNowSettings.Password.IsNull() {
		t.Error("expected no credential in a data source")
	}
}

const importedOutboundIntegrationAnswer = `{
  "id": "0b0f3a52-7b0e-4f43-9d63-3f0f5d5f6a10", "displayName": "Imported", "teamId": "6a1c2f0e-58a4-4a0b-9c56-0e1d2c3b4a59", "type": "Webhook",
  "webhookSettings": { "template": "returned", "model": "{}", "signingMethod": "HMAC_SHA256_AllQuiet", "hasSigningSecret": true },
  "serviceNowSettings": { "instanceUrl": "https://example.service-now.com", "username": "returned.user", "tableName": "incident", "hasPassword": true },
  "discordSettings": { "selectedChannelIds": ["1234567890"] },
  "teamsSettings": { "channelIds": ["19:channel@thread.tacv2"], "tagOnCallMembers": true, "dedicatedChannel": { "isEnabled": true, "isPrivate": false } },
  "confluenceSettings": { "cloudId": "cloud-1", "spaceId": "space-1", "pageId": "page-1" },
  "notionSettings": { "pageId": "7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a" },
  "googleDocsSettings": { "driveFolderId": "folder-docs" },
  "googleSheetsSettings": { "driveFolderId": "folder-sheets" },
  "jiraSettings": { "projectId": "10000", "issueCreateTypeId": "10001", "createIssueEnabled": true, "resolveStatusIds": ["3"] },
  "linearSettings": { "teamId": "team-1", "createIssuePriorities": [1, 2] },
  "gitHubSettings": { "repositoryFullName": "example/repository", "repositoryId": 42 },
  "gitLabSettings": { "projectPath": "example/project", "projectId": 42 },
  "salesforceSettings": { "caseCreateStatus": "New", "resolveStatusNames": ["Closed"] }
}`

func readOutboundIntegrationState(t *testing.T, body string, state *OutboundIntegrationModel) *OutboundIntegrationModel {
	t.Helper()
	var response outboundIntegrationResponse
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	mapOutboundIntegrationResponseToState(context.Background(), &response, state)
	return state
}

// An import leaves a state that holds the id and nothing else.
func TestOutboundIntegrationRead_AnImportHoldsTheStoredSettingsOfEveryBlockWithoutCredentials(t *testing.T) {
	imported := readOutboundIntegrationState(t, importedOutboundIntegrationAnswer, &OutboundIntegrationModel{Id: types.StringValue("0b0f3a52-7b0e-4f43-9d63-3f0f5d5f6a10")})

	if imported.WebhookSettings == nil || imported.ServiceNowSettings == nil || imported.DiscordSettings == nil || imported.TeamsSettings == nil ||
		imported.ConfluenceSettings == nil || imported.NotionSettings == nil || imported.GoogleDocsSettings == nil || imported.GoogleSheetsSettings == nil ||
		imported.JiraSettings == nil || imported.LinearSettings == nil || imported.GitHubSettings == nil || imported.GitLabSettings == nil || imported.SalesforceSettings == nil {
		t.Fatalf("expected every returned settings block in the state of an import, got %+v", imported)
	}

	held := map[string]string{
		"webhook template":      imported.WebhookSettings.Template.ValueString(),
		"webhook signing":       imported.WebhookSettings.SigningMethod.ValueString(),
		"ServiceNow user":       imported.ServiceNowSettings.Username.ValueString(),
		"Discord channels":      listValues(t, imported.DiscordSettings.SelectedChannelIds),
		"Teams channels":        listValues(t, imported.TeamsSettings.ChannelIds),
		"Confluence page":       imported.ConfluenceSettings.PageId.ValueString(),
		"Notion page":           imported.NotionSettings.PageId.ValueString(),
		"Google Docs folder":    imported.GoogleDocsSettings.DriveFolderId.ValueString(),
		"Google Sheets folder":  imported.GoogleSheetsSettings.DriveFolderId.ValueString(),
		"Jira issue type":       imported.JiraSettings.IssueCreateTypeId.ValueString(),
		"Jira resolve statuses": listValues(t, imported.JiraSettings.ResolveStatusIds),
		"Linear team":           imported.LinearSettings.TeamId.ValueString(),
		"GitHub repository":     imported.GitHubSettings.RepositoryFullName.ValueString(),
		"GitLab project":        imported.GitLabSettings.ProjectPath.ValueString(),
		"Salesforce status":     imported.SalesforceSettings.CaseCreateStatus.ValueString(),
	}
	wanted := map[string]string{
		"webhook template": "returned", "webhook signing": "HMAC_SHA256_AllQuiet", "ServiceNow user": "returned.user",
		"Discord channels": "1234567890", "Teams channels": "19:channel@thread.tacv2", "Confluence page": "page-1",
		"Notion page": "7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a", "Google Docs folder": "folder-docs", "Google Sheets folder": "folder-sheets",
		"Jira issue type": "10001", "Jira resolve statuses": "3", "Linear team": "team-1", "GitHub repository": "example/repository",
		"GitLab project": "example/project", "Salesforce status": "New",
	}
	for what, want := range wanted {
		if held[what] != want {
			t.Errorf("expected %s %q in the state, got %q", what, want, held[what])
		}
	}
	if imported.TeamsSettings.DedicatedChannel == nil || imported.TeamsSettings.DedicatedChannel.IsPrivate.ValueBool() || imported.TeamsSettings.DedicatedChannel.IsPrivate.IsNull() {
		t.Error("expected the dedicated channels of Microsoft Teams in the state")
	}
	if !imported.WebhookSettings.SigningSecret.IsNull() || !imported.ServiceNowSettings.Password.IsNull() {
		t.Error("expected no credential in the state of an import")
	}

	var schema resource.SchemaResponse
	NewOutboundIntegration().Schema(context.Background(), resource.SchemaRequest{}, &schema)
	state := tfsdk.State{Schema: schema.Schema}
	if diagnostics := state.Set(context.Background(), imported); diagnostics.HasError() {
		t.Fatalf("the state of an import does not fit the schema: %v", diagnostics)
	}
}

func TestOutboundIntegrationRead_ARefreshHoldsABlockOnlyWhileTheConfigurationDoes(t *testing.T) {
	managedWithoutBlocks := &OutboundIntegrationModel{Id: types.StringValue("0b0f3a52-7b0e-4f43-9d63-3f0f5d5f6a10"), DisplayName: types.StringValue("Managed")}

	refreshed := readOutboundIntegrationState(t, importedOutboundIntegrationAnswer, managedWithoutBlocks)

	if refreshed.WebhookSettings != nil || refreshed.ServiceNowSettings != nil || refreshed.DiscordSettings != nil || refreshed.TeamsSettings != nil ||
		refreshed.ConfluenceSettings != nil || refreshed.NotionSettings != nil || refreshed.GoogleDocsSettings != nil || refreshed.GoogleSheetsSettings != nil ||
		refreshed.JiraSettings != nil || refreshed.LinearSettings != nil || refreshed.GitHubSettings != nil || refreshed.GitLabSettings != nil || refreshed.SalesforceSettings != nil {
		t.Errorf("expected no settings block in the state of a configuration without the blocks, got %+v", refreshed)
	}
}

func planOutboundIntegration(t *testing.T, stored *OutboundIntegrationModel, configured *OutboundIntegrationModel) resource.ModifyPlanResponse {
	t.Helper()
	ctx := context.Background()
	var schema resource.SchemaResponse
	NewOutboundIntegration().Schema(ctx, resource.SchemaRequest{}, &schema)

	raw := func(model *OutboundIntegrationModel) tfsdk.State {
		state := tfsdk.State{Schema: schema.Schema}
		if diagnostics := state.Set(ctx, model); diagnostics.HasError() {
			t.Fatalf("the model does not fit the schema: %v", diagnostics)
		}
		return state
	}

	request := resource.ModifyPlanRequest{
		State:  raw(stored),
		Config: tfsdk.Config{Schema: schema.Schema, Raw: raw(configured).Raw},
		Plan:   tfsdk.Plan{Schema: schema.Schema, Raw: raw(configured).Raw},
	}
	response := resource.ModifyPlanResponse{Plan: request.Plan}
	(&OutboundIntegration{}).ModifyPlan(ctx, request, &response)
	return response
}

func TestOutboundIntegrationPlan_SaysThatABlockWithoutConfigurationLeavesOnlyTheState(t *testing.T) {
	webhook := &WebhookSettings{Template: types.StringValue("stored"), Model: types.StringValue("{}")}
	confluence := &ConfluenceSettings{CloudId: types.StringValue("cloud-1"), PageId: types.StringValue("page-1")}
	name := types.StringValue("Imported")

	imported := planOutboundIntegration(t,
		&OutboundIntegrationModel{DisplayName: name, WebhookSettings: webhook, ConfluenceSettings: confluence},
		&OutboundIntegrationModel{DisplayName: name, ConfluenceSettings: &ConfluenceSettings{CloudId: types.StringValue("cloud-1")}})

	if imported.Diagnostics.HasError() || imported.Diagnostics.WarningsCount() != 1 {
		t.Fatalf("expected one warning, got %v", imported.Diagnostics)
	}
	warning := imported.Diagnostics.Warnings()[0]
	if !strings.Contains(warning.Detail(), "no webhook_settings block") || !strings.Contains(warning.Detail(), "All Quiet keeps the settings") {
		t.Errorf("unexpected warning %q", warning.Detail())
	}

	managed := planOutboundIntegration(t,
		&OutboundIntegrationModel{DisplayName: name, WebhookSettings: webhook},
		&OutboundIntegrationModel{DisplayName: name, WebhookSettings: webhook})
	if len(managed.Diagnostics) != 0 {
		t.Errorf("expected no diagnostics for a block the configuration has, got %v", managed.Diagnostics)
	}
}
