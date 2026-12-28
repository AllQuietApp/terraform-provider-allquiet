// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const testAccWebhookTemplate = `{ "method": "POST", "url": "https://hooks.example/{{id}}" }`
const testAccWebhookOtherTemplate = `{ "method": "PUT", "url": "https://hooks.example/other/{{id}}" }`
const testAccWebhookModel = `{ "id": "81cd20be-5837-4dd8-a951-2207a025a231", "title": "Disk full" }`

func TestAccOutboundIntegrationResourceWebhookSettings(t *testing.T) {
	name := "allquiet_outbound_integration.webhook"
	signed := fmt.Sprintf(`
    template       = %q
    model          = %q
    signing_method = "HMAC_SHA256_AllQuiet"
    signing_secret = "EXAMPLE_SECRET_SIGNING"
`, testAccWebhookTemplate, testAccWebhookModel)
	unsigned := fmt.Sprintf(`
    template = %q
    model    = %q
`, testAccWebhookOtherTemplate, testAccWebhookModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOutboundIntegrationSettingsConfig("webhook", "Webhook", "webhook_settings", signed),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "webhook_settings.template", testAccWebhookTemplate),
					resource.TestCheckResourceAttr(name, "webhook_settings.model", testAccWebhookModel),
					resource.TestCheckResourceAttr(name, "webhook_settings.signing_method", "HMAC_SHA256_AllQuiet"),
					resource.TestCheckResourceAttr(name, "webhook_settings.signing_secret", "EXAMPLE_SECRET_SIGNING"),
				),
			},
			{
				ResourceName:            name,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"webhook_settings.signing_secret"},
			},
			{
				Config: testAccOutboundIntegrationSettingsConfig("webhook", "Webhook", "webhook_settings", unsigned),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "webhook_settings.template", testAccWebhookOtherTemplate),
					resource.TestCheckNoResourceAttr(name, "webhook_settings.signing_method"),
					resource.TestCheckNoResourceAttr(name, "webhook_settings.signing_secret"),
				),
			},
			{
				Config: testAccOutboundIntegrationSettingsConfig("webhook", "Webhook", "", ""),
				Check:  resource.TestCheckNoResourceAttr(name, "webhook_settings.template"),
			},
		},
	})
}

func TestAccOutboundIntegrationResourceWebhookSettings_ATemplateThatRendersNoRequestIsRefused(t *testing.T) {
	notARequest := fmt.Sprintf(`
    template = "{ \"url\": \"https://hooks.example\" }"
    model    = %q
`, testAccWebhookModel)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccOutboundIntegrationSettingsConfig("webhook", "Webhook", "webhook_settings", notARequest),
				ExpectError: regexp.MustCompile(`(?i)method`),
			},
		},
	})
}

func TestAccOutboundIntegrationResourceServiceNowSettings(t *testing.T) {
	name := "allquiet_outbound_integration.servicenow"
	withPassword := `
    username              = "integration.user"
    password              = "EXAMPLE_SECRET_SERVICENOW"
    table_name            = "problem"
    severity_for_critical = "1"
    severity_for_warning  = "2"
`
	withoutPassword := `
    username              = "integration.user"
    severity_for_critical = "1"
    severity_for_warning  = "3"
`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOutboundIntegrationSettingsConfig("servicenow", "ServiceNow", "servicenow_settings", withPassword),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "servicenow_settings.username", "integration.user"),
					resource.TestCheckResourceAttr(name, "servicenow_settings.password", "EXAMPLE_SECRET_SERVICENOW"),
					resource.TestCheckResourceAttr(name, "servicenow_settings.table_name", "problem"),
					resource.TestCheckResourceAttr(name, "servicenow_settings.state_field_name", "state"),
					resource.TestCheckResourceAttr(name, "servicenow_settings.close_code_field_name", "close_code"),
					resource.TestCheckResourceAttr(name, "servicenow_settings.close_notes_field_name", "close_notes"),
					resource.TestCheckResourceAttr(name, "servicenow_settings.severity_field_name", "urgency"),
					resource.TestCheckResourceAttr(name, "servicenow_settings.severity_for_critical", "1"),
					resource.TestCheckNoResourceAttr(name, "servicenow_settings.severity_for_minor"),
				),
			},
			{
				ResourceName:            name,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"servicenow_settings.password"},
			},
			{
				Config: testAccOutboundIntegrationSettingsConfig("servicenow", "ServiceNow", "servicenow_settings", withoutPassword),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "servicenow_settings.table_name", "incident"),
					resource.TestCheckResourceAttr(name, "servicenow_settings.severity_for_warning", "3"),
					resource.TestCheckNoResourceAttr(name, "servicenow_settings.password"),
				),
			},
			{
				Config: testAccOutboundIntegrationSettingsConfig("servicenow", "ServiceNow", "", ""),
				Check:  resource.TestCheckNoResourceAttr(name, "servicenow_settings.username"),
			},
		},
	})
}

func TestAccOutboundIntegrationResourceServiceNowSettings_AnInstanceUrlWithATrailingSlashPlansNoChange(t *testing.T) {
	name := "allquiet_outbound_integration.servicenow"
	settings := `
    instance_url = "https://example.service-now.com/"
    username     = "integration.user"
`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOutboundIntegrationSettingsConfig("servicenow", "ServiceNow", "servicenow_settings", settings),
				Check:  resource.TestCheckResourceAttr(name, "servicenow_settings.instance_url", "https://example.service-now.com/"),
			},
		},
	})
}

func TestAccOutboundIntegrationResourceZapier(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOutboundIntegrationSettingsConfig("zapier", "Zapier", "", ""),
				Check:  resource.TestCheckResourceAttr("allquiet_outbound_integration.zapier", "type", "Zapier"),
			},
			{
				ResourceName:      "allquiet_outbound_integration.zapier",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccOutboundIntegrationSettingsConfig(resourceName string, integrationType string, settingsAttribute string, settings string) string {
	block := ""
	if settingsAttribute != "" {
		block = fmt.Sprintf("  %s = {%s  }\n", settingsAttribute, settings)
	}

	return fmt.Sprintf(`
resource "allquiet_team" "test" {
  display_name = "Outbound settings"
}

resource "allquiet_outbound_integration" %[1]q {
  display_name = "Outbound settings (%[2]s)"
  team_id      = allquiet_team.test.id
  type         = %[2]q
%[3]s}
`, resourceName, integrationType, block)
}
