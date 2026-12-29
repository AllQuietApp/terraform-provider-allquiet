package provider

import (
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestAccMemberships_ByEmail(t *testing.T) {
	for _, kind := range []struct{ name, scope string }{
		{"allquiet_team_membership", `team_id = allquiet_team.test.id`},
		{"allquiet_organization_membership", ``},
	} {
		t.Run(kind.name, func(t *testing.T) {
			suffix := uuid.New().String()
			config := func(member, role string) string {
				return testAccCatchUpTeam + `
resource "allquiet_user" "test" {
  display_name = "Member by email"
  email        = "acceptance-tests+member+` + suffix + `@allquiet.app"
}

resource "` + kind.name + `" "test" {
  ` + kind.scope + `
  ` + member + `
  role = "` + role + `"
}
`
			}
			address := kind.name + ".test"
			invited := `email = "acceptance-tests+invited+` + suffix + `@allquiet.app"`
			action := func(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
				return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, action)}}
			}

			t.Run("of an account", func(t *testing.T) {
				byEmail := `email = allquiet_user.test.email`
				testAccSteps(t,
					resource.TestStep{Config: config(byEmail, "Member"), Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttrPair(address, "user_id", "allquiet_user.test", "id"),
						resource.TestCheckResourceAttrPair(address, "email", "allquiet_user.test", "email"),
					)},
					resource.TestStep{
						Config:           config(byEmail, "Administrator"),
						ConfigPlanChecks: action(plancheck.ResourceActionUpdate),
						Check:            resource.TestCheckResourceAttrPair(address, "user_id", "allquiet_user.test", "id"),
					},
					importStep(address, "email"),
					resource.TestStep{
						Config:           config(`user_id = allquiet_user.test.id`, "Administrator"),
						ConfigPlanChecks: action(plancheck.ResourceActionUpdate),
						Check:            resource.TestCheckNoResourceAttr(address, "email"),
					},
					resource.TestStep{
						Config:           config(byEmail, "Administrator"),
						ConfigPlanChecks: action(plancheck.ResourceActionUpdate),
						Check:            resource.TestCheckResourceAttrPair(address, "email", "allquiet_user.test", "email"),
					},
					resource.TestStep{Config: config(invited, "Administrator"), ConfigPlanChecks: action(plancheck.ResourceActionReplace)},
				)
			})

			t.Run("of an invitation", func(t *testing.T) {
				testAccSteps(t,
					resource.TestStep{Config: config(invited, "Member"), Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckNoResourceAttr(address, "user_id"),
						resource.TestCheckResourceAttr(address, "email", "acceptance-tests+invited+"+suffix+"@allquiet.app"),
					)},
					importStep(address),
					resource.TestStep{
						Config:           config(invited, "Administrator"),
						ConfigPlanChecks: action(plancheck.ResourceActionUpdate),
						Check: resource.ComposeAggregateTestCheckFunc(
							resource.TestCheckResourceAttr(address, "role", "Administrator"),
							resource.TestCheckNoResourceAttr(address, "user_id"),
							resource.TestCheckResourceAttr(address, "email", "acceptance-tests+invited+"+suffix+"@allquiet.app"),
						),
					},
					importStep(address),
					resource.TestStep{
						Config:           config(`email = "acceptance-tests+invited+other+`+suffix+`@allquiet.app"`, "Administrator"),
						ConfigPlanChecks: action(plancheck.ResourceActionReplace),
						Check:            resource.TestCheckNoResourceAttr(address, "user_id"),
					},
				)
			})

			t.Run("needs one member", func(t *testing.T) {
				exactlyOne := regexp.MustCompile(`(?s)Exactly\s+one.*user_id.*email`)
				testAccSteps(t,
					resource.TestStep{Config: config("", "Member"), ExpectError: exactlyOne},
					resource.TestStep{Config: config(invited+"\n  user_id = allquiet_user.test.id", "Member"), ExpectError: exactlyOne},
					resource.TestStep{Config: testAccCatchUpTeam},
				)
			})
		})
	}
}

func TestAccOrganizationMembershipDataSources(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config: `
resource "allquiet_user" "test" {
  display_name = "Member"
  email        = "acceptance-tests+member+` + uuid.New().String() + `@allquiet.app"
}

resource "allquiet_organization_membership" "test" {
  user_id = allquiet_user.test.id
  role    = "Administrator"
}

data "allquiet_organization_membership" "test" {
  user_id = allquiet_organization_membership.test.user_id
}

data "allquiet_organization_memberships" "by_user" {
  user_id = allquiet_organization_membership.test.user_id
}

data "allquiet_organization_memberships" "by_role" {
  role       = "Member"
  user_id    = allquiet_organization_membership.test.user_id
}
`,
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair("data.allquiet_organization_membership.test", "id", "allquiet_organization_membership.test", "id"),
			resource.TestCheckResourceAttr("data.allquiet_organization_membership.test", "role", "Administrator"),
			resource.TestCheckResourceAttrSet("data.allquiet_organization_membership.test", "organization_id"),
			resource.TestCheckResourceAttr("data.allquiet_organization_memberships.by_user", "organization_memberships.#", "1"),
			resource.TestCheckResourceAttrPair("data.allquiet_organization_memberships.by_user", "organization_memberships.0.id", "allquiet_organization_membership.test", "id"),
			resource.TestCheckResourceAttr("data.allquiet_organization_memberships.by_role", "organization_memberships.#", "0"),
		),
	})
}
