package provider

import (
	"os"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func testAccTypeSettingsTeam(name string) string {
	return `
resource "allquiet_team" "test" {
  display_name = "` + name + `"
}
`
}

func testAccChecklyConfig(name string, settings string) string {
	return testAccTypeSettingsTeam(name) + `
resource "allquiet_integration" "checkly" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Checkly"
` + settings + `
}
`
}

func TestAccIntegration_ChecklyWebhookSecret(t *testing.T) {
	name := "Checkly " + uuid.New().String()
	const address = "allquiet_integration.checkly"
	withSecret := func(secret string) string {
		return testAccChecklyConfig(name, `
  integration_settings = {
    checkly = {
      webhook_secret = "`+secret+`"
    }
  }`)
	}
	withoutSecret := testAccChecklyConfig(name, `
  integration_settings = {
    checkly = {}
  }`)

	testAccSteps(t,
		resource.TestStep{
			Config: withSecret("EXAMPLE_SECRET_checkly_one"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "integration_settings.checkly.webhook_secret", "EXAMPLE_SECRET_checkly_one"),
				resource.TestCheckResourceAttr(address, "integration_settings.checkly.has_webhook_secret", "true"),
				resource.TestCheckResourceAttr(address, "read_only", "false"),
				resource.TestCheckResourceAttrSet(address, "supports_payload_mapping"),
				resource.TestCheckNoResourceAttr(address, "category"),
			),
		},
		importStep(address, "integration_settings.checkly.webhook_secret"),
		resource.TestStep{
			Config: withSecret("EXAMPLE_SECRET_checkly_two"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "integration_settings.checkly.webhook_secret", "EXAMPLE_SECRET_checkly_two"),
				resource.TestCheckResourceAttr(address, "integration_settings.checkly.has_webhook_secret", "true"),
			),
		},
		resource.TestStep{
			Config: withoutSecret,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(address, "integration_settings.checkly.webhook_secret"),
				resource.TestCheckResourceAttr(address, "integration_settings.checkly.has_webhook_secret", "false"),
			),
		},
		resource.TestStep{
			Config: withSecret("EXAMPLE_SECRET_checkly_three"),
			Check:  resource.TestCheckResourceAttr(address, "integration_settings.checkly.has_webhook_secret", "true"),
		},
		// Without the block the secret is cleared as well, which the data source shows.
		resource.TestStep{
			Config: testAccChecklyConfig(name, "") + `
data "allquiet_integration" "checkly" {
  id = allquiet_integration.checkly.id
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(address, "integration_settings.%"),
				resource.TestCheckResourceAttr("data.allquiet_integration.checkly", "integration_settings.checkly.has_webhook_secret", "false"),
				resource.TestCheckNoResourceAttr("data.allquiet_integration.checkly", "integration_settings.checkly.webhook_secret"),
			),
		},
	)
}

func TestAccIntegration_AChecklyBlockOnAnotherTypeIsRefused(t *testing.T) {
	name := "Checkly refused " + uuid.New().String()

	testAccSteps(t, resource.TestStep{
		Config: testAccTypeSettingsTeam(name) + `
resource "allquiet_integration" "webhook" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Webhook"

  integration_settings = {
    checkly = {
      webhook_secret = "EXAMPLE_SECRET_checkly_refused"
    }
  }
}
`,
		ExpectError: regexp.MustCompile("can only be sent for an integration of type\\s+`Checkly`"),
	})
}

func testAccGeneratedSettingsConfig(name string, withBlocks bool) string {
	block := func(name string) string {
		if !withBlocks {
			return ""
		}
		return `
  integration_settings = {
    ` + name + ` = {}
  }`
	}
	return testAccTypeSettingsTeam(name) + `
resource "allquiet_integration" "honeycomb" {
  display_name = "` + name + ` Honeycomb"
  team_id      = allquiet_team.test.id
  type         = "Honeycomb"
` + block("honeycomb") + `
}

resource "allquiet_integration" "netdata" {
  display_name = "` + name + ` Netdata"
  team_id      = allquiet_team.test.id
  type         = "Netdata"
` + block("netdata") + `
}

resource "allquiet_integration" "cloudwatch" {
  display_name = "` + name + ` CloudWatch"
  team_id      = allquiet_team.test.id
  type         = "AmazonCloudWatch"
` + block("amazon_cloudwatch") + `
}

data "allquiet_integration" "honeycomb" {
  id = allquiet_integration.honeycomb.id
}

data "allquiet_integration" "cloudwatch" {
  id = allquiet_integration.cloudwatch.id
}
`
}

func TestAccIntegration_SettingsThatAllQuietFills(t *testing.T) {
	name := "Type settings " + uuid.New().String()
	emptyPlan := resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	testAccSteps(t,
		// Without a block the state of the resource holds none, and the data source shows what All Quiet returns.
		resource.TestStep{
			Config:           testAccGeneratedSettingsConfig(name, false),
			ConfigPlanChecks: emptyPlan,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr("allquiet_integration.honeycomb", "integration_settings.%"),
				resource.TestCheckResourceAttr("allquiet_integration.honeycomb", "read_only", "false"),
				resource.TestCheckResourceAttrSet("allquiet_integration.honeycomb", "supports_payload_mapping"),
				resource.TestCheckResourceAttr("data.allquiet_integration.honeycomb", "integration_settings.honeycomb.has_shared_secret", "true"),
				resource.TestCheckResourceAttr("data.allquiet_integration.cloudwatch", "integration_settings.amazon_cloudwatch.is_subscription_confirmed", "false"),
				resource.TestCheckResourceAttrSet("data.allquiet_integration.honeycomb", "created_at"),
				resource.TestCheckResourceAttr("data.allquiet_integration.honeycomb", "is_paused", "false"),
				resource.TestCheckResourceAttr("data.allquiet_integration.honeycomb", "is_currently_snoozed", "false"),
				resource.TestCheckResourceAttr("data.allquiet_integration.honeycomb", "maintenance_status.is_in_maintenance", "false"),
				resource.TestCheckResourceAttr("data.allquiet_integration.honeycomb", "maintenance_status.is_muted", "false"),
				resource.TestCheckResourceAttr("data.allquiet_integration.honeycomb", "maintenance_status.current_maintenance_window_ids.#", "0"),
			),
		},
		resource.TestStep{
			Config:           testAccGeneratedSettingsConfig(name, true),
			ConfigPlanChecks: emptyPlan,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("allquiet_integration.honeycomb", "integration_settings.honeycomb.has_shared_secret", "true"),
				resource.TestCheckResourceAttr("allquiet_integration.netdata", "integration_settings.netdata.has_challenge_secret", "true"),
				resource.TestCheckResourceAttr("allquiet_integration.cloudwatch", "integration_settings.amazon_cloudwatch.is_subscription_confirmed", "false"),
			),
		},
		importStep("allquiet_integration.honeycomb"),
		importStep("allquiet_integration.netdata"),
		importStep("allquiet_integration.cloudwatch"),
		resource.TestStep{
			Config:           testAccGeneratedSettingsConfig(name, false),
			ConfigPlanChecks: emptyPlan,
			Check:            resource.TestCheckNoResourceAttr("allquiet_integration.netdata", "integration_settings.%"),
		},
	)
}

func TestAccIntegration_ASettingsBlockOfATypeWithoutThoseSettingsStaysEmpty(t *testing.T) {
	name := "Type settings other " + uuid.New().String()

	testAccSteps(t, resource.TestStep{
		Config: testAccTypeSettingsTeam(name) + `
resource "allquiet_integration" "webhook" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Webhook"

  integration_settings = {
    honeycomb = {}
  }
}
`,
		ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		Check:            resource.TestCheckNoResourceAttr("allquiet_integration.webhook", "integration_settings.honeycomb.has_shared_secret"),
	})
}

func TestAccDataSources_IntegrationTypesWithCategoryAndSettingsBlock(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config: `
data "allquiet_integration_types" "all" {}

data "allquiet_integration_types" "call_routing" {
  category = "CallRoutingNumber"
}

data "allquiet_integration_types" "other" {
  excluded_category = "CallRoutingNumber"
}

locals {
  by_id = { for type in data.allquiet_integration_types.all.types : type.id => type }
}

output "checkly_block" {
  value = local.by_id["Checkly"].settings_block
}

output "cloudwatch_block" {
  value = local.by_id["AmazonCloudWatch"].settings_block
}

output "cronjob_block" {
  value = local.by_id["CronJobMonitor"].settings_block
}

output "webhook_has_no_block" {
  value = local.by_id["Webhook"].settings_block == null
}

output "webhook_has_no_category" {
  value = local.by_id["Webhook"].category == null
}

output "slack_comes_with_the_outbound_integration" {
  value = local.by_id["Slack"].created_through_outbound_integration
}

output "webhook_comes_with_the_outbound_integration" {
  value = local.by_id["Webhook"].created_through_outbound_integration
}

output "call_routing_categories" {
  value = join(",", distinct(data.allquiet_integration_types.call_routing.types[*].category))
}

output "other_has_call_routing" {
  value = contains([for type in data.allquiet_integration_types.other.types : coalesce(type.category, "none")], "CallRoutingNumber")
}

output "split_is_complete" {
  value = length(data.allquiet_integration_types.all.types) == length(data.allquiet_integration_types.call_routing.types) + length(data.allquiet_integration_types.other.types)
}
`,
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckOutput("checkly_block", "checkly"),
			resource.TestCheckOutput("cloudwatch_block", "amazon_cloudwatch"),
			resource.TestCheckOutput("cronjob_block", "cronjob_monitor"),
			resource.TestCheckOutput("webhook_has_no_block", "true"),
			resource.TestCheckOutput("webhook_has_no_category", "true"),
			resource.TestCheckOutput("slack_comes_with_the_outbound_integration", "true"),
			resource.TestCheckOutput("webhook_comes_with_the_outbound_integration", "false"),
			resource.TestCheckOutput("call_routing_categories", "CallRoutingNumber"),
			resource.TestCheckOutput("other_has_call_routing", "false"),
			resource.TestCheckOutput("split_is_complete", "true"),
		),
	})
}

func TestAccDataSources_IntegrationTypesExample(t *testing.T) {
	example, err := os.ReadFile("../../examples/data-sources/allquiet_integration_types/data-source.tf")
	if err != nil {
		t.Fatal(err)
	}

	testAccSteps(t, resource.TestStep{
		Config: string(example),
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrSet("data.allquiet_integration_types.all", "types.0.id"),
			resource.TestCheckResourceAttr("data.allquiet_integration_types.call_routing", "types.0.category", "CallRoutingNumber"),
		),
	})
}

func TestAccDataSources_IntegrationTypesTakeOneCategoryFilter(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config: `
data "allquiet_integration_types" "both" {
  category          = "CallRoutingNumber"
  excluded_category = "CallRoutingNumber"
}
`,
		ExpectError: regexp.MustCompile(`(?s)category.*excluded_category|excluded_category.*category`),
	})
}

// Integrations of these types were created without a settings block before the provider knew their settings.
func TestAccUpgrade_IntegrationsOfTheTypesWithNewSettingsPlanNoChange(t *testing.T) {
	released := releasedProvider(t)
	name := "Type settings upgrade " + uuid.New().String()
	config := testAccTypeSettingsTeam(name)
	for _, integrationType := range []string{"Checkly", "Honeycomb", "Netdata", "AmazonCloudWatch"} {
		config += `
resource "allquiet_integration" "` + integrationType + `" {
  display_name = "` + name + ` ` + integrationType + `"
  team_id      = allquiet_team.test.id
  type         = "` + integrationType + `"
}
`
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: config},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   config,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_integration.Honeycomb", "read_only", "false"),
					resource.TestCheckNoResourceAttr("allquiet_integration.Honeycomb", "integration_settings.%"),
				),
			},
		},
	})
}
