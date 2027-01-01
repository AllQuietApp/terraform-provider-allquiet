package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	scimAddress        = "allquiet_organization_scim.test"
	scimMappingAddress = "allquiet_organization_scim_group_mapping.test"
)

func scimConfig(organizationId string, settings string) string {
	return fmt.Sprintf(`
resource "allquiet_organization_scim" "test" {
  organization_id = %q%s
}
`, organizationId, settings)
}

func scimStaysSwitchedOn(client *AllQuietAPIClient, organizationId string) func(*terraform.State) error {
	return func(*terraform.State) error {
		setup, err := client.ReadScimSetup(context.Background(), organizationId)
		if err != nil {
			return err
		}
		if !setup.Enabled {
			return fmt.Errorf("SCIM is no longer switched on")
		}
		return nil
	}
}

func TestAccOrganizationScim_SwitchesScimOnChangesItsSettingsAndLeavesItOnAfterDestroy(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithSignIn)
	var baseUrl string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             scimStaysSwitchedOn(client, organizationId),
		Steps: []resource.TestStep{
			{
				Config: scimConfig(organizationId, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(scimAddress, "id", organizationId),
					resource.TestCheckResourceAttr(scimAddress, "allow_phone_number_change_even_when_provisioned", "false"),
					resource.TestCheckResourceAttr(scimAddress, "require_phone_number_confirmation", "false"),
					resource.TestMatchResourceAttr(scimAddress, "base_url", regexp.MustCompile(`^https?://`)),
					rememberAttribute(scimAddress, "base_url", &baseUrl),
				),
			},
			{Config: scimConfig(organizationId, ""), PlanOnly: true},
			{
				Config: scimConfig(organizationId, `
  allow_phone_number_change_even_when_provisioned = true
  require_phone_number_confirmation               = true`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(scimAddress, "allow_phone_number_change_even_when_provisioned", "true"),
					resource.TestCheckResourceAttr(scimAddress, "require_phone_number_confirmation", "true"),
					resource.TestCheckResourceAttrWith(scimAddress, "base_url", func(value string) error {
						if value != baseUrl {
							return fmt.Errorf("the base URL changed")
						}
						return nil
					}),
				),
			},
			importStep(scimAddress),
			{Config: scimConfig(organizationId, "")},
		},
	})
}

func TestAccOrganizationScim_WithoutSingleSignOnIsRefused(t *testing.T) {
	_, organizationId := testAccUseKeyOfOrganization(t, organizationWithoutSignIn)

	testAccSteps(t, resource.TestStep{
		Config:      scimConfig(organizationId, ""),
		ExpectError: regexp.MustCompile(`(?s)SCIM was not switched on.*400`),
	})
}

func scimMappingConfig(organizationId string, teams string, mapping string) string {
	return fmt.Sprintf(`
resource "allquiet_team" "first" {
  display_name = "SCIM mapping first %[2]s"
}

resource "allquiet_team" "second" {
  display_name = "SCIM mapping second %[2]s"
}

data "allquiet_organization_scim_groups" "all" {
  organization_id = %[1]q
}

data "allquiet_organization_scim_groups" "engineering" {
  organization_id = %[1]q
  display_name    = "Engineering"
}

data "allquiet_organization_scim_groups" "operations" {
  organization_id = %[1]q
  display_name    = "Operations"
}

resource "allquiet_organization_scim_group_mapping" "test" {
  organization_id = %[1]q
%[3]s
}
`, organizationId, teams, mapping)
}

// The teams and the mapping that refers to them are created in one apply with the one key of the organization.
func TestAccOrganizationScimGroupMapping_MapsGroupsToTeamsReportsTheChangesAndStaysAfterDestroy(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithScim)
	teams := uuid.New().String()
	engineeringToFirst := `
  group_mappings = [{
    group_id          = data.allquiet_organization_scim_groups.engineering.groups[0].id
    team_ids          = [allquiet_team.first.id]
    team_role         = "Member"
    organization_role = "Member"
  }]`
	operationsToSecond := `
  group_mappings = [
    {
      group_id          = data.allquiet_organization_scim_groups.engineering.groups[0].id
      organization_role = "Member"
    },
    {
      group_id  = data.allquiet_organization_scim_groups.operations.groups[0].id
      team_ids  = [allquiet_team.first.id, allquiet_team.second.id]
      team_role = "Administrator"
    },
  ]`
	automatic := `
  automatic = {
    filter            = "Engineer"
    default_team_role = "Member"
  }`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			mapping, err := client.ReadScimGroupMapping(context.Background(), organizationId)
			if err != nil {
				return err
			}
			if mapping.AutoMappingEnabled || len(mapping.GroupMappings) != 0 {
				return fmt.Errorf("the last step applied an empty mapping, and a destroy must leave it as it is")
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: scimMappingConfig(organizationId, teams, engineeringToFirst),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.allquiet_organization_scim_groups.all", "groups.#", "2"),
					resource.TestCheckResourceAttr("data.allquiet_organization_scim_groups.engineering", "groups.#", "1"),
					resource.TestCheckResourceAttr("data.allquiet_organization_scim_groups.engineering", "groups.0.external_id", "external-engineering"),
					resource.TestCheckResourceAttr(scimMappingAddress, "group_mappings.#", "1"),
					resource.TestCheckResourceAttr(scimMappingAddress, "last_changes.team_memberships_added", "2"),
					resource.TestCheckResourceAttr(scimMappingAddress, "last_changes.team_memberships_removed", "0"),
				),
			},
			{Config: scimMappingConfig(organizationId, teams, engineeringToFirst), PlanOnly: true},
			{
				Config: scimMappingConfig(organizationId, teams, operationsToSecond),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(scimMappingAddress, "group_mappings.#", "2"),
					resource.TestCheckResourceAttr(scimMappingAddress, "last_changes.team_memberships_added", "3"),
					resource.TestCheckResourceAttr(scimMappingAddress, "last_changes.team_memberships_removed", "1"),
					resource.TestCheckResourceAttr(scimMappingAddress, "last_changes.team_membership_roles_changed", "1"),
				),
			},
			{Config: scimMappingConfig(organizationId, teams, operationsToSecond), PlanOnly: true},
			importStep(scimMappingAddress, "last_changes"),
			{
				Config: scimMappingConfig(organizationId, teams, automatic),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(scimMappingAddress, "automatic.filter", "Engineer"),
					resource.TestCheckNoResourceAttr(scimMappingAddress, "group_mappings.#"),
					resource.TestCheckResourceAttrSet(scimMappingAddress, "last_changes.teams_created"),
				),
			},
			{Config: scimMappingConfig(organizationId, teams, automatic), PlanOnly: true},
			{
				Config: scimMappingConfig(organizationId, teams, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(scimMappingAddress, "automatic.default_team_role"),
					resource.TestCheckNoResourceAttr(scimMappingAddress, "group_mappings.#"),
				),
			},
		},
	})
}

func TestAccOrganizationScimGroupMapping_AMappingThatAllQuietRefusesIsRefusedInThePlan(t *testing.T) {
	_, organizationId := testAccUseKeyOfOrganization(t, organizationWithScim)
	config := func(mapping string) string {
		return fmt.Sprintf(`
resource "allquiet_organization_scim_group_mapping" "test" {
  organization_id = %q
%s
}
`, organizationId, mapping)
	}

	testAccSteps(t,
		resource.TestStep{
			Config: config(`
  automatic = {
    default_team_role = "Member"
  }
  group_mappings = [{
    group_id          = "11111111-1111-1111-1111-111111111111"
    organization_role = "Member"
  }]`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Automatic\s+mapping\s+cannot\s+be\s+combined\s+with\s+group\s+mappings`),
		},
		resource.TestStep{
			Config: config(`
  group_mappings = [{
    group_id = "11111111-1111-1111-1111-111111111111"
    team_ids = ["33333333-3333-3333-3333-333333333333"]
  }]`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Team\s+role\s+is\s+required\s+for\s+a\s+group\s+that\s+maps\s+to\s+teams`),
		},
	)
}

func TestAccOrganizationScimGroups_AKeyThatIsRestrictedToTeamsIsRefusedWithTheKeyThatIsNeeded(t *testing.T) {
	organizationId := testAccVariable(t, organizationWithoutSignIn+"_ID")
	t.Setenv("ALLQUIET_API_KEY", testAccVariable(t, "ALLQUIET_TEST_TEAM_RESTRICTED_API_KEY"))

	testAccSteps(t, resource.TestStep{
		Config: fmt.Sprintf(`
data "allquiet_organization_scim_groups" "all" {
  organization_id = %q
}
`, organizationId),
		ExpectError: regexp.MustCompile(`(?s)API\s+key\s+of\s+the\s+organization,\s+or\s+of\s+its\s+root\s+organization,\s+that\s+is\s+not\s+restricted\s+to\s+teams.*All\s+Quiet\s+answered`),
	})
}
