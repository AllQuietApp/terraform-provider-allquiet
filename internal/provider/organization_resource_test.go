package provider

import (
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestAccOrganization_SubOrganizationWithItsOwnTeam(t *testing.T) {
	testAccUseRootOrganizationKey(t)
	config := func(displayName string) string {
		return `
resource "allquiet_organization" "test" {
  display_name = "` + displayName + `"
}

provider "allquiet" {
  alias           = "test"
  organization_id = allquiet_organization.test.id
}

resource "allquiet_team" "test" {
  provider     = allquiet.test
  display_name = "Team of the sub-organization"
}

data "allquiet_organization" "by_id" {
  id = allquiet_organization.test.id
}

data "allquiet_organization" "by_name" {
  display_name = allquiet_organization.test.display_name
}

data "allquiet_organization" "root" {
  id = allquiet_organization.test.root_organization_id
}
`
	}
	address := "allquiet_organization.test"
	name := "Sub-organization " + uuid.New().String()

	testAccSteps(t,
		resource.TestStep{Config: config(name), Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(address, "display_name", name),
			resource.TestCheckResourceAttrSet(address, "root_organization_id"),
			resource.TestCheckResourceAttrSet("allquiet_team.test", "id"),
			resource.TestCheckResourceAttr("data.allquiet_organization.by_id", "display_name", name),
			resource.TestCheckResourceAttrPair("data.allquiet_organization.by_name", "id", address, "id"),
			resource.TestCheckResourceAttrPair("data.allquiet_organization.by_name", "root_organization_id", address, "root_organization_id"),
			resource.TestCheckResourceAttr(address, "is_root_organization", "false"),
			resource.TestCheckResourceAttrPair(address, "root_organization_display_name", "data.allquiet_organization.root", "display_name"),
			resource.TestCheckResourceAttrSet(address, "created_at"),
			resource.TestCheckResourceAttr("data.allquiet_organization.root", "is_root_organization", "true"),
			resource.TestCheckNoResourceAttr("data.allquiet_organization.root", "root_organization_id"),
			resource.TestCheckNoResourceAttr("data.allquiet_organization.root", "root_organization_display_name"),
			resource.TestCheckResourceAttrSet("data.allquiet_organization.root", "billable_user_id"),
			resource.TestCheckResourceAttrSet("data.allquiet_organization.root", "created_at"),
			resource.TestCheckResourceAttrPair("data.allquiet_organization.by_name", "is_root_organization", address, "is_root_organization"),
			resource.TestCheckResourceAttrPair("data.allquiet_organization.by_name", "created_at", address, "created_at"),
		)},
		importStep(address),
		resource.TestStep{Config: config(name + " renamed"), Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(address, "display_name", name+" renamed"),
			resource.TestCheckResourceAttrSet(address, "updated_at"),
		)},
		resource.TestStep{
			Config:           config(name + " renamed"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
	)
}

func TestAccOrganization_WhatAllQuietReportsCannotBeConfigured(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config: `
resource "allquiet_organization" "test" {
  display_name         = "Sub-organization"
  root_organization_id = "` + uuid.New().String() + `"
}
`,
		ExpectError: regexp.MustCompile(`(?si)read-only|decided\s+automatically`),
	})
}

func TestAccOrganizationDataSource_NeedsOneKnownOrganization(t *testing.T) {
	testAccSteps(t,
		resource.TestStep{Config: `data "allquiet_organization" "test" {}`, ExpectError: regexp.MustCompile(`(?s)Exactly\s+one.*id.*display_name`)},
	)
	testAccSteps(t,
		resource.TestStep{Config: `data "allquiet_organization" "test" { display_name = "No such organization" }`, ExpectError: regexp.MustCompile(`(?s)No\s+such\s+organization`)},
	)
}
