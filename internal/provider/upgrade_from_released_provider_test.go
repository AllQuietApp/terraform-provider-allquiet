package provider

import (
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// The released provider does not know the membership by address, which the examples show last.
func withoutTheMembershipByAddress(t *testing.T, example string) string {
	t.Helper()
	known, _, found := strings.Cut(example, "# Invites an address")
	if !found {
		t.Fatal("the example no longer marks where the membership by address starts")
	}
	return known
}

// The released provider does not know the settings of a webhook and of ServiceNow, which the examples show last.
func withoutTheSettingsOfWebhookAndServiceNow(t *testing.T, example string) string {
	t.Helper()
	known, _, found := strings.Cut(example, "# The request a webhook integration sends")
	if !found {
		t.Fatal("the example no longer marks where the settings of a webhook start")
	}
	return known
}

// The released provider does not know the settings of these types, which the examples show last.
func withoutTheTypeSettings(t *testing.T, example string) string {
	t.Helper()
	known, _, found := strings.Cut(example, "# The settings of the types Checkly, Honeycomb, Netdata and Amazon CloudWatch")
	if !found {
		t.Fatal("the example no longer marks where the settings of the types start")
	}
	return known
}

var statusPageImageArgument = regexp.MustCompile(`(?m)^  (logo|logo_dark_mode|favicon) +=.*\n`)

// The released provider does not know the images of a status page.
func withoutTheImages(t *testing.T, example string) string {
	t.Helper()
	if !statusPageImageArgument.MatchString(example) {
		t.Fatal("the example no longer shows the images of a status page")
	}
	return statusPageImageArgument.ReplaceAllString(example, "")
}

var resourceBlock = regexp.MustCompile(`(?ms)^resource "[^"]+" "[^"]+" \{\n.*?^\}\n`)
var suppliedCredential = regexp.MustCompile(`(?m)^\s*\w*(token|password)\s*=`)

// The API refuses a credential from the released provider, because it no longer returns it. The resources that
// supply one are left out here; the upgrade test of the supplied credentials covers those attributes.
func withoutResourcesThatSupplyACredential(t *testing.T, example string) string {
	t.Helper()
	leftOut := 0
	remaining := resourceBlock.ReplaceAllStringFunc(example, func(block string) string {
		if suppliedCredential.MatchString(block) {
			leftOut++
			return ""
		}
		return block
	})
	if leftOut == 0 || !resourceBlock.MatchString(remaining) {
		t.Fatalf("expected to leave out some resources of the example, left out %d", leftOut)
	}
	return remaining
}

func TestAccUpgrade_AnUnchangedConfigurationPlansNoChange(t *testing.T) {
	released := releasedProvider(t)

	examples := []struct {
		resourceType string
		config       func(t *testing.T) string
	}{
		{"allquiet_team", func(*testing.T) string { return testAccTeamResourceExample() }},
		{"allquiet_user", func(t *testing.T) string { return withoutTheOnCallReminders(t, testAccUserResourceExample()) }},
		{"allquiet_user_incident_notification_settings", func(*testing.T) string { return testAccUserIncidentNotificationSettingsResourceExample() }},
		{"allquiet_team_membership", func(t *testing.T) string {
			return withoutTheMembershipByAddress(t, testAccTeamMembershipResourceExample())
		}},
		{"allquiet_organization_membership", func(t *testing.T) string {
			return withoutTheMembershipByAddress(t, testAccOrganizationMembershipResourceExample())
		}},
		{"allquiet_team_escalations", func(*testing.T) string { return testAccTeamEscalationsResourceExample() }},
		{"allquiet_on_call_override", func(*testing.T) string { return testAccOnCallOverrideResourceExample() }},
		{"allquiet_integration", func(t *testing.T) string {
			return withoutResourcesThatSupplyACredential(t, withoutTheTypeSettings(t, testAccIntegrationResourceExample()))
		}},
		{"allquiet_integration_mapping", func(*testing.T) string { return testAccIntegrationMappingResourceExample() }},
		{"allquiet_integration_maintenance_window", func(*testing.T) string { return testAccIntegrationMaintenanceWindowResourceExample() }},
		{"allquiet_outbound_integration", func(t *testing.T) string {
			return withoutTheSettingsOfWebhookAndServiceNow(t, testAccOutboundIntegrationResourceExample())
		}},
		{"allquiet_routing", func(t *testing.T) string { return withoutTheSortOrder(t, testAccRoutingResourceExample()) }},
		{"allquiet_service", func(*testing.T) string { return testAccServiceResourceExample() }},
		{"allquiet_status_page", func(t *testing.T) string { return withoutTheImages(t, testAccStatusPageResourceExample(t)) }},
	}

	for _, example := range examples {
		t.Run(example.resourceType, func(t *testing.T) {
			config := example.config(t)
			resource.Test(t, resource.TestCase{
				PreCheck: func() { testAccPreCheck(t) },
				Steps: []resource.TestStep{
					{ExternalProviders: released, Config: config},
					{
						ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
						Config:                   config,
						ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
					},
				},
			})
		})
	}
}
