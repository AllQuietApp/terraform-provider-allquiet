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

func TestAccOrganizationScimGroupMapping_ACreateDoesNotReplaceAMappingThatAllQuietAlreadyHolds(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithScim)
	groups, err := client.ListScimGroups(context.Background(), organizationId)
	if err != nil || len(groups) == 0 {
		t.Fatalf("the seeded SCIM groups could not be listed: %v", err)
	}
	stored := &scimGroupMappingBody{GroupMappings: []scimGroupMappingEntry{{GroupId: groups[0].Id, TeamIds: []string{}, OrganizationRole: pointerTo("Member")}}}
	if _, err := client.SaveScimGroupMapping(context.Background(), organizationId, stored); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := client.SaveScimGroupMapping(context.Background(), organizationId, &scimGroupMappingBody{GroupMappings: []scimGroupMappingEntry{}}); err != nil {
			t.Error(err)
		}
	})
	mapping := func(organizationRole string) string {
		return fmt.Sprintf(`
resource "allquiet_organization_scim_group_mapping" "test" {
  organization_id = %q
  group_mappings = [{
    group_id          = %q
    organization_role = %q
  }]
}
`, organizationId, groups[0].Id, organizationRole)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      mapping("Administrator"),
				ExpectError: regexp.MustCompile(`(?s)already\s+holds\s+a\s+SCIM\s+group\s+mapping.*terraform\s+import`),
			},
			{
				PreConfig: func() {
					kept, err := client.ReadScimGroupMapping(context.Background(), organizationId)
					if err != nil || len(kept.GroupMappings) != 1 || kept.GroupMappings[0].OrganizationRole == nil || *kept.GroupMappings[0].OrganizationRole != "Member" {
						t.Fatalf("the refused create must leave the stored mapping as it was: %v", err)
					}
				},
				Config: mapping("Member"),
				Check:  resource.TestCheckResourceAttr(scimMappingAddress, "last_changes.organization_memberships_removed", "0"),
			},
			{
				Config: mapping("Administrator"),
				Check:  resource.TestCheckResourceAttr(scimMappingAddress, "group_mappings.#", "1"),
			},
		},
	})
}

func refusedScimGroups(t *testing.T, organizationVariable string, keyVariable string) {
	t.Helper()
	organizationId := testAccVariable(t, organizationVariable)
	t.Setenv("ALLQUIET_API_KEY", testAccVariable(t, keyVariable))

	testAccSteps(t, resource.TestStep{
		Config: fmt.Sprintf(`
data "allquiet_organization_scim_groups" "all" {
  organization_id = %q
}
`, organizationId),
		ExpectError: regexp.MustCompile(setupKeyRefusal),
	})
}

func TestAccOrganizationScimGroups_AKeyThatIsRestrictedToTeamsIsRefusedWithTheKeyThatIsNeeded(t *testing.T) {
	refusedScimGroups(t, organizationWithoutSignIn+"_ID", "ALLQUIET_TEST_TEAM_RESTRICTED_API_KEY")
}

func TestAccOrganizationScimGroups_TheKeyOfTheRootOrganizationIsRefusedForASubOrganization(t *testing.T) {
	refusedScimGroups(t, "ALLQUIET_TEST_SUB_ORGANIZATION_ID", "ALLQUIET_TEST_ROOT_OF_SUB_ORGANIZATION_API_KEY")
}
