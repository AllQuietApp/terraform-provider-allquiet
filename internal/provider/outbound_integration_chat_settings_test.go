package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func testAccMattermostSettingsConfig(dedicatedChannel string) string {
	return testAccOutboundIntegrationSettingsConfig("mattermost", "Mattermost", "mattermost_settings", `
    send_incidents_to_mattermost     = true
    create_incidents_from_mattermost = false
    base_url                         = "https://mattermost.com"
    selected_team_id                 = "h9c4x7m2kq8w3n5t6r1yb0zdfa"
`+dedicatedChannel) + `
data "allquiet_outbound_integration" "mattermost" {
  id = allquiet_outbound_integration.mattermost.id
}
`
}

func TestAccOutboundIntegrationResourceMattermostDedicatedChannel(t *testing.T) {
	name := "allquiet_outbound_integration.mattermost"
	read := "data.allquiet_outbound_integration.mattermost"
	configured := `
    dedicated_channel = {
      is_enabled               = true
      severities               = ["Critical", "Warning"]
      channel_name_prefix      = "major"
      is_private               = false
      invite_on_call_members   = false
      archive_on_resolve       = true
      archive_delay_in_seconds = 600
    }
`
	leftOutIsKept := `
    dedicated_channel = {
      is_enabled = true
    }
`
	archivingOff := `
    dedicated_channel = {
      is_enabled         = true
      archive_on_resolve = false
    }
`
	archivingOn := `
    dedicated_channel = {
      is_enabled         = true
      archive_on_resolve = true
    }
`
	switchedOff := `
    dedicated_channel = {
      is_enabled = false
    }
`
	readOnlyMessages := `
    is_message_read_only = true
`
	holdsTheConfiguredDedicatedChannel := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.is_enabled", "true"),
		resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.severities.#", "2"),
		resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.severities.1", "Warning"),
		resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.channel_name_prefix", "major"),
		resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.is_private", "false"),
		resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.invite_on_call_members", "false"),
	)

	testAccSteps(t,
		resource.TestStep{
			Config: testAccMattermostSettingsConfig(configured),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.is_enabled", "true"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.severities.#", "2"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.severities.1", "Warning"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.channel_name_prefix", "major"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.is_private", "false"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.invite_on_call_members", "false"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.archive_on_resolve", "true"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.archive_delay_in_seconds", "600"),
			),
		},
		importStep(name),
		resource.TestStep{
			Config: testAccMattermostSettingsConfig(leftOutIsKept),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.is_enabled", "true"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.channel_name_prefix", "major"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.archive_delay_in_seconds", "600"),
			),
		},
		// Another setting changes, so Terraform plans the integration anew. What is left out stays as it is stored.
		resource.TestStep{
			Config: testAccMattermostSettingsConfig(readOnlyMessages + leftOutIsKept),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "mattermost_settings.is_message_read_only", "true"),
				holdsTheConfiguredDedicatedChannel,
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.archive_on_resolve", "true"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.archive_delay_in_seconds", "600"),
				resource.TestCheckResourceAttr(read, "mattermost_settings.dedicated_channel.is_private", "false"),
				resource.TestCheckResourceAttr(read, "mattermost_settings.dedicated_channel.archive_delay_in_seconds", "600"),
			),
		},
		// The delay is left out and stored. All Quiet refuses a delay without archiving, so it goes with the archiving.
		resource.TestStep{
			Config: testAccMattermostSettingsConfig(readOnlyMessages + archivingOff),
			Check: resource.ComposeAggregateTestCheckFunc(
				holdsTheConfiguredDedicatedChannel,
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.archive_on_resolve", "false"),
				resource.TestCheckNoResourceAttr(name, "mattermost_settings.dedicated_channel.archive_delay_in_seconds"),
			),
		},
		resource.TestStep{
			Config: testAccMattermostSettingsConfig(readOnlyMessages + archivingOn),
			Check: resource.ComposeAggregateTestCheckFunc(
				holdsTheConfiguredDedicatedChannel,
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.archive_on_resolve", "true"),
				resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.archive_delay_in_seconds", "0"),
			),
		},
		// All Quiet keeps the dedicated channels that the configuration no longer holds.
		resource.TestStep{
			Config: testAccMattermostSettingsConfig(""),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(name, "mattermost_settings.dedicated_channel.is_enabled"),
				resource.TestCheckResourceAttr(read, "mattermost_settings.dedicated_channel.is_enabled", "true"),
			),
		},
		resource.TestStep{
			Config: testAccMattermostSettingsConfig(switchedOff),
			Check:  resource.TestCheckResourceAttr(name, "mattermost_settings.dedicated_channel.is_enabled", "false"),
		},
	)
}

func testAccSlackDedicatedChannelConfig(displayName string, dedicatedChannel string) string {
	return `
resource "allquiet_team" "test" {
  display_name = "Slack dedicated channel"
}

resource "allquiet_outbound_integration" "slack" {
  display_name = "` + displayName + `"
  team_id      = allquiet_team.test.id
  type         = "Slack"

  slack_settings = {
    selected_channel_ids = ["channel1"]
    dedicated_channel = {` + dedicatedChannel + `    }
  }
}
`
}

func TestAccOutboundIntegrationResourceSlackDedicatedChannel_WhatIsLeftOutStaysAsItIsStored(t *testing.T) {
	name := "allquiet_outbound_integration.slack"
	configured := `
      is_enabled               = true
      severities               = ["Critical", "Minor"]
      channel_name_prefix      = "major"
      is_private               = false
      invite_on_call_members   = false
      archive_on_resolve       = true
      archive_delay_in_seconds = 600
`
	onlyEnabled := `
      is_enabled = true
`
	holdsTheStoredValues := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.severities.#", "2"),
		resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.severities.1", "Minor"),
		resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.channel_name_prefix", "major"),
		resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.is_private", "false"),
		resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.invite_on_call_members", "false"),
		resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.archive_on_resolve", "true"),
		resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.archive_delay_in_seconds", "600"),
	)

	testAccSteps(t,
		resource.TestStep{
			Config: testAccSlackDedicatedChannelConfig("Slack dedicated channel", configured),
			Check:  holdsTheStoredValues,
		},
		// From here on the state holds the values as a refresh reads them, as it does for values set in the web app.
		resource.TestStep{
			Config:           testAccSlackDedicatedChannelConfig("Slack dedicated channel", onlyEnabled),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
		resource.TestStep{
			Config: testAccSlackDedicatedChannelConfig("Slack dedicated channel renamed", onlyEnabled),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "display_name", "Slack dedicated channel renamed"),
				holdsTheStoredValues,
			),
		},
		resource.TestStep{
			Config: testAccSlackDedicatedChannelConfig("Slack dedicated channel renamed", onlyEnabled+`
      archive_on_resolve = false
`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.is_private", "false"),
				resource.TestCheckResourceAttr(name, "slack_settings.dedicated_channel.archive_on_resolve", "false"),
				resource.TestCheckNoResourceAttr(name, "slack_settings.dedicated_channel.archive_delay_in_seconds"),
			),
		},
	)
}

func TestAccOutboundIntegrationResourceMattermostDedicatedChannel_InvalidSettingsAreRefused(t *testing.T) {
	cases := map[string]struct {
		dedicatedChannel string
		reason           string
	}{
		"a delay for an archiving that is off": {`
    dedicated_channel = {
      is_enabled               = true
      archive_delay_in_seconds = 60
    }
`, `ArchiveDelayInSeconds\s+can\s+only\s+be\s+set`},
		"a severity that does not exist": {`
    dedicated_channel = {
      is_enabled = true
      severities = ["Catastrophic"]
    }
`, `Catastrophic`},
		"a prefix All Quiet would rewrite": {`
    dedicated_channel = {
      is_enabled          = true
      channel_name_prefix = "Major Incidents"
    }
`, `lower-case`},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			testAccSteps(t, resource.TestStep{
				Config:      testAccMattermostSettingsConfig(tc.dedicatedChannel),
				ExpectError: regexp.MustCompile(`(?s)` + tc.reason),
			})
		})
	}
}

func TestAccOutboundIntegrationResourceDiscordSettings(t *testing.T) {
	name := "allquiet_outbound_integration.discord"

	testAccSteps(t,
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("discord", "Discord", "discord_settings", "\n"),
			Check:  resource.TestCheckResourceAttr(name, "discord_settings.selected_channel_ids.#", "0"),
		},
		importStep(name),
		// Channels can be chosen only after the integration was connected in the web app.
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("discord", "Discord", "discord_settings", `
    selected_channel_ids = ["1234567890"]
`),
			ExpectError: regexp.MustCompile(`(?s)Connect\s+the\s+integration\s+to\s+Discord`),
		},
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("discord", "Discord", "", ""),
			Check:  resource.TestCheckNoResourceAttr(name, "discord_settings.selected_channel_ids.#"),
		},
	)
}

// A Microsoft Teams integration is created only by installing the app in Microsoft Teams, so no test creates one.
func TestAccOutboundIntegrationResourceChatSettings_AreRefusedOnAnIntegrationOfAnotherType(t *testing.T) {
	cases := map[string]string{"discord_settings": "Discord", "teams_settings": "Teams"}

	for settings, integrationType := range cases {
		t.Run(settings, func(t *testing.T) {
			testAccSteps(t, resource.TestStep{
				Config:      testAccOutboundIntegrationSettingsConfig("webhook", "Webhook", settings, "\n"),
				ExpectError: regexp.MustCompile(`(?s)not\s+of\s+type\s+` + integrationType),
			})
		})
	}
}

const testAccChatIntegrationsOfTheReleasedProvider = `
resource "allquiet_team" "test" {
  display_name = "Chat integrations"
}

resource "allquiet_outbound_integration" "slack" {
  display_name = "Chat integrations (Slack)"
  team_id      = allquiet_team.test.id
  type         = "Slack"

  slack_settings = {
    selected_channel_ids = ["channel1"]
    dedicated_channel = {
      is_enabled               = true
      severities               = ["Critical", "Warning"]
      channel_name_prefix      = "inc"
      is_private               = true
      invite_on_call_members   = true
      archive_on_resolve       = true
      archive_delay_in_seconds = 3600
    }
  }
}

resource "allquiet_outbound_integration" "discord" {
  display_name = "Chat integrations (Discord)"
  team_id      = allquiet_team.test.id
  type         = "Discord"
}

resource "allquiet_outbound_integration" "mattermost" {
  display_name = "Chat integrations (Mattermost)"
  team_id      = allquiet_team.test.id
  type         = "Mattermost"

  mattermost_settings = {
    send_incidents_to_mattermost     = true
    create_incidents_from_mattermost = false
    base_url                         = "https://mattermost.com"
    selected_team_id                 = "h9c4x7m2kq8w3n5t6r1yb0zdfa"
    selected_channel_ids             = ["m4n7b2v9c1x6z3l8k5j0h2g4fd"]
  }
}
`

func TestAccUpgrade_ChatIntegrationsOfTheReleasedProviderPlanNoChange(t *testing.T) {
	released := releasedProvider(t)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: testAccChatIntegrationsOfTheReleasedProvider},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   testAccChatIntegrationsOfTheReleasedProvider,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
		},
	})
}
