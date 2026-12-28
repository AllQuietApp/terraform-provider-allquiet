// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestAccOutboundIntegrationResourceJiraSettings(t *testing.T) {
	name := "allquiet_outbound_integration.jira"
	created := `
    issue_create_type_id = "10001"
    create_issue_enabled = true
    resolve_status_ids   = ["3"]
    create_issue_labels  = ["all-quiet"]
    unresolve_status_ids = []
`
	updated := `
    issue_create_status_id     = "1"
    issue_priority_id_critical = "2"
    create_issue_enabled       = false
    resolve_status_ids         = ["3", "4"]
`

	testAccSteps(t,
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("jira", "Jira", "jira_settings", created),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(name, "jira_settings.cloud_id"),
				resource.TestCheckNoResourceAttr(name, "jira_settings.project_id"),
				resource.TestCheckResourceAttr(name, "jira_settings.issue_create_type_id", "10001"),
				resource.TestCheckResourceAttr(name, "jira_settings.create_issue_enabled", "true"),
				resource.TestCheckResourceAttr(name, "jira_settings.resolve_status_ids.0", "3"),
				resource.TestCheckResourceAttr(name, "jira_settings.create_issue_labels.0", "all-quiet"),
				resource.TestCheckResourceAttr(name, "jira_settings.unresolve_status_ids.#", "0"),
				resource.TestCheckNoResourceAttr(name, "jira_settings.issue_create_status_id"),
				resource.TestCheckNoResourceAttr(name, "jira_settings.create_issue_custom_field_values.#"),
			),
		},
		importStep(name),
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("jira", "Jira", "jira_settings", updated),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(name, "jira_settings.issue_create_type_id"),
				resource.TestCheckNoResourceAttr(name, "jira_settings.create_issue_labels.#"),
				resource.TestCheckResourceAttr(name, "jira_settings.issue_create_status_id", "1"),
				resource.TestCheckResourceAttr(name, "jira_settings.issue_priority_id_critical", "2"),
				resource.TestCheckResourceAttr(name, "jira_settings.create_issue_enabled", "false"),
				resource.TestCheckResourceAttr(name, "jira_settings.resolve_status_ids.#", "2"),
			),
		},
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("jira", "Jira", "", ""),
			Check:  resource.TestCheckNoResourceAttr(name, "jira_settings.create_issue_enabled"),
		},
	)
}

func TestAccOutboundIntegrationResourceJiraSettings_TheSiteAndTheProjectBeforeTheConnectionAreRefused(t *testing.T) {
	refused := func(settings string, reason string) resource.TestStep {
		return resource.TestStep{
			Config:      testAccOutboundIntegrationSettingsConfig("jira", "Jira", "jira_settings", settings),
			ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(reason), " ", `\s+`)),
		}
	}

	testAccSteps(t,
		refused("\n    cloud_id = \"cloud-1\"\n", "Connect the integration to Jira before choosing a site."),
		refused("\n    cloud_id   = \"cloud-1\"\n    project_id = \"10000\"\n", "Connect the integration to Jira before choosing a site."),
		refused("\n    project_id = \"10000\"\n", "Choose a Jira site before choosing a project."),
		refused("\n    project_id = \"SHOP\"\n", "The Jira project id must be the numeric id of the project."),
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("jira", "Jira", "jira_settings", "\n    create_issue_enabled = true\n"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("allquiet_outbound_integration.jira", "jira_settings.create_issue_enabled", "true"),
				resource.TestCheckNoResourceAttr("allquiet_outbound_integration.jira", "jira_settings.cloud_id"),
			),
		},
	)
}

func TestAccOutboundIntegrationResourceJiraSettings_CustomFieldsBeforeTheConnectionAreRefused(t *testing.T) {
	customFields := `
    issue_create_type_id = "10001"
    create_issue_custom_field_values = [
      { field_id = "customfield_10001", type = "Text", value = "from All Quiet" },
      { field_id = "customfield_10002", type = "OptionArray", values = ["10", "11"] },
    ]
`
	syncedFields := `
    sync_custom_field_ids = ["customfield_10001"]
`

	testAccSteps(t,
		resource.TestStep{
			Config:      testAccOutboundIntegrationSettingsConfig("jira", "Jira", "jira_settings", customFields),
			ExpectError: regexp.MustCompile(`No\s+Jira\s+access\s+token\s+found\.`),
		},
		resource.TestStep{
			Config:      testAccOutboundIntegrationSettingsConfig("jira", "Jira", "jira_settings", syncedFields),
			ExpectError: regexp.MustCompile(`No\s+Jira\s+access\s+token\s+found\.`),
		},
	)
}

func TestAccOutboundIntegrationResourceLinearSettings(t *testing.T) {
	name := "allquiet_outbound_integration.linear"
	created := `
    team_id                 = "team-1"
    issue_create_state_id   = "state-1"
    priority_for_critical   = 1
    create_issue_priorities = [1, 2]
    create_issue_enabled    = true
`
	updated := `
    team_id                              = "team-1"
    issue_update_open_state_id           = "state-2"
    resolve_state_ids                    = ["state-3"]
    priority_for_warning                 = 2
    incident_severity_minor_priorities   = [4]
    create_issue_on_update_enabled       = true
`
	withoutATeam := `
    create_issue_enabled    = true
    create_issue_priorities = [1]
`

	testAccSteps(t,
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("linear", "Linear", "linear_settings", created),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "linear_settings.team_id", "team-1"),
				resource.TestCheckResourceAttr(name, "linear_settings.issue_create_state_id", "state-1"),
				resource.TestCheckResourceAttr(name, "linear_settings.priority_for_critical", "1"),
				resource.TestCheckResourceAttr(name, "linear_settings.create_issue_priorities.#", "2"),
				resource.TestCheckResourceAttr(name, "linear_settings.create_issue_priorities.1", "2"),
				resource.TestCheckResourceAttr(name, "linear_settings.create_issue_enabled", "true"),
				resource.TestCheckNoResourceAttr(name, "linear_settings.priority_for_warning"),
			),
		},
		importStep(name),
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("linear", "Linear", "linear_settings", updated),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(name, "linear_settings.issue_create_state_id"),
				resource.TestCheckNoResourceAttr(name, "linear_settings.priority_for_critical"),
				resource.TestCheckNoResourceAttr(name, "linear_settings.create_issue_enabled"),
				resource.TestCheckResourceAttr(name, "linear_settings.issue_update_open_state_id", "state-2"),
				resource.TestCheckResourceAttr(name, "linear_settings.resolve_state_ids.0", "state-3"),
				resource.TestCheckResourceAttr(name, "linear_settings.priority_for_warning", "2"),
				resource.TestCheckResourceAttr(name, "linear_settings.incident_severity_minor_priorities.0", "4"),
				resource.TestCheckResourceAttr(name, "linear_settings.create_issue_on_update_enabled", "true"),
			),
		},
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("linear", "Linear", "linear_settings", withoutATeam),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(name, "linear_settings.team_id"),
				resource.TestCheckNoResourceAttr(name, "linear_settings.resolve_state_ids.#"),
				resource.TestCheckResourceAttr(name, "linear_settings.create_issue_enabled", "true"),
				resource.TestCheckResourceAttr(name, "linear_settings.create_issue_priorities.0", "1"),
			),
		},
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("linear", "Linear", "", ""),
			Check:  resource.TestCheckNoResourceAttr(name, "linear_settings.create_issue_enabled"),
		},
	)
}

func TestAccOutboundIntegrationResourceLinearSettings_WhatDependsOnTheTeamNeedsTheTeam(t *testing.T) {
	withoutATeam := `
    issue_create_state_id = "state-1"
    priority_for_critical = 1
`

	testAccSteps(t, resource.TestStep{
		Config:      testAccOutboundIntegrationSettingsConfig("linear", "Linear", "linear_settings", withoutATeam),
		ExpectError: regexp.MustCompile(`team_id`),
	})
}

func TestAccOutboundIntegrationResourceGitHubSettings(t *testing.T) {
	name := "allquiet_outbound_integration.github"
	created := `
    issue_create_state       = "open"
    issue_create_label_names = ["incident"]
    sync_comments_to_github  = true
`
	updated := `
    issue_update_resolved_state = "closed"
    resolve_state_names         = ["closed"]
    create_issue_enabled        = true
`

	testAccSteps(t,
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("github", "GitHub", "github_settings", created),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(name, "github_settings.repository_full_name"),
				resource.TestCheckNoResourceAttr(name, "github_settings.repository_id"),
				resource.TestCheckResourceAttr(name, "github_settings.issue_create_state", "open"),
				resource.TestCheckResourceAttr(name, "github_settings.issue_create_label_names.0", "incident"),
				resource.TestCheckResourceAttr(name, "github_settings.sync_comments_to_github", "true"),
				resource.TestCheckNoResourceAttr(name, "github_settings.create_issue_enabled"),
			),
		},
		importStep(name),
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("github", "GitHub", "github_settings", updated),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(name, "github_settings.repository_full_name"),
				resource.TestCheckNoResourceAttr(name, "github_settings.issue_create_state"),
				resource.TestCheckNoResourceAttr(name, "github_settings.sync_comments_to_github"),
				resource.TestCheckResourceAttr(name, "github_settings.issue_update_resolved_state", "closed"),
				resource.TestCheckResourceAttr(name, "github_settings.resolve_state_names.0", "closed"),
				resource.TestCheckResourceAttr(name, "github_settings.create_issue_enabled", "true"),
			),
		},
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("github", "GitHub", "", ""),
			Check:  resource.TestCheckNoResourceAttr(name, "github_settings.create_issue_enabled"),
		},
	)
}

func TestAccOutboundIntegrationResourceGitHubSettings_TheRepositoryBeforeTheConnectionIsRefused(t *testing.T) {
	notConnected := regexp.MustCompile(`Connect\s+the\s+integration\s+to\s+GitHub\s+before\s+choosing\s+a\s+repository\.`)
	refused := func(settings string) resource.TestStep {
		return resource.TestStep{
			Config:      testAccOutboundIntegrationSettingsConfig("github", "GitHub", "github_settings", settings),
			ExpectError: notConnected,
		}
	}

	testAccSteps(t,
		refused("\n    repository_full_name = \"example/repository\"\n    repository_id        = 42\n"),
		refused("\n    repository_id = 42\n"),
		refused("\n    repository_full_name = \"example/repository\"\n"),
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("github", "GitHub", "github_settings", "\n    create_issue_enabled = true\n"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("allquiet_outbound_integration.github", "github_settings.create_issue_enabled", "true"),
				resource.TestCheckNoResourceAttr("allquiet_outbound_integration.github", "github_settings.repository_id"),
			),
		},
	)
}

func TestAccOutboundIntegrationResourceGitLabSettings(t *testing.T) {
	name := "allquiet_outbound_integration.gitlab"
	created := `
    project_path             = "example/project"
    project_id               = 42
    issue_type               = "incident"
    issue_create_label_names = ["incident"]
    create_issue_enabled     = true
`
	withoutTheProject := `
    issue_update_open_state = "opened"
    create_issue_type_names = ["incident"]
    create_issue_priorities = [1, 2]
    sync_comments_to_gitlab = true
`

	testAccSteps(t,
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("gitlab", "GitLab", "gitlab_settings", created),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "gitlab_settings.project_path", "example/project"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.project_id", "42"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.issue_type", "incident"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.issue_create_label_names.0", "incident"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.create_issue_enabled", "true"),
			),
		},
		importStep(name),
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("gitlab", "GitLab", "gitlab_settings", withoutTheProject),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "gitlab_settings.project_path", "example/project"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.project_id", "42"),
				resource.TestCheckNoResourceAttr(name, "gitlab_settings.issue_type"),
				resource.TestCheckNoResourceAttr(name, "gitlab_settings.create_issue_enabled"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.issue_update_open_state", "opened"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.create_issue_type_names.0", "incident"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.create_issue_priorities.#", "2"),
				resource.TestCheckResourceAttr(name, "gitlab_settings.sync_comments_to_gitlab", "true"),
			),
		},
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("gitlab", "GitLab", "", ""),
			Check:  resource.TestCheckNoResourceAttr(name, "gitlab_settings.project_path"),
		},
	)
}

func TestAccOutboundIntegrationResourceSalesforceSettings(t *testing.T) {
	name := "allquiet_outbound_integration.salesforce"
	created := `
    case_create_status               = "New"
    case_create_priority             = "High"
    case_priority_critical           = " High "
    resolve_status_names             = ["Closed"]
    severity_critical_priority_names = ["High", "high", " Urgent"]
    create_case_enabled              = true
`
	updated := `
    case_create_origin           = "Web"
    case_update_resolved_status  = "Closed"
    unresolve_status_names       = ["Working"]
    hide_in_previews_field_names = ["Description"]
    delete_case_action           = "Resolve"
`

	testAccSteps(t,
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("salesforce", "Salesforce", "salesforce_settings", created),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "salesforce_settings.case_create_status", "New"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.case_create_priority", "High"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.case_priority_critical", " High "),
				resource.TestCheckResourceAttr(name, "salesforce_settings.resolve_status_names.0", "Closed"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.severity_critical_priority_names.#", "3"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.create_case_enabled", "true"),
				resource.TestCheckNoResourceAttr(name, "salesforce_settings.delete_case_action"),
			),
		},
		// An import shows these two as All Quiet stores them, without spaces and doubles.
		importStep(name, "salesforce_settings.case_priority_critical", "salesforce_settings.severity_critical_priority_names"),
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("salesforce", "Salesforce", "salesforce_settings", updated),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(name, "salesforce_settings.case_create_status"),
				resource.TestCheckNoResourceAttr(name, "salesforce_settings.create_case_enabled"),
				resource.TestCheckNoResourceAttr(name, "salesforce_settings.severity_critical_priority_names.#"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.case_create_origin", "Web"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.case_update_resolved_status", "Closed"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.unresolve_status_names.0", "Working"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.hide_in_previews_field_names.0", "Description"),
				resource.TestCheckResourceAttr(name, "salesforce_settings.delete_case_action", "Resolve"),
			),
		},
		resource.TestStep{
			Config: testAccOutboundIntegrationSettingsConfig("salesforce", "Salesforce", "", ""),
			Check:  resource.TestCheckNoResourceAttr(name, "salesforce_settings.case_create_origin"),
		},
	)
}

func TestAccOutboundIntegrationResourceSalesforceSettings_SettingsThatBreakARuleAreRefused(t *testing.T) {
	refused := func(settings string, reason string) resource.TestStep {
		return resource.TestStep{
			Config:      testAccOutboundIntegrationSettingsConfig("salesforce", "Salesforce", "salesforce_settings", settings),
			ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(reason), " ", `\s+`)),
		}
	}

	testAccSteps(t,
		refused("\n    delete_case_action = \"Shred\"\n", "delete_case_action"),
		refused("\n    case_update_resolved_status = \"Closed\"\n    unresolve_status_names = [\"Closed\"]\n",
			"Case update resolved status cannot also be configured as an unresolve status."),
		refused("\n    severity_critical_priority_names = [\"High\"]\n    severity_warning_priority_names = [\"High\"]\n",
			"A Salesforce priority cannot be mapped to more than one severity."),
	)
}

func TestAccOutboundIntegrationResourceTicketSettings_AreRefusedOnAnIntegrationOfAnotherType(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config:      testAccOutboundIntegrationSettingsConfig("webhook", "Webhook", "jira_settings", "\n    create_issue_enabled = true\n"),
		ExpectError: regexp.MustCompile(`The\s+integration\s+is\s+not\s+of\s+type\s+Jira\.`),
	})
}

func TestAccOutboundIntegrationDataSource_ShowsTheTicketSettings(t *testing.T) {
	config := testAccOutboundIntegrationSettingsConfig("github", "GitHub", "github_settings", `
    issue_create_state       = "open"
    issue_create_label_names = ["incident"]
`) + `
data "allquiet_outbound_integration" "github" {
  id = allquiet_outbound_integration.github.id
}
`

	testAccSteps(t, resource.TestStep{
		Config: config,
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("data.allquiet_outbound_integration.github", "github_settings.issue_create_state", "open"),
			resource.TestCheckNoResourceAttr("data.allquiet_outbound_integration.github", "github_settings.repository_id"),
			resource.TestCheckResourceAttr("data.allquiet_outbound_integration.github", "github_settings.issue_create_label_names.0", "incident"),
			resource.TestCheckNoResourceAttr("data.allquiet_outbound_integration.github", "jira_settings.cloud_id"),
		),
	})
}

func TestAccUpgrade_TicketIntegrationsOfTheReleasedProviderPlanNoChange(t *testing.T) {
	released := releasedProvider(t)
	config := `
resource "allquiet_team" "test" {
  display_name = "Ticket integrations"
}

resource "allquiet_outbound_integration" "jira" {
  display_name = "Ticket integration (Jira)"
  team_id      = allquiet_team.test.id
  type         = "Jira"
}

resource "allquiet_outbound_integration" "linear" {
  display_name = "Ticket integration (Linear)"
  team_id      = allquiet_team.test.id
  type         = "Linear"
}

resource "allquiet_outbound_integration" "github" {
  display_name = "Ticket integration (GitHub)"
  team_id      = allquiet_team.test.id
  type         = "GitHub"
}

resource "allquiet_outbound_integration" "gitlab" {
  display_name = "Ticket integration (GitLab)"
  team_id      = allquiet_team.test.id
  type         = "GitLab"
}

resource "allquiet_outbound_integration" "salesforce" {
  display_name = "Ticket integration (Salesforce)"
  team_id      = allquiet_team.test.id
  type         = "Salesforce"
}
`

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: config},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   config,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_outbound_integration.jira", "type", "Jira"),
					resource.TestCheckNoResourceAttr("allquiet_outbound_integration.jira", "jira_settings.cloud_id"),
					resource.TestCheckNoResourceAttr("allquiet_outbound_integration.salesforce", "salesforce_settings.case_create_status"),
				),
			},
		},
	})
}
