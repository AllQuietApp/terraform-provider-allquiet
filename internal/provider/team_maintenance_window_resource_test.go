package provider

import (
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestAccTeamMaintenanceWindowResource(t *testing.T) {
	start := time.Now().UTC().AddDate(0, 1, 0).Truncate(time.Hour)
	at := func(hours int) string { return start.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339) }
	config := func(team, windowType string, startHours, endHours int, line string) string {
		return testAccCatchUpTeam + `
resource "allquiet_team" "other" {
  display_name = "Catch up, other"
}

resource "allquiet_team_maintenance_window" "test" {
  team_id = allquiet_team.` + team + `.id
  type    = "` + windowType + `"
  start   = "` + at(startHours) + `"
  end     = "` + at(endHours) + `"
  ` + line + `
}
`
	}
	address := "allquiet_team_maintenance_window.test"
	action := func(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, action)}}
	}

	testAccSteps(t,
		resource.TestStep{Config: config("test", "maintenance", 0, 2, "escalation_tier = 1"), Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair(address, "team_id", "allquiet_team.test", "id"),
			resource.TestCheckResourceAttr(address, "type", "maintenance"),
			resource.TestCheckResourceAttr(address, "start", at(0)),
			resource.TestCheckResourceAttr(address, "end", at(2)),
			resource.TestCheckResourceAttr(address, "escalation_tier", "1"),
		)},
		importStep(address),
		resource.TestStep{
			Config:           config("test", "muted", 1, 5, ""),
			ConfigPlanChecks: action(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "type", "muted"),
				resource.TestCheckResourceAttr(address, "start", at(1)),
				resource.TestCheckResourceAttr(address, "end", at(5)),
				resource.TestCheckNoResourceAttr(address, "escalation_tier"),
			),
		},
		importStep(address),
		resource.TestStep{Config: config("test", "muted", 5, 1, ""), ExpectError: regexp.MustCompile(`Start must be before end`)},
		resource.TestStep{Config: config("test", "online", 1, 5, ""), ExpectError: regexp.MustCompile(`(?s)type.*value must be one of`)},
		resource.TestStep{
			Config:           config("other", "muted", 1, 5, ""),
			ConfigPlanChecks: action(plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttrPair(address, "team_id", "allquiet_team.other", "id"),
		},
	)
}

func TestAccTeamMaintenanceWindowResourceExample(t *testing.T) {
	example, err := os.ReadFile("../../examples/resources/allquiet_team_maintenance_window/resource.tf")
	if err != nil {
		t.Fatal(err)
	}

	testAccSteps(t,
		resource.TestStep{Config: string(example), Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("allquiet_team_maintenance_window.database_migration", "type", "maintenance"),
			resource.TestCheckNoResourceAttr("allquiet_team_maintenance_window.database_migration", "escalation_tier"),
			resource.TestCheckResourceAttr("allquiet_team_maintenance_window.load_test", "type", "muted"),
			resource.TestCheckResourceAttr("allquiet_team_maintenance_window.load_test", "escalation_tier", "0"),
		)},
		importStep("allquiet_team_maintenance_window.database_migration"),
		importStep("allquiet_team_maintenance_window.load_test"),
	)
}
