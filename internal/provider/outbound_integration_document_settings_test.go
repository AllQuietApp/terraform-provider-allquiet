// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

const testAccNotionPageId = "7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a"
const testAccOtherNotionPageId = "0c8e2b9d-4a6f-4d3b-8c52-2e3f4a5b6c7d"

// Creates the block, imports the integration, changes the block, empties it and removes it.
func testAccDocumentSettings(t *testing.T, resourceName string, integrationType string, block string, created map[string]string, changed map[string]string, emptied []string) {
	t.Helper()
	name := "allquiet_outbound_integration." + resourceName
	settings := func(values map[string]string) string {
		lines := "\n"
		for attribute, value := range values {
			lines += fmt.Sprintf("    %s = %q\n", attribute, value)
		}
		return lines
	}
	holds := func(values map[string]string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{}
		for attribute, value := range values {
			checks = append(checks, resource.TestCheckResourceAttr(name, block+"."+attribute, value))
		}
		return resource.ComposeAggregateTestCheckFunc(checks...)
	}
	holdsNone := func(attributes []string) resource.TestCheckFunc {
		checks := []resource.TestCheckFunc{}
		for _, attribute := range attributes {
			checks = append(checks, resource.TestCheckNoResourceAttr(name, block+"."+attribute))
		}
		return resource.ComposeAggregateTestCheckFunc(checks...)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccOutboundIntegrationSettingsConfig(resourceName, integrationType, block, settings(created)),
				Check:  holds(created),
			},
			{
				ResourceName:            name,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{block},
			},
			{
				Config: testAccOutboundIntegrationSettingsConfig(resourceName, integrationType, block, settings(changed)),
				Check:  resource.ComposeAggregateTestCheckFunc(holds(changed), holdsNone(emptied)),
			},
			{
				Config: testAccOutboundIntegrationSettingsConfig(resourceName, integrationType, block, ""),
				Check:  holdsNone(append(emptied, keysOf(changed)...)),
			},
			{
				Config: testAccOutboundIntegrationSettingsConfig(resourceName, integrationType, block, settings(created)),
				Check:  holds(created),
			},
			{
				Config: testAccOutboundIntegrationSettingsConfig(resourceName, integrationType, "", ""),
				Check:  holdsNone(keysOf(created)),
			},
			{
				Config:           testAccOutboundIntegrationSettingsConfig(resourceName, integrationType, "", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
		},
	})
}

func keysOf(values map[string]string) []string {
	keys := []string{}
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

func TestAccOutboundIntegrationResourceConfluenceSettings(t *testing.T) {
	testAccDocumentSettings(t, "confluence", "Confluence", "confluence_settings",
		map[string]string{"cloud_id": "cloud-1", "space_id": "space-1", "page_id": "page-1"},
		map[string]string{"cloud_id": "cloud-1", "space_id": "space-2"},
		[]string{"page_id"})
}

func TestAccOutboundIntegrationResourceNotionSettings(t *testing.T) {
	testAccDocumentSettings(t, "notion", "Notion", "notion_settings",
		map[string]string{"page_id": testAccNotionPageId},
		map[string]string{"page_id": testAccOtherNotionPageId},
		nil)
}

func TestAccOutboundIntegrationResourceGoogleDocsSettings(t *testing.T) {
	testAccDocumentSettings(t, "google_docs", "GoogleDocs", "google_docs_settings",
		map[string]string{"drive_folder_id": "folder-1"},
		map[string]string{"drive_folder_id": "folder-2"},
		nil)
}

func TestAccOutboundIntegrationResourceGoogleSheetsSettings(t *testing.T) {
	testAccDocumentSettings(t, "google_sheets", "GoogleSheets", "google_sheets_settings",
		map[string]string{"drive_folder_id": "folder-1"},
		map[string]string{"drive_folder_id": "folder-2"},
		nil)
}

func TestAccOutboundIntegrationResourceNotionSettings_APageIdInUpperCasePlansNoChange(t *testing.T) {
	upperCase := "7D0F3C1E-5B7A-4C7E-9A43-1F2E3D4C5B6A"
	config := testAccOutboundIntegrationSettingsConfig("notion", "Notion", "notion_settings", fmt.Sprintf("\n    page_id = %q\n", upperCase))

	testAccSteps(t,
		resource.TestStep{
			Config: config,
			Check:  resource.TestCheckResourceAttr("allquiet_outbound_integration.notion", "notion_settings.page_id", upperCase),
		},
		resource.TestStep{
			Config:           config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
	)
}

func TestAccOutboundIntegrationResourceNotionSettings_APageIdThatIsNoUuidIsRefused(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config:      testAccOutboundIntegrationSettingsConfig("notion", "Notion", "notion_settings", "\n    page_id = \"not-an-id\"\n"),
		ExpectError: regexp.MustCompile(`page_id\s+must\s+be\s+a\s+valid\s+UUID`),
	})
}

func TestAccOutboundIntegrationResourceDocumentSettings_ABlockOfAnotherTypeIsRefused(t *testing.T) {
	cases := map[string]struct {
		integrationType string
		block           string
		settings        string
		refusedAs       string
	}{
		"confluence on a webhook":        {"Webhook", "confluence_settings", `cloud_id = "cloud-1"`, "Confluence"},
		"notion on a webhook":            {"Webhook", "notion_settings", fmt.Sprintf("page_id = %q", testAccNotionPageId), "Notion"},
		"google docs on a webhook":       {"Webhook", "google_docs_settings", `drive_folder_id = "folder-1"`, "GoogleDocs"},
		"google sheets on a webhook":     {"Webhook", "google_sheets_settings", `drive_folder_id = "folder-1"`, "GoogleSheets"},
		"google docs on google sheets":   {"GoogleSheets", "google_docs_settings", `drive_folder_id = "folder-1"`, "GoogleDocs"},
		"google sheets on google docs":   {"GoogleDocs", "google_sheets_settings", `drive_folder_id = "folder-1"`, "GoogleSheets"},
		"an empty block on another type": {"Webhook", "confluence_settings", "", "Confluence"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			testAccSteps(t, resource.TestStep{
				Config:      testAccOutboundIntegrationSettingsConfig("other", tc.integrationType, tc.block, "\n    "+tc.settings+"\n"),
				ExpectError: regexp.MustCompile(`not\s+of\s+type\s+` + tc.refusedAs + `\.`),
			})
		})
	}
}

func TestAccOutboundIntegrationDataSource_ShowsTheDocumentSettings(t *testing.T) {
	integration := func(resourceName string, integrationType string, settings string) string {
		return fmt.Sprintf(`
resource "allquiet_outbound_integration" %[1]q {
  display_name = "Document settings (%[2]s)"
  team_id      = allquiet_team.test.id
  type         = %[2]q
  %[3]s
}

data "allquiet_outbound_integration" %[1]q {
  id = allquiet_outbound_integration.%[1]s.id
}
`, resourceName, integrationType, settings)
	}

	testAccSteps(t, resource.TestStep{
		Config: testAccCatchUpTeam +
			integration("confluence", "Confluence", `confluence_settings = { cloud_id = "cloud-1", space_id = "space-1", page_id = "page-1" }`) +
			integration("notion", "Notion", fmt.Sprintf(`notion_settings = { page_id = %q }`, testAccNotionPageId)) +
			integration("google_docs", "GoogleDocs", `google_docs_settings = { drive_folder_id = "folder-1" }`) +
			integration("google_sheets", "GoogleSheets", `google_sheets_settings = { drive_folder_id = "folder-2" }`) +
			integration("unset", "Notion", ""),
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("data.allquiet_outbound_integration.confluence", "confluence_settings.cloud_id", "cloud-1"),
			resource.TestCheckResourceAttr("data.allquiet_outbound_integration.confluence", "confluence_settings.space_id", "space-1"),
			resource.TestCheckResourceAttr("data.allquiet_outbound_integration.confluence", "confluence_settings.page_id", "page-1"),
			resource.TestCheckNoResourceAttr("data.allquiet_outbound_integration.confluence", "notion_settings.%"),
			resource.TestCheckResourceAttr("data.allquiet_outbound_integration.notion", "notion_settings.page_id", testAccNotionPageId),
			resource.TestCheckResourceAttr("data.allquiet_outbound_integration.google_docs", "google_docs_settings.drive_folder_id", "folder-1"),
			resource.TestCheckNoResourceAttr("data.allquiet_outbound_integration.google_docs", "google_sheets_settings.%"),
			resource.TestCheckResourceAttr("data.allquiet_outbound_integration.google_sheets", "google_sheets_settings.drive_folder_id", "folder-2"),
			resource.TestCheckNoResourceAttr("data.allquiet_outbound_integration.unset", "notion_settings.page_id"),
		),
	})
}

// An integration of each document type that the released provider created plans no change with this one.
func TestAccUpgrade_DocumentIntegrationsOfTheReleasedProviderPlanNoChange(t *testing.T) {
	released := releasedProvider(t)

	config := testAccCatchUpTeam
	for resourceName, integrationType := range map[string]string{"confluence": "Confluence", "notion": "Notion", "google_docs": "GoogleDocs", "google_sheets": "GoogleSheets"} {
		config += fmt.Sprintf(`
resource "allquiet_outbound_integration" %[1]q {
  display_name = "Upgrade (%[2]s)"
  team_id      = allquiet_team.test.id
  type         = %[2]q
}
`, resourceName, integrationType)
	}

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
}
