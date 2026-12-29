package provider

import (
	"fmt"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// listEntry finds the entry of a list attribute whose attributes have the wanted values, and returns its attributes
// without the prefix. An attribute that is null is not among them.
func listEntry(state *terraform.State, address string, list string, wanted map[string]string) (map[string]string, error) {
	found, ok := state.RootModule().Resources[address]
	if !ok {
		return nil, fmt.Errorf("%s is not in the state", address)
	}
	attributes := found.Primary.Attributes
	count, err := strconv.Atoi(attributes[list+".#"])
	if err != nil {
		return nil, fmt.Errorf("%s.%s is no list", address, list)
	}
	for i := 0; i < count; i++ {
		prefix := fmt.Sprintf("%s.%d.", list, i)
		matches := true
		for name, value := range wanted {
			if attributes[prefix+name] != value {
				matches = false
			}
		}
		if !matches {
			continue
		}
		entry := map[string]string{}
		for name, value := range attributes {
			if len(name) > len(prefix) && name[:len(prefix)] == prefix {
				entry[name[len(prefix):]] = value
			}
		}
		return entry, nil
	}
	return nil, nil
}

// checkListsTheResource tells whether a list of a data source holds an entry with the id of a resource.
func checkListsTheResource(dataSource string, list string, resourceAddress string, listed bool) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		managed, ok := state.RootModule().Resources[resourceAddress]
		if !ok {
			return fmt.Errorf("%s is not in the state", resourceAddress)
		}
		entry, err := listEntry(state, dataSource, list, map[string]string{"id": managed.Primary.ID})
		if err != nil {
			return err
		}
		if (entry != nil) != listed {
			return fmt.Errorf("%s.%s: expected %s to be listed: %t", dataSource, list, resourceAddress, listed)
		}
		return nil
	}
}

// checkListsAnInvitation expects the membership in the list with its address and without a user.
func checkListsAnInvitation(dataSource string, list string, resourceAddress string, email string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		managed, ok := state.RootModule().Resources[resourceAddress]
		if !ok {
			return fmt.Errorf("%s is not in the state", resourceAddress)
		}
		entry, err := listEntry(state, dataSource, list, map[string]string{"id": managed.Primary.ID})
		if err != nil {
			return err
		}
		if entry == nil {
			return fmt.Errorf("%s.%s does not list %s", dataSource, list, resourceAddress)
		}
		if userId, hasUser := entry["user_id"]; hasUser {
			return fmt.Errorf("%s.%s: the invitation has the user_id %q, want none", dataSource, list, userId)
		}
		if entry["email"] != email {
			return fmt.Errorf("%s.%s: the invitation has another email than it was sent to", dataSource, list)
		}
		return nil
	}
}

func TestAccTeam_OrganizationAndListFilters(t *testing.T) {
	label := "tf-" + uuid.New().String()
	config := func(displayName string, more string) string {
		return `
resource "allquiet_team" "test" {
  display_name = "` + displayName + `"
  labels       = ["` + label + `"]
}

resource "allquiet_team" "unlabelled" {
  display_name = "Catch up, no label"
}

data "allquiet_team" "test" {
  display_name = allquiet_team.test.display_name
}

data "allquiet_teams" "by_label" {
  labels     = ["` + label + `", "no-team-has-this-label"]
  depends_on = [allquiet_team.test, allquiet_team.unlabelled]
}

data "allquiet_teams" "by_organization" {
  organization_ids = [allquiet_team.test.organization_id]
  depends_on       = [allquiet_team.unlabelled]
}

data "allquiet_teams" "by_another_organization" {
  organization_ids = ["` + uuid.New().String() + `"]
  depends_on       = [allquiet_team.test]
}

data "allquiet_teams" "by_role_and_label" {
  role       = "Administrator"
  labels     = allquiet_team.test.labels
  depends_on = [allquiet_team.test]
}
` + more
	}
	address := "allquiet_team.test"
	name := "Catch up " + label

	testAccSteps(t,
		resource.TestStep{Config: config(name, ""), Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrSet(address, "organization_id"),
			resource.TestCheckResourceAttrPair("data.allquiet_team.test", "organization_id", address, "organization_id"),
			resource.TestCheckResourceAttr("data.allquiet_teams.by_label", "teams.#", "1"),
			resource.TestCheckResourceAttrPair("data.allquiet_teams.by_label", "teams.0.id", address, "id"),
			resource.TestCheckResourceAttrPair("data.allquiet_teams.by_label", "teams.0.organization_id", address, "organization_id"),
			checkListsTheResource("data.allquiet_teams.by_organization", "teams", address, true),
			checkListsTheResource("data.allquiet_teams.by_organization", "teams", "allquiet_team.unlabelled", true),
			resource.TestCheckResourceAttr("data.allquiet_teams.by_another_organization", "teams.#", "0"),
			resource.TestCheckResourceAttr("data.allquiet_teams.by_role_and_label", "teams.#", "1"),
		)},
		importStep(address),
		resource.TestStep{
			Config: config(name+" renamed", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				plancheck.ExpectKnownValue(address, tfjsonpath.New("organization_id"), knownvalue.NotNull()),
			}},
			Check: resource.TestCheckResourceAttrPair("data.allquiet_team.test", "organization_id", address, "organization_id"),
		},
		resource.TestStep{
			Config: config(name, `
data "allquiet_teams" "refused" {
  role = "Owner"
}
`),
			ExpectError: regexp.MustCompile(`(?s)role.*value must be one of`),
		},
		resource.TestStep{
			Config: `
resource "allquiet_team" "test" {
  display_name    = "` + name + `"
  organization_id = "` + uuid.New().String() + `"
}
`,
			ExpectError: regexp.MustCompile(`(?s)Read-Only Attribute.*organization_id`),
		},
		resource.TestStep{Config: config(name, "")},
	)
}

func TestAccOnCallOverridesDataSource_OfATeam(t *testing.T) {
	start := time.Now().UTC().AddDate(0, 0, 30).Truncate(time.Hour)
	in := func(days int) string {
		return time.Now().UTC().AddDate(0, 0, days).Truncate(time.Hour).Format(time.RFC3339)
	}
	// All Quiet lists the overrides of the active members of a team, and a membership that Terraform creates is
	// not accepted. So the override goes to a member who is active already, and Terraform removes it at the end.
	config := func(more string) string {
		return `
data "allquiet_team_memberships" "all" {
}

locals {
  active = [for membership in data.allquiet_team_memberships.all.team_memberships : membership if membership.activated_at != "" && membership.user_id != null][0]
}

resource "allquiet_on_call_override" "of_member" {
  user_id = local.active.user_id
  team_id = local.active.team_id
  type    = "offline"
  start   = "` + start.Format(time.RFC3339) + `"
  end     = "` + start.AddDate(0, 0, 1).Format(time.RFC3339) + `"
}

data "allquiet_on_call_overrides" "of_team" {
  team_id    = local.active.team_id
  depends_on = [allquiet_on_call_override.of_member]
}

data "allquiet_on_call_overrides" "of_user" {
  user_id    = local.active.user_id
  depends_on = [allquiet_on_call_override.of_member]
}

data "allquiet_on_call_overrides" "around" {
  team_id          = local.active.team_id
  not_ended_before = "` + in(10) + `"
  starts_before    = "` + in(35) + `"
  depends_on       = [allquiet_on_call_override.of_member]
}

data "allquiet_on_call_overrides" "after_its_end" {
  team_id          = local.active.team_id
  not_ended_before = "` + in(40) + `"
  depends_on       = [allquiet_on_call_override.of_member]
}

data "allquiet_on_call_overrides" "before_its_start" {
  team_id       = local.active.team_id
  starts_before = "` + in(20) + `"
  depends_on    = [allquiet_on_call_override.of_member]
}
` + more
	}
	override := "allquiet_on_call_override.of_member"
	exactlyOne := regexp.MustCompile(`(?s)(Exactly\s+one|one\s+\(and\s+only\s+one\)).*user_id.*team_id`)

	testAccSteps(t,
		resource.TestStep{Config: config(""), Check: resource.ComposeAggregateTestCheckFunc(
			checkListsTheResource("data.allquiet_on_call_overrides.of_team", "on_call_overrides", override, true),
			checkListsTheResource("data.allquiet_on_call_overrides.of_user", "on_call_overrides", override, true),
			checkListsTheResource("data.allquiet_on_call_overrides.around", "on_call_overrides", override, true),
			checkListsTheResource("data.allquiet_on_call_overrides.after_its_end", "on_call_overrides", override, false),
			checkListsTheResource("data.allquiet_on_call_overrides.before_its_start", "on_call_overrides", override, false),
			func(state *terraform.State) error {
				entry, err := listEntry(state, "data.allquiet_on_call_overrides.of_team", "on_call_overrides", map[string]string{"id": state.RootModule().Resources[override].Primary.ID})
				if err != nil || entry == nil {
					return fmt.Errorf("the override is not listed: %v", err)
				}
				if entry["team_id"] != state.RootModule().Resources[override].Primary.Attributes["team_id"] || entry["type"] != "offline" {
					return fmt.Errorf("the listed override has another team or type than the resource")
				}
				return nil
			},
		)},
		resource.TestStep{
			Config: config(`
data "allquiet_on_call_overrides" "refused" {
  user_id = local.active.user_id
  team_id = local.active.team_id
}
`),
			ExpectError: exactlyOne,
		},
		resource.TestStep{
			Config: config(`
data "allquiet_on_call_overrides" "refused" {
}
`),
			ExpectError: exactlyOne,
		},
		resource.TestStep{
			Config: config(`
data "allquiet_on_call_overrides" "refused" {
  user_id       = local.active.user_id
  starts_before = "` + in(20) + `"
}
`),
			ExpectError: regexp.MustCompile(`(?s)starts_before.*team_id|team_id.*starts_before`),
		},
		resource.TestStep{Config: config("")},
	)
}

func TestAccMembershipDataSources_ListAnInvitationWithoutAUser(t *testing.T) {
	suffix := uuid.New().String()
	teamAddress := "acceptance-tests+invited+team+" + suffix + "@allquiet.app"
	organizationAddress := "acceptance-tests+invited+organization+" + suffix + "@allquiet.app"

	testAccSteps(t, resource.TestStep{
		Config: testAccCatchUpTeam + `
resource "allquiet_user" "member" {
  display_name = "Member"
  email        = "acceptance-tests+member+` + suffix + `@allquiet.app"
}

resource "allquiet_team_membership" "member" {
  team_id = allquiet_team.test.id
  user_id = allquiet_user.member.id
  role    = "Member"
}

resource "allquiet_team_membership" "invited" {
  team_id = allquiet_team.test.id
  email   = "` + teamAddress + `"
  role    = "Administrator"
}

resource "allquiet_organization_membership" "invited" {
  email = "` + organizationAddress + `"
  role  = "Member"
}

data "allquiet_team_memberships" "of_team" {
  team_id    = allquiet_team.test.id
  depends_on = [allquiet_team_membership.member, allquiet_team_membership.invited]
}

data "allquiet_team_memberships" "administrators" {
  team_id    = allquiet_team.test.id
  role       = "Administrator"
  depends_on = [allquiet_team_membership.member, allquiet_team_membership.invited]
}

data "allquiet_team_membership" "member" {
  team_id = allquiet_team.test.id
  user_id = allquiet_team_membership.member.user_id
}

data "allquiet_organization_memberships" "members" {
  role       = "Member"
  depends_on = [allquiet_organization_membership.invited]
}

data "allquiet_organization_memberships" "all" {
  depends_on = [allquiet_organization_membership.invited]
}

output "invited_to_the_team" {
  value     = join(",", [for membership in data.allquiet_team_memberships.of_team.team_memberships : membership.email if membership.user_id == null])
  sensitive = true
}

output "members_of_the_team" {
  value = join(",", [for membership in data.allquiet_team_memberships.of_team.team_memberships : membership.user_id if membership.user_id != null])
}
`,
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("data.allquiet_team_memberships.of_team", "team_memberships.#", "2"),
			checkListsAnInvitation("data.allquiet_team_memberships.of_team", "team_memberships", "allquiet_team_membership.invited", teamAddress),
			checkListsTheResource("data.allquiet_team_memberships.of_team", "team_memberships", "allquiet_team_membership.member", true),
			resource.TestCheckResourceAttr("data.allquiet_team_memberships.administrators", "team_memberships.#", "1"),
			resource.TestCheckNoResourceAttr("data.allquiet_team_memberships.administrators", "team_memberships.0.user_id"),
			resource.TestCheckResourceAttr("data.allquiet_team_memberships.administrators", "team_memberships.0.email", teamAddress),
			resource.TestCheckResourceAttr("data.allquiet_team_memberships.administrators", "team_memberships.0.activated_at", ""),
			resource.TestCheckResourceAttrPair("data.allquiet_team_membership.member", "id", "allquiet_team_membership.member", "id"),
			resource.TestCheckNoResourceAttr("data.allquiet_team_membership.member", "email"),
			resource.TestCheckOutput("invited_to_the_team", teamAddress),
			checkListsAnInvitation("data.allquiet_organization_memberships.members", "organization_memberships", "allquiet_organization_membership.invited", organizationAddress),
			checkListsAnInvitation("data.allquiet_organization_memberships.all", "organization_memberships", "allquiet_organization_membership.invited", organizationAddress),
			resource.TestCheckNoResourceAttr("allquiet_organization_membership.invited", "activated_at"),
			resource.TestCheckNoResourceAttr("allquiet_organization_membership.invited", "user_id"),
		),
	})
}

// The released provider knows no membership by address. So the configuration is applied with it first, must plan no
// change with this provider, and gets the invitations afterwards, which the lists of the same data sources then hold.
func TestAccUpgrade_TeamsMembershipsAndOverridesPlanNoChange(t *testing.T) {
	released := releasedProvider(t)
	suffix := uuid.New().String()
	start := time.Now().UTC().AddDate(0, 2, 0).Truncate(time.Hour)
	invited := "acceptance-tests+invited+upgrade+" + suffix + "@allquiet.app"
	known := `
resource "allquiet_team" "test" {
  display_name = "Upgrade ` + suffix + `"
  time_zone_id = "Europe/Berlin"
  labels       = ["upgrade"]
}

resource "allquiet_user" "member" {
  display_name = "Member"
  email        = "acceptance-tests+member+` + suffix + `@allquiet.app"
}

resource "allquiet_team_membership" "member" {
  team_id = allquiet_team.test.id
  user_id = allquiet_user.member.id
  role    = "Member"
}

resource "allquiet_organization_membership" "member" {
  user_id = allquiet_user.member.id
  role    = "Member"
}

resource "allquiet_on_call_override" "of_member" {
  user_id = allquiet_team_membership.member.user_id
  team_id = allquiet_team.test.id
  type    = "offline"
  start   = "` + start.Format(time.RFC3339) + `"
  end     = "` + start.AddDate(0, 0, 1).Format(time.RFC3339) + `"
}

data "allquiet_team" "test" {
  display_name = allquiet_team.test.display_name
}

data "allquiet_teams" "test" {
  display_name = allquiet_team.test.display_name
}

data "allquiet_team_memberships" "of_team" {
  team_id    = allquiet_team.test.id
  depends_on = [allquiet_team_membership.member]
}

data "allquiet_on_call_overrides" "of_member" {
  user_id    = allquiet_user.member.id
  depends_on = [allquiet_on_call_override.of_member]
}
`
	invitations := func(role string) string {
		return `
resource "allquiet_team_membership" "invited" {
  team_id = allquiet_team.test.id
  email   = "` + invited + `"
  role    = "` + role + `"
}

resource "allquiet_organization_membership" "invited" {
  email = "` + invited + `"
  role  = "` + role + `"
}

data "allquiet_team_memberships" "with_invitation" {
  team_id    = allquiet_team.test.id
  depends_on = [allquiet_team_membership.member, allquiet_team_membership.invited]
}
`
	}
	updatesBothInvitations := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction("allquiet_team_membership.invited", plancheck.ResourceActionUpdate),
		plancheck.ExpectResourceAction("allquiet_organization_membership.invited", plancheck.ResourceActionUpdate),
		plancheck.ExpectResourceAction("allquiet_team.test", plancheck.ResourceActionNoop),
		plancheck.ExpectResourceAction("allquiet_team_membership.member", plancheck.ResourceActionNoop),
		plancheck.ExpectResourceAction("allquiet_organization_membership.member", plancheck.ResourceActionNoop),
		plancheck.ExpectResourceAction("allquiet_on_call_override.of_member", plancheck.ResourceActionNoop),
	}}

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: known},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   known,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("allquiet_team.test", "organization_id"),
					resource.TestCheckResourceAttrPair("data.allquiet_team.test", "organization_id", "allquiet_team.test", "organization_id"),
					resource.TestCheckResourceAttr("data.allquiet_team_memberships.of_team", "team_memberships.#", "1"),
				),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   known + invitations("Member"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.allquiet_team_memberships.with_invitation", "team_memberships.#", "2"),
					checkListsAnInvitation("data.allquiet_team_memberships.with_invitation", "team_memberships", "allquiet_team_membership.invited", invited),
				),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   known + invitations("Administrator"),
				ConfigPlanChecks:         updatesBothInvitations,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_team_membership.invited", "role", "Administrator"),
					resource.TestCheckResourceAttr("allquiet_organization_membership.invited", "role", "Administrator"),
					resource.TestCheckNoResourceAttr("allquiet_organization_membership.invited", "user_id"),
				),
			},
		},
	})
}
