package provider

import (
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func testAccRoutingSortOrderConfig(displayName string, sortOrder string, others string) string {
	return `
resource "allquiet_team" "test" {
  display_name = "Order of routings"
}

resource "allquiet_routing" "test" {
  display_name = "` + displayName + `"
  team_id      = allquiet_team.test.id
` + sortOrder + `
}
` + others
}

const testAccRoutingSortOrderTie = `
resource "allquiet_routing" "tie" {
  display_name = "Same number"
  team_id      = allquiet_team.test.id
  sort_order   = 5
}

data "allquiet_routing" "by_id" {
  id = allquiet_routing.test.id
}
`

var plansNoChange = resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

func TestAccRouting_SortOrder(t *testing.T) {
	address := "allquiet_routing.test"

	testAccSteps(t,
		resource.TestStep{
			Config: testAccRoutingSortOrderConfig("Ordered", "  sort_order   = 5", testAccRoutingSortOrderTie),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "sort_order", "5"),
				resource.TestCheckResourceAttr("allquiet_routing.tie", "sort_order", "5"),
				resource.TestCheckResourceAttr("data.allquiet_routing.by_id", "sort_order", "5"),
			),
		},
		importStep(address),
		resource.TestStep{
			Config: testAccRoutingSortOrderConfig("Ordered", "  sort_order   = -7", ""),
			Check:  resource.TestCheckResourceAttr(address, "sort_order", "-7"),
		},
		resource.TestStep{
			Config:           testAccRoutingSortOrderConfig("Ordered", "", ""),
			ConfigPlanChecks: plansNoChange,
			Check:            resource.TestCheckResourceAttr(address, "sort_order", "-7"),
		},
		resource.TestStep{
			Config: testAccRoutingSortOrderConfig("Renamed", "", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectKnownValue(address, tfjsonpath.New("sort_order"), knownvalue.Int64Exact(-7)),
			}},
			Check: resource.TestCheckResourceAttr(address, "sort_order", "-7"),
		},
		resource.TestStep{
			Config: testAccRoutingSortOrderConfig("Renamed", "  sort_order   = 0", ""),
			Check:  resource.TestCheckResourceAttr(address, "sort_order", "0"),
		},
	)
}

func TestAccRouting_WithoutSortOrder(t *testing.T) {
	address := "allquiet_routing.test"
	lookup := `
data "allquiet_routing" "by_id" {
  id = allquiet_routing.test.id
}
`

	testAccSteps(t,
		resource.TestStep{
			Config: testAccRoutingSortOrderConfig("Unordered", "", lookup),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(address, "sort_order"),
				resource.TestCheckNoResourceAttr("data.allquiet_routing.by_id", "sort_order"),
			),
		},
		resource.TestStep{
			Config:           testAccRoutingSortOrderConfig("Unordered", "", lookup),
			ConfigPlanChecks: plansNoChange,
		},
		importStep(address),
		resource.TestStep{
			Config: testAccRoutingSortOrderConfig("Unordered and renamed", "", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectKnownValue(address, tfjsonpath.New("sort_order"), knownvalue.Null()),
			}},
			Check: resource.TestCheckNoResourceAttr(address, "sort_order"),
		},
		resource.TestStep{
			Config:           testAccRoutingSortOrderConfig("Unordered and renamed", "", ""),
			ConfigPlanChecks: plansNoChange,
		},
	)
}

func TestAccRouting_SortOrderOutOfRangeIsRefused(t *testing.T) {
	for _, sortOrder := range []string{"1000001", "-1000001"} {
		t.Run(sortOrder, func(t *testing.T) {
			testAccSteps(t, resource.TestStep{
				Config:      testAccRoutingSortOrderConfig("Out of range", "  sort_order   = "+sortOrder, ""),
				ExpectError: regexp.MustCompile(`(?s)sort_order.*between -1000000 and 1000000`),
			})
		})
	}
}

// The released provider does not know the order of routings, which the examples show last.
func withoutTheSortOrder(t *testing.T, example string) string {
	t.Helper()
	known, _, found := strings.Cut(example, "# The position of a routing")
	if !found {
		t.Fatal("the example no longer marks where the order of routings starts")
	}
	return known
}

func TestAccUpgrade_ARoutingOfTheReleasedProviderKeepsItsPlaceUntilItGetsANumber(t *testing.T) {
	released := releasedProvider(t)
	address := "allquiet_routing.test"
	unordered := testAccRoutingSortOrderConfig("Applied with the released provider", "", "")

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: unordered},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   unordered,
				ConfigPlanChecks:         plansNoChange,
				Check:                    resource.TestCheckNoResourceAttr(address, "sort_order"),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   testAccRoutingSortOrderConfig("Applied with the released provider", "  sort_order   = 3", ""),
				Check:                    resource.TestCheckResourceAttr(address, "sort_order", "3"),
			},
		},
	})
}
