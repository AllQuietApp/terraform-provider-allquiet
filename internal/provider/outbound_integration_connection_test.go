package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestMapOutboundIntegrationResponseToModel_Connection(t *testing.T) {
	cases := map[string]struct {
		body                  string
		hasValidConfiguration types.Bool
		isConnected           types.Bool
		installedAt           types.String
		accountId             types.String
		accountName           types.String
		accountUrl            types.String
	}{
		"connected with OAuth": {
			body:                  `{"hasValidConfiguration":true,"connection":{"installedAt":"2026-01-02T03:04:05Z","hasAccessToken":true,"provider":{"id":"T0EXAMPLE","name":"Example Workspace"}}}`,
			hasValidConfiguration: types.BoolValue(true),
			isConnected:           types.BoolValue(true),
			installedAt:           types.StringValue("2026-01-02T03:04:05Z"),
			accountId:             types.StringValue("T0EXAMPLE"),
			accountName:           types.StringValue("Example Workspace"),
			accountUrl:            types.StringNull(),
		},
		"connected through an app installation": {
			body:                  `{"hasValidConfiguration":false,"connection":{"installedAt":"2026-01-02T03:04:05Z","isConnected":true,"provider":{"id":"42","url":"https://example.invalid"}}}`,
			hasValidConfiguration: types.BoolValue(false),
			isConnected:           types.BoolValue(true),
			installedAt:           types.StringValue("2026-01-02T03:04:05Z"),
			accountId:             types.StringValue("42"),
			accountName:           types.StringNull(),
			accountUrl:            types.StringValue("https://example.invalid"),
		},
		"app removed at the provider": {
			body:                  `{"hasValidConfiguration":false,"connection":{"installedAt":"2026-01-02T03:04:05Z","isConnected":false,"removedAt":"2026-02-02T03:04:05Z"}}`,
			hasValidConfiguration: types.BoolValue(false),
			isConnected:           types.BoolValue(false),
			installedAt:           types.StringValue("2026-01-02T03:04:05Z"),
		},
		"not connected yet": {
			body:                  `{"hasValidConfiguration":false,"connection":{"hasAccessToken":false}}`,
			hasValidConfiguration: types.BoolValue(false),
			isConnected:           types.BoolValue(false),
		},
		"type without a connection": {
			body:                  `{"hasValidConfiguration":true}`,
			hasValidConfiguration: types.BoolValue(true),
		},
		"API without the fields": {
			body: `{}`,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var response outboundIntegrationResponse
			if err := json.Unmarshal([]byte(tc.body), &response); err != nil {
				t.Fatal(err)
			}

			model := OutboundIntegrationModel{ConnectedAccountName: types.StringValue("stale")}
			mapOutboundIntegrationResponseToModel(context.Background(), &response, &model)

			if !model.HasValidConfiguration.Equal(tc.hasValidConfiguration) {
				t.Errorf("has_valid_configuration: got %s, want %s", model.HasValidConfiguration, tc.hasValidConfiguration)
			}
			if !model.IsConnected.Equal(tc.isConnected) {
				t.Errorf("is_connected: got %s, want %s", model.IsConnected, tc.isConnected)
			}
			if !model.InstalledAt.Equal(tc.installedAt) {
				t.Errorf("installed_at: got %s, want %s", model.InstalledAt, tc.installedAt)
			}
			if !model.ConnectedAccountId.Equal(tc.accountId) {
				t.Errorf("connected_account_id: got %s, want %s", model.ConnectedAccountId, tc.accountId)
			}
			if !model.ConnectedAccountName.Equal(tc.accountName) {
				t.Errorf("connected_account_name: got %s, want %s", model.ConnectedAccountName, tc.accountName)
			}
			if !model.ConnectedAccountUrl.Equal(tc.accountUrl) {
				t.Errorf("connected_account_url: got %s, want %s", model.ConnectedAccountUrl, tc.accountUrl)
			}
		})
	}
}

func TestAccOutboundIntegrationConnectionStatus(t *testing.T) {
	const slack = "allquiet_outbound_integration.slack"
	const webhook = "allquiet_outbound_integration.webhook"
	config := func(name string) string {
		return `
resource "allquiet_team" "test" {
  display_name = "Connection status"
}

resource "allquiet_outbound_integration" "slack" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Slack"
}

resource "allquiet_outbound_integration" "webhook" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Webhook"
}
`
	}
	notConnected := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(slack, "has_valid_configuration", "false"),
		resource.TestCheckResourceAttr(slack, "is_connected", "false"),
		resource.TestCheckNoResourceAttr(slack, "installed_at"),
		resource.TestCheckNoResourceAttr(slack, "connected_account_id"),
		resource.TestCheckNoResourceAttr(slack, "connected_account_name"),
		resource.TestCheckResourceAttrSet(webhook, "has_valid_configuration"),
		resource.TestCheckNoResourceAttr(webhook, "is_connected"),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config("Created"), Check: notConnected},
			{Config: config("Created"), PlanOnly: true},
			{ResourceName: slack, ImportState: true, ImportStateVerify: true},
			{ResourceName: webhook, ImportState: true, ImportStateVerify: true},
			{Config: config("Renamed"), Check: notConnected},
			{Config: config("Renamed"), PlanOnly: true},
		},
	})
}
