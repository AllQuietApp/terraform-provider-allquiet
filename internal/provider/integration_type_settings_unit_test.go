package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const typeSettingsIntegrationId = "5f0d6f0e-4a55-4a44-8a9e-0a5d6c1f2b3c"

func checklyIntegration(secret types.String) *IntegrationModel {
	return &IntegrationModel{
		Labels:              types.ListNull(types.StringType),
		DisplayName:         types.StringValue("Checkly"),
		Type:                types.StringValue("Checkly"),
		IntegrationSettings: &IntegrationSettingsModel{Checkly: &ChecklySettingsModel{WebhookSecret: secret}},
	}
}

func integrationWithoutSettings() *IntegrationModel {
	return &IntegrationModel{Id: types.StringValue(typeSettingsIntegrationId), DisplayName: types.StringValue("Managed"), Labels: types.ListNull(types.StringType)}
}

func TestChecklySettingsCreate_TheWebhookSecretInTheRequest(t *testing.T) {
	cases := map[string]struct {
		plan     *IntegrationModel
		expected string
		absent   string
	}{
		"a secret is sent":                       {checklyIntegration(types.StringValue("EXAMPLE_SECRET_checkly")), `"checkly":{"webhookSecret":"EXAMPLE_SECRET_checkly"}`, ""},
		"a block without secret sends no secret": {checklyIntegration(types.StringNull()), `"checkly":{}`, "webhookSecret"},
		"no block sends no checkly":              {integrationWithoutSettings(), `"integrationSettings":null`, "checkly"},
		"a block that All Quiet fills is not sent": {&IntegrationModel{IntegrationSettings: &IntegrationSettingsModel{
			Honeycomb: &HoneycombSettingsModel{}, Netdata: &NetdataSettingsModel{}, AmazonCloudWatch: &AmazonCloudWatchSettingsModel{},
		}}, `"integrationSettings":{`, "honeycomb"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := requestJSON(t, mapIntegrationCreateRequest(tc.plan))
			if !strings.Contains(body, tc.expected) {
				t.Errorf("expected %s in %s", tc.expected, body)
			}
			if tc.absent != "" && strings.Contains(body, tc.absent) {
				t.Errorf("expected no %s in %s", tc.absent, body)
			}
			for _, filled := range []string{"hasWebhookSecret", "netdata", "amazonCloudWatch"} {
				if strings.Contains(body, filled) {
					t.Errorf("expected no %s in %s", filled, body)
				}
			}
		})
	}
}

func TestChecklySettingsUpdate_ASecretThatLeftTheConfigurationIsCleared(t *testing.T) {
	supplied := types.StringValue("EXAMPLE_SECRET_checkly")
	cases := map[string]struct {
		plan     *IntegrationModel
		prior    *IntegrationModel
		expected string
		absent   string
	}{
		"the attribute left":                      {checklyIntegration(types.StringNull()), checklyIntegration(supplied), `"checkly":{"webhookSecret":""}`, ""},
		"the block left":                          {&IntegrationModel{IntegrationSettings: &IntegrationSettingsModel{}}, checklyIntegration(supplied), `"checkly":{"webhookSecret":""}`, ""},
		"the settings left":                       {integrationWithoutSettings(), checklyIntegration(supplied), `"checkly":{"webhookSecret":""}`, ""},
		"the secret changed":                      {checklyIntegration(types.StringValue("EXAMPLE_SECRET_other")), checklyIntegration(supplied), `"checkly":{"webhookSecret":"EXAMPLE_SECRET_other"}`, ""},
		"never supplied, the stored one is kept":  {checklyIntegration(types.StringNull()), checklyIntegration(types.StringNull()), `"checkly":{}`, "webhookSecret"},
		"never configured, nothing is sent":       {integrationWithoutSettings(), integrationWithoutSettings(), `"integrationSettings":null`, "checkly"},
		"imported and the block left, kept as is": {integrationWithoutSettings(), checklyIntegration(types.StringNull()), `"integrationSettings":null`, "checkly"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := requestJSON(t, mapIntegrationUpdateRequest(tc.plan, tc.prior))
			if !strings.Contains(body, tc.expected) {
				t.Errorf("expected %s in %s", tc.expected, body)
			}
			if tc.absent != "" && strings.Contains(body, tc.absent) {
				t.Errorf("expected no %s in %s", tc.absent, body)
			}
		})
	}
}

func readIntegrationState(t *testing.T, body string, state *IntegrationModel) *IntegrationModel {
	t.Helper()
	var response integrationResponse
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	mapIntegrationResponseToState(context.Background(), &response, state)
	return state
}

func integrationAnswer(integrationType string, settings string) string {
	return `{
  "id": "` + typeSettingsIntegrationId + `", "displayName": "Managed", "teamId": "0d7d3b7c-11c2-4a55-9f0e-6f2f4a1f7f10", "type": "` + integrationType + `",
  "isMuted": false, "isInMaintenance": false, "webhookUrl": "https://allquiet.example/api/webhook/EXAMPLE",
  "category": "CallRoutingNumber", "readOnly": false, "supportsPayloadMapping": true,
  "createdAt": "2026-01-02T03:04:05Z", "updatedAt": "2026-02-03T04:05:06Z", "isPaused": true, "isCurrentlySnoozed": true,
  "maintenanceStatus": { "isInMaintenance": true, "isMuted": false, "currentMaintenanceWindowIds": ["9a1f4c0e-6f44-4a52-8a5b-2d6d7c8e9f01"] },
  "integrationSettings": ` + settings + `
}`
}

func assertFitsTheIntegrationSchema(t *testing.T, model *IntegrationModel) {
	t.Helper()
	var schema resource.SchemaResponse
	NewIntegration().Schema(context.Background(), resource.SchemaRequest{}, &schema)
	state := tfsdk.State{Schema: schema.Schema}
	if diagnostics := state.Set(context.Background(), model); diagnostics.HasError() {
		t.Fatalf("the state does not fit the schema: %v", diagnostics)
	}
}

func TestIntegrationRead_HoldsWhatAllQuietSaysAboutTheIntegration(t *testing.T) {
	refreshed := readIntegrationState(t, integrationAnswer("Webhook", "null"), integrationWithoutSettings())

	if refreshed.Category.ValueString() != "CallRoutingNumber" || refreshed.ReadOnly.IsNull() || refreshed.ReadOnly.ValueBool() || !refreshed.SupportsPayloadMapping.ValueBool() {
		t.Errorf("unexpected category %s, read_only %s and supports_payload_mapping %s", refreshed.Category, refreshed.ReadOnly, refreshed.SupportsPayloadMapping)
	}
	assertFitsTheIntegrationSchema(t, refreshed)

	older := readIntegrationState(t, `{"id": "`+typeSettingsIntegrationId+`", "displayName": "Managed", "type": "Webhook"}`, integrationWithoutSettings())
	if !older.Category.IsNull() || !older.ReadOnly.IsNull() || !older.SupportsPayloadMapping.IsNull() {
		t.Errorf("expected nothing for what All Quiet does not return, got %s, %s and %s", older.Category, older.ReadOnly, older.SupportsPayloadMapping)
	}
}

func TestIntegrationRead_ARefreshHoldsATypeSettingsBlockOnlyWhileTheConfigurationDoes(t *testing.T) {
	answers := map[string]string{
		"Checkly":          `{ "checkly": { "hasWebhookSecret": true } }`,
		"Honeycomb":        `{ "honeycomb": { "hasSharedSecret": true } }`,
		"Netdata":          `{ "netdata": { "hasChallengeSecret": true } }`,
		"AmazonCloudWatch": `{ "amazonCloudWatch": { "isSubscriptionConfirmed": true } }`,
	}
	for integrationType, settings := range answers {
		refreshed := readIntegrationState(t, integrationAnswer(integrationType, settings), integrationWithoutSettings())
		if refreshed.IntegrationSettings != nil {
			t.Errorf("%s: expected no integration_settings in the state of a configuration without them, got %+v", integrationType, refreshed.IntegrationSettings)
		}
	}

	configured := integrationWithoutSettings()
	configured.IntegrationSettings = &IntegrationSettingsModel{
		Honeycomb: &HoneycombSettingsModel{HasSharedSecret: types.BoolUnknown()},
		Netdata:   &NetdataSettingsModel{HasChallengeSecret: types.BoolUnknown()},
	}
	refreshed := readIntegrationState(t, integrationAnswer("Honeycomb", answers["Honeycomb"]), configured)
	if refreshed.IntegrationSettings == nil || refreshed.IntegrationSettings.Honeycomb == nil || !refreshed.IntegrationSettings.Honeycomb.HasSharedSecret.ValueBool() {
		t.Fatalf("expected has_shared_secret in the configured block, got %+v", refreshed.IntegrationSettings)
	}
	if refreshed.IntegrationSettings.Netdata == nil || !refreshed.IntegrationSettings.Netdata.HasChallengeSecret.IsNull() {
		t.Errorf("expected the block of another type to stay, with nothing in it, got %+v", refreshed.IntegrationSettings.Netdata)
	}
	if refreshed.IntegrationSettings.Checkly != nil || refreshed.IntegrationSettings.AmazonCloudWatch != nil {
		t.Errorf("expected no block that the configuration does not have, got %+v", refreshed.IntegrationSettings)
	}
	assertFitsTheIntegrationSchema(t, refreshed)

	confirmed := integrationWithoutSettings()
	confirmed.IntegrationSettings = &IntegrationSettingsModel{AmazonCloudWatch: &AmazonCloudWatchSettingsModel{IsSubscriptionConfirmed: types.BoolValue(false)}}
	refreshed = readIntegrationState(t, integrationAnswer("AmazonCloudWatch", answers["AmazonCloudWatch"]), confirmed)
	if !refreshed.IntegrationSettings.AmazonCloudWatch.IsSubscriptionConfirmed.ValueBool() {
		t.Error("expected a refresh to show that Amazon confirmed the subscription")
	}
}

func TestIntegrationRead_TheChecklyWebhookSecretStaysAsConfigured(t *testing.T) {
	configured := checklyIntegration(types.StringValue("EXAMPLE_SECRET_checkly"))

	refreshed := readIntegrationState(t, integrationAnswer("Checkly", `{ "checkly": { "hasWebhookSecret": true } }`), configured)
	checkly := refreshed.IntegrationSettings.Checkly
	if checkly.WebhookSecret.ValueString() != "EXAMPLE_SECRET_checkly" || !checkly.HasWebhookSecret.ValueBool() {
		t.Errorf("expected the configured secret and the flag, got %s and %s", checkly.WebhookSecret, checkly.HasWebhookSecret)
	}

	removedElsewhere := readIntegrationState(t, integrationAnswer("Checkly", `{ "checkly": { "hasWebhookSecret": false } }`), configured)
	checkly = removedElsewhere.IntegrationSettings.Checkly
	if !checkly.WebhookSecret.IsNull() || checkly.HasWebhookSecret.ValueBool() || checkly.HasWebhookSecret.IsNull() {
		t.Errorf("expected a secret that was removed elsewhere to leave the state, got %s and %s", checkly.WebhookSecret, checkly.HasWebhookSecret)
	}
}

// An import leaves a state that holds the id and nothing else.
func TestIntegrationRead_AnImportHoldsTheReturnedTypeSettingsWithoutCredentials(t *testing.T) {
	imported := func(integrationType string, settings string) *IntegrationSettingsModel {
		state := readIntegrationState(t, integrationAnswer(integrationType, settings), &IntegrationModel{Id: types.StringValue(typeSettingsIntegrationId)})
		assertFitsTheIntegrationSchema(t, state)
		if state.IntegrationSettings == nil {
			t.Fatalf("%s: expected the returned settings in the state of an import", integrationType)
		}
		return state.IntegrationSettings
	}

	checkly := imported("Checkly", `{ "checkly": { "hasWebhookSecret": true } }`).Checkly
	if checkly == nil || !checkly.HasWebhookSecret.ValueBool() || !checkly.WebhookSecret.IsNull() {
		t.Errorf("expected the flag and no secret, got %+v", checkly)
	}
	if honeycomb := imported("Honeycomb", `{ "honeycomb": { "hasSharedSecret": true } }`).Honeycomb; honeycomb == nil || !honeycomb.HasSharedSecret.ValueBool() {
		t.Errorf("expected has_shared_secret, got %+v", honeycomb)
	}
	if netdata := imported("Netdata", `{ "netdata": { "hasChallengeSecret": true } }`).Netdata; netdata == nil || !netdata.HasChallengeSecret.ValueBool() {
		t.Errorf("expected has_challenge_secret, got %+v", netdata)
	}
	cloudWatch := imported("AmazonCloudWatch", `{ "amazonCloudWatch": { "isSubscriptionConfirmed": false } }`).AmazonCloudWatch
	if cloudWatch == nil || cloudWatch.IsSubscriptionConfirmed.IsNull() || cloudWatch.IsSubscriptionConfirmed.ValueBool() {
		t.Errorf("expected is_subscription_confirmed false, got %+v", cloudWatch)
	}
}

func TestIntegrationDataSource_ShowsTheStateOfTheIntegrationAndTheReturnedTypeSettings(t *testing.T) {
	var response integrationResponse
	if err := json.Unmarshal([]byte(integrationAnswer("Honeycomb", `{ "honeycomb": { "hasSharedSecret": true } }`)), &response); err != nil {
		t.Fatal(err)
	}
	var data IntegrationDataSourceModel

	mapIntegrationResponseToDataSourceModel(context.Background(), &response, &data)

	if data.IntegrationSettings == nil || data.IntegrationSettings.Honeycomb == nil || !data.IntegrationSettings.Honeycomb.HasSharedSecret.ValueBool() {
		t.Fatalf("expected the returned settings, got %+v", data.IntegrationSettings)
	}
	if data.CreatedAt.ValueString() != "2026-01-02T03:04:05Z" || data.UpdatedAt.ValueString() != "2026-02-03T04:05:06Z" {
		t.Errorf("unexpected created_at %s and updated_at %s", data.CreatedAt, data.UpdatedAt)
	}
	if !data.IsPaused.ValueBool() || !data.IsCurrentlySnoozed.ValueBool() {
		t.Errorf("unexpected is_paused %s and is_currently_snoozed %s", data.IsPaused, data.IsCurrentlySnoozed)
	}
	status := data.MaintenanceStatus
	if status == nil || !status.IsInMaintenance.ValueBool() || status.IsMuted.ValueBool() || listValues(t, status.CurrentMaintenanceWindowIds) != "9a1f4c0e-6f44-4a52-8a5b-2d6d7c8e9f01" {
		t.Errorf("unexpected maintenance_status %+v", status)
	}

	var schema datasource.SchemaResponse
	NewIntegrationDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &schema)
	state := tfsdk.State{Schema: schema.Schema}
	if diagnostics := state.Set(context.Background(), &data); diagnostics.HasError() {
		t.Fatalf("the data source does not fit its schema: %v", diagnostics)
	}

	settings, ok := schema.Schema.Attributes["integration_settings"].(datasourceschema.SingleNestedAttribute)
	if !ok {
		t.Fatal("integration_settings of the data source is no nested attribute")
	}
	checkly, ok := settings.Attributes["checkly"].(datasourceschema.SingleNestedAttribute)
	if !ok {
		t.Fatal("integration_settings.checkly of the data source is no nested attribute")
	}
	if description := checkly.Attributes["webhook_secret"].GetMarkdownDescription(); !strings.Contains(description, "Always empty") {
		t.Errorf("expected the data source to say that the webhook secret is never returned, got %q", description)
	}
}

func planIntegration(t *testing.T, stored *IntegrationModel, configured *IntegrationModel) resource.ModifyPlanResponse {
	t.Helper()
	ctx := context.Background()
	var schema resource.SchemaResponse
	NewIntegration().Schema(ctx, resource.SchemaRequest{}, &schema)

	raw := func(model *IntegrationModel) tfsdk.State {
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
	(&Integration{}).ModifyPlan(ctx, request, &response)
	return response
}

func TestIntegrationPlan_SaysThatATypeSettingsBlockWithoutConfigurationLeavesOnlyTheState(t *testing.T) {
	imported := integrationWithoutSettings()
	imported.IntegrationSettings = &IntegrationSettingsModel{
		Checkly:   &ChecklySettingsModel{HasWebhookSecret: types.BoolValue(true)},
		Honeycomb: &HoneycombSettingsModel{HasSharedSecret: types.BoolValue(true)},
	}

	withoutBlocks := planIntegration(t, imported, integrationWithoutSettings())
	if withoutBlocks.Diagnostics.HasError() || withoutBlocks.Diagnostics.WarningsCount() != 2 {
		t.Fatalf("expected two warnings, got %v", withoutBlocks.Diagnostics)
	}
	for _, warning := range withoutBlocks.Diagnostics.Warnings() {
		if !strings.Contains(warning.Detail(), "from the Terraform state only") || !strings.Contains(warning.Detail(), "All Quiet keeps what it holds") {
			t.Errorf("unexpected warning %q", warning.Detail())
		}
	}

	if managed := planIntegration(t, imported, imported); len(managed.Diagnostics) != 0 {
		t.Errorf("expected no diagnostics for blocks the configuration has, got %v", managed.Diagnostics)
	}

	supplied := checklyIntegration(types.StringValue("EXAMPLE_SECRET_checkly"))
	if cleared := planIntegration(t, supplied, integrationWithoutSettings()); len(cleared.Diagnostics) != 0 {
		t.Errorf("expected no warning when the apply clears the secret that Terraform set, got %v", cleared.Diagnostics)
	}
}

func TestIntegrationTypes_NameTheSettingsBlockAsTheResourceDoes(t *testing.T) {
	var schema resource.SchemaResponse
	NewIntegration().Schema(context.Background(), resource.SchemaRequest{}, &schema)
	settings, ok := schema.Schema.Attributes["integration_settings"].(resourceschema.SingleNestedAttribute)
	if !ok {
		t.Fatal("integration_settings is no nested attribute")
	}
	for returned, block := range integrationSettingsBlockNames {
		if _, found := settings.Attributes[block]; !found {
			t.Errorf("integration_settings has no block %s for %s", block, returned)
		}
	}

	later := "aBlockOfALaterVersion"
	if name := integrationSettingsBlockName(&later); name != nil {
		t.Errorf("expected no name for a block this provider does not have, got %s", *name)
	}
	if integrationSettingsBlockName(nil) != nil {
		t.Error("expected no name for a type without settings")
	}
}

func TestIntegrationTypesDataSource_AsksForACategoryAndReadsTheNewFields(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		_, _ = w.Write([]byte(`{"items":[
  {"id":"AmazonCloudWatch","displayName":"Amazon CloudWatch","category":null,"createdThroughOutboundIntegration":false,"settingsBlock":"amazonCloudWatch"},
  {"id":"Twilio","displayName":"Twilio","category":"CallRoutingNumber","createdThroughOutboundIntegration":false,"settingsBlock":"twilio"},
  {"id":"Slack","displayName":"Slack","createdThroughOutboundIntegration":true}
]}`))
	}))
	defer server.Close()
	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")

	read := func(data IntegrationTypesModel) IntegrationTypesModel {
		if err := readIntegrationTypes(context.Background(), client, &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	all := read(IntegrationTypesModel{})
	read(IntegrationTypesModel{Category: types.StringValue("CallRoutingNumber")})
	read(IntegrationTypesModel{ExcludedCategory: types.StringValue("Call Routing&x=1")})

	wanted := []string{"/inbound-integration/types", "/inbound-integration/types?category=CallRoutingNumber", "/inbound-integration/types?excludedCategory=Call+Routing%26x%3D1"}
	if strings.Join(asked, " ") != strings.Join(wanted, " ") {
		t.Errorf("expected the requests %v, got %v", wanted, asked)
	}

	if len(all.Types) != 3 {
		t.Fatalf("expected three types, got %+v", all.Types)
	}
	cloudWatch, twilio, slack := all.Types[0], all.Types[1], all.Types[2]
	if cloudWatch.Category != nil || cloudWatch.SettingsBlock == nil || *cloudWatch.SettingsBlock != "amazon_cloudwatch" || cloudWatch.CreatedThroughOutboundIntegration {
		t.Errorf("unexpected Amazon CloudWatch %+v", cloudWatch)
	}
	if twilio.Category == nil || *twilio.Category != "CallRoutingNumber" || twilio.SettingsBlock == nil || *twilio.SettingsBlock != "twilio" {
		t.Errorf("unexpected Twilio %+v", twilio)
	}
	if slack.Category != nil || slack.SettingsBlock != nil || !slack.CreatedThroughOutboundIntegration {
		t.Errorf("unexpected Slack %+v", slack)
	}

	var schema datasource.SchemaResponse
	NewIntegrationTypesDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &schema)
	state := tfsdk.State{Schema: schema.Schema}
	if diagnostics := state.Set(context.Background(), &all); diagnostics.HasError() {
		t.Fatalf("the data source does not fit its schema: %v", diagnostics)
	}
}
