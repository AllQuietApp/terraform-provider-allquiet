// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The acceptance tests have no integration that is connected to Confluence, Notion or Google, so they see
// only the refusal. The unit tests cover what a connected integration returns.
func TestAccDocumentLookupDataSources_AnIntegrationThatIsNotConnectedIsRefusedWithTheReason(t *testing.T) {
	cases := map[string]struct {
		integrationType string
		dataSource      string
		parameters      string
		reason          string
	}{
		"confluence sites":                  {"Confluence", "confluence_sites", "", `No\s+Confluence\s+access\s+token\s+found`},
		"confluence spaces":                 {"Confluence", "confluence_spaces", `cloud_id = "cloud-1"`, `No\s+Confluence\s+access\s+token\s+found`},
		"confluence pages":                  {"Confluence", "confluence_pages", "cloud_id = \"cloud-1\"\n  space_id = \"space-1\"", `No\s+Confluence\s+access\s+token\s+found`},
		"notion pages":                      {"Notion", "notion_pages", `search = "Operations"`, `No\s+Notion\s+access\s+token\s+found`},
		"google drive folders of docs":      {"GoogleDocs", "google_drive_folders", "", `No\s+Google\s+access\s+token\s+found`},
		"google drive folders of sheets":    {"GoogleSheets", "google_drive_folders", `parent_id = "folder-1"`, `No\s+Google\s+access\s+token\s+found`},
		"google drive folders of a webhook": {"Webhook", "google_drive_folders", "", `not\s+of\s+type\s+GoogleDocs\s+or\s+GoogleSheets`},
		"notion pages of a webhook":         {"Webhook", "notion_pages", "", `not\s+of\s+type\s+Notion`},
		"confluence sites of a webhook":     {"Webhook", "confluence_sites", "", `not\s+of\s+type\s+Confluence`},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			testAccSteps(t, resource.TestStep{
				Config: testAccCatchUpTeam + fmt.Sprintf(`
resource "allquiet_outbound_integration" "test" {
  display_name = "Document lookup (%[1]s)"
  team_id      = allquiet_team.test.id
  type         = %[1]q
}

data "allquiet_outbound_integration_%[2]s" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  %[3]s
}
`, tc.integrationType, tc.dataSource, tc.parameters),
				ExpectError: regexp.MustCompile(tc.reason),
			})
		})
	}
}
