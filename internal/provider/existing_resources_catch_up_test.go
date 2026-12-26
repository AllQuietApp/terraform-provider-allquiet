package provider

import (
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func testAccSteps(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    steps,
	})
}

func importStep(address string, ignored ...string) resource.TestStep {
	return resource.TestStep{ResourceName: address, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: ignored}
}

const testAccCatchUpTeam = `
resource "allquiet_team" "test" {
  display_name = "Catch up"
}
`

func TestAccRouting_ConditionsAndActionsOfThePublicApi(t *testing.T) {
	config := func(rule string) string {
		return testAccCatchUpTeam + `
resource "allquiet_service" "shop" {
  display_name       = "Shop"
  public_title       = "Shop"
  public_description = "Shop"
}

resource "allquiet_routing" "test" {
  display_name = "Catch up"
  team_id      = allquiet_team.test.id
  rules        = [` + rule + `]
}
`
	}
	address := "allquiet_routing.test"
	full := config(`{
    conditions = {
      services   = [allquiet_service.shop.id]
      attributes = [
        { name = "Region", operator = "=", value = "eu", ignore_case = false },
        { name = "Stage", operator = "=", value = "prod" },
      ]
    }
    actions = {
      comment           = "Handled by the shop team"
      message_is_public = true
      add_interaction   = "Resolved"
    }
  },
  {
    conditions = { statuses = ["Open"] }
    actions    = { discard = true, delete_in_relative_in_seconds = 3600 }
  }`)
	plain := config(`{
    conditions = { statuses = ["Open"] }
    actions    = { add_interaction = "Resolved" }
  }`)

	testAccSteps(t,
		resource.TestStep{Config: full, Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair(address, "rules.0.conditions.services.0", "allquiet_service.shop", "id"),
			resource.TestCheckResourceAttr(address, "rules.0.conditions.attributes.0.ignore_case", "false"),
			resource.TestCheckResourceAttr(address, "rules.0.conditions.attributes.1.ignore_case", "true"),
			resource.TestCheckResourceAttr(address, "rules.0.actions.comment", "Handled by the shop team"),
			resource.TestCheckResourceAttr(address, "rules.0.actions.message_is_public", "true"),
			resource.TestCheckResourceAttr(address, "rules.1.actions.delete_in_relative_in_seconds", "3600"),
		)},
		importStep(address),
		resource.TestStep{Config: plain, Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckNoResourceAttr(address, "rules.0.conditions.services"),
			resource.TestCheckNoResourceAttr(address, "rules.0.actions.comment"),
			resource.TestCheckResourceAttr(address, "rules.0.actions.message_is_public", "false"),
			resource.TestCheckNoResourceAttr(address, "rules.0.actions.delete_in_relative_in_seconds"),
		)},
		resource.TestStep{Config: plain, PlanOnly: true},
	)
}

func TestAccOutboundIntegration_LogSlackAndMattermostSettings(t *testing.T) {
	config := func(name string, logs string, slack string) string {
		return testAccCatchUpTeam + `
resource "allquiet_outbound_integration" "slack" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Slack"
  ` + logs + `
  slack_settings = {
    tag_on_call_members = true
    ` + slack + `
  }
}

resource "allquiet_outbound_integration" "mattermost" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Mattermost"
  mattermost_settings = {
    send_incidents_to_mattermost     = false
    create_incidents_from_mattermost = false
    is_message_read_only             = false
  }
}
`
	}
	slack := "allquiet_outbound_integration.slack"
	set := "disable_tag_on_call_members_in_on_call_message = true"

	testAccSteps(t,
		resource.TestStep{Config: config("Created", "anonymize_outbound_logs = true", set), Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(slack, "anonymize_outbound_logs", "true"),
			resource.TestCheckResourceAttr(slack, "slack_settings.disable_tag_on_call_members_in_on_call_message", "true"),
			resource.TestCheckResourceAttrSet("allquiet_outbound_integration.mattermost", "mattermost_settings.slash_command_url"),
		)},
		importStep(slack),
		resource.TestStep{Config: config("Renamed", "", set), Check: resource.TestCheckResourceAttr(slack, "anonymize_outbound_logs", "true")},
		resource.TestStep{Config: config("Renamed", "anonymize_outbound_logs = false", ""), Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(slack, "anonymize_outbound_logs", "false"),
			resource.TestCheckNoResourceAttr(slack, "slack_settings.disable_tag_on_call_members_in_on_call_message"),
		)},
		resource.TestStep{Config: config("Renamed", "", ""), PlanOnly: true},
	)
}

func TestAccIntegration_LogResponseBody(t *testing.T) {
	config := func(line string) string {
		return testAccCatchUpTeam + `
resource "allquiet_integration" "http" {
  display_name = "Catch up"
  team_id      = allquiet_team.test.id
  type         = "HttpMonitoring"
  integration_settings = {
    http_monitoring = {
      url                     = "https://example.com"
      method                  = "GET"
      timeout_in_milliseconds = 1000
      interval_in_seconds     = 60
      is_paused               = true
      ` + line + `
    }
  }
}
`
	}
	attribute := "integration_settings.http_monitoring.log_response_body"

	testAccSteps(t,
		resource.TestStep{Config: config("log_response_body = true"), Check: resource.TestCheckResourceAttr("allquiet_integration.http", attribute, "true")},
		importStep("allquiet_integration.http"),
		resource.TestStep{Config: config(""), Check: resource.TestCheckResourceAttr("allquiet_integration.http", attribute, "false")},
	)
}

func TestAccOnCallOverride_EscalationTier(t *testing.T) {
	email := RandomizeExample("acceptance-tests@allquiet.app")
	start := time.Now().UTC().AddDate(1, 0, 0).Truncate(time.Hour)
	config := func(line string) string {
		return testAccCatchUpTeam + `
resource "allquiet_user" "test" {
  display_name = "Catch up"
  email        = "` + email + `"
}

resource "allquiet_team_membership" "test" {
  team_id = allquiet_team.test.id
  user_id = allquiet_user.test.id
  role    = "Member"
}

resource "allquiet_on_call_override" "test" {
  user_id = allquiet_team_membership.test.user_id
  team_id = allquiet_team.test.id
  type    = "online"
  start   = "` + start.Format(time.RFC3339) + `"
  end     = "` + start.AddDate(0, 0, 1).Format(time.RFC3339) + `"
  ` + line + `
}
`
	}
	address := "allquiet_on_call_override.test"

	testAccSteps(t,
		resource.TestStep{Config: config("escalation_tier = 1"), Check: resource.TestCheckResourceAttr(address, "escalation_tier", "1")},
		importStep(address),
		resource.TestStep{Config: config(""), Check: resource.TestCheckNoResourceAttr(address, "escalation_tier")},
	)
}

func TestAccTeamAndUser_CalendarPublishingSettings(t *testing.T) {
	email := RandomizeExample("acceptance-tests@allquiet.app")
	config := func(name string, settings string) string {
		return `
resource "allquiet_team" "test" {
  display_name = "` + name + `"
  ` + settings + `
}

resource "allquiet_user" "test" {
  display_name = "` + name + `"
  email        = "` + email + `"
  ` + settings + `
}
`
	}
	each := func(check func(address string) resource.TestCheckFunc) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(check("allquiet_team.test"), check("allquiet_user.test"))
	}
	published := each(func(address string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(address, "calendar_publishing_settings.is_published", "true"),
			resource.TestCheckResourceAttr(address, "calendar_publishing_settings.only_include_tier1", "true"),
		)
	})
	teamAddress := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrSet("allquiet_team.test", "calendar_publishing_settings.public_calendar_url_google"),
		resource.TestCheckResourceAttrSet("allquiet_team.test", "calendar_publishing_settings.public_calendar_url_outlook"),
		resource.TestCheckNoResourceAttr("allquiet_user.test", "calendar_publishing_settings.public_calendar_url_google"),
	)

	testAccSteps(t,
		resource.TestStep{Config: config("Created", ""), Check: each(func(address string) resource.TestCheckFunc {
			return resource.TestCheckResourceAttr(address, "calendar_publishing_settings.is_published", "false")
		})},
		resource.TestStep{Config: config("Created", "calendar_publishing_settings = { is_published = true, only_include_tier1 = true }"), Check: resource.ComposeAggregateTestCheckFunc(published, teamAddress)},
		importStep("allquiet_team.test"),
		importStep("allquiet_user.test"),
		resource.TestStep{Config: config("Renamed", ""), Check: published},
		resource.TestStep{Config: config("Renamed", "calendar_publishing_settings = { is_published = false }"), Check: each(func(address string) resource.TestCheckFunc {
			return resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "calendar_publishing_settings.is_published", "false"),
				resource.TestCheckNoResourceAttr(address, "calendar_publishing_settings.public_calendar_url_google"),
			)
		})},
	)
}

func TestAccUser_UserName(t *testing.T) {
	email := RandomizeExample("acceptance-tests@allquiet.app")
	config := func(displayName string, email string, line string) string {
		return `
resource "allquiet_user" "test" {
  display_name = "` + displayName + `"
  email        = "` + email + `"
  ` + line + `
}
`
	}
	address := "allquiet_user.test"
	name := "catch-up-" + uuid.NewString()

	testAccSteps(t,
		resource.TestStep{Config: config("Created", email, `user_name = "`+name+`"`), Check: resource.TestCheckResourceAttr(address, "user_name", name)},
		importStep(address),
		resource.TestStep{Config: config("Created", email, `user_name = "other"`), ExpectError: regexp.MustCompile(`user_name\s+cannot\s+be\s+changed`)},
		resource.TestStep{Config: config("Renamed", email, ""), Check: resource.TestCheckResourceAttr(address, "user_name", name)},
		resource.TestStep{Config: config("Renamed", "new-"+email, ""), Check: resource.TestCheckResourceAttrSet(address, "user_name")},
		resource.TestStep{Config: config("Renamed", "new-"+email, ""), PlanOnly: true},
	)
}
