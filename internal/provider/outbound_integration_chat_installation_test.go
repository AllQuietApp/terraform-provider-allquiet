package provider

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

type chatInstallationCase struct {
	integrationType     string
	settings            string
	environmentVariable string
	tool                string
	// What the configuration of an imported integration holds when it names no installation. All Quiet returns
	// settings for Microsoft Teams and none for Google Chat.
	settingsWithoutInstallation string
	notReadByAnImport           string
}

var chatInstallationCases = map[string]chatInstallationCase{
	"Microsoft Teams": {"Teams", "teams_settings", "ALLQUIET_TEST_TEAMS_INSTALLATION_ID", "Microsoft Teams", "    # the installation stays", "teams_settings.installation_id"},
	"Google Chat":     {"GoogleChat", "google_chat_settings", "ALLQUIET_TEST_GOOGLE_CHAT_INSTALLATION_ID", "Google Chat", "", "google_chat_settings"},
}

const chatIntegrationAddress = "allquiet_outbound_integration.chat"

// The id of an installation comes from the message the All Quiet app posts after it was added to a team in Microsoft
// Teams or to a Google Chat space, so a test cannot make one. All Quiet ends an installation together with the last
// integration that uses it: name an installation that another integration keeps in use.
func (c chatInstallationCase) installationId(t *testing.T) string {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skip("acceptance test")
	}
	installationId := os.Getenv(c.environmentVariable)
	if installationId == "" {
		t.Skipf("Skipping the %s acceptance test: set %s to the id of an installation of the All Quiet app in %s that another integration uses", c.tool, c.environmentVariable, c.tool)
	}
	return installationId
}

func (c chatInstallationCase) config(displayName string, settings string) string {
	block := ""
	if settings != "" {
		block = fmt.Sprintf("\n  %s = {\n%s\n  }\n", c.settings, settings)
	}
	return fmt.Sprintf(`
resource "allquiet_team" "test" {
  display_name = "Chat installation (%[1]s)"
}

resource "allquiet_outbound_integration" "chat" {
  display_name = %[2]q
  team_id      = allquiet_team.test.id
  type         = %[1]q
%[3]s}
`, c.integrationType, displayName, block)
}

// A failed check is printed in the log of a run, so it names neither the id it expected nor the one it found.
func (c chatInstallationCase) holdsTheInstallationId(address string, installationId string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(address, c.settings+".installation_id", func(stored string) error {
		if stored != installationId {
			return errors.New("the state does not hold the installation id of the configuration")
		}
		return nil
	})
}

func (c chatInstallationCase) installation(installationId string) string {
	return fmt.Sprintf("    installation_id = %q", installationId)
}

func expectChatIntegration(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(chatIntegrationAddress, action)}}
}

func TestAccOutboundIntegrationResourceChatInstallation_CreatesAConnectedIntegration(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			installationId := c.installationId(t)

			testAccSteps(t,
				resource.TestStep{
					Config: c.config("From an installation", c.installation(installationId)),
					Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttr(chatIntegrationAddress, "type", c.integrationType),
						resource.TestCheckResourceAttr(chatIntegrationAddress, "is_connected", "true"),
						c.holdsTheInstallationId(chatIntegrationAddress, installationId),
					),
				},
				resource.TestStep{
					Config:           c.config("From an installation", c.installation(installationId)),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				},
			)
		})
	}
}

func TestAccOutboundIntegrationResourceChatInstallation_AnotherAttributeChangesInPlace(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			installationId := c.installationId(t)

			testAccSteps(t,
				resource.TestStep{Config: c.config("Created", c.installation(installationId))},
				resource.TestStep{
					Config:           c.config("Renamed", c.installation(installationId)),
					ConfigPlanChecks: expectChatIntegration(plancheck.ResourceActionUpdate),
					Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttr(chatIntegrationAddress, "display_name", "Renamed"),
						resource.TestCheckResourceAttr(chatIntegrationAddress, "is_connected", "true"),
						c.holdsTheInstallationId(chatIntegrationAddress, installationId),
					),
				},
			)
		})
	}
}

func TestAccOutboundIntegrationResourceTeamsInstallation_ItsSettingsChangeInPlace(t *testing.T) {
	c := chatInstallationCases["Microsoft Teams"]
	installationId := c.installationId(t)

	testAccSteps(t,
		resource.TestStep{Config: c.config("Settings", c.installation(installationId))},
		resource.TestStep{
			Config:           c.config("Settings", c.installation(installationId)+"\n    tag_on_call_members = true"),
			ConfigPlanChecks: expectChatIntegration(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(chatIntegrationAddress, "teams_settings.tag_on_call_members", "true"),
		},
	)
}

func TestAccOutboundIntegrationResourceChatInstallation_AnotherInstallationPlansAReplacement(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			installationId := c.installationId(t)

			testAccSteps(t,
				resource.TestStep{Config: c.config("Stays", c.installation(installationId))},
				// The apply replaces the integration and then fails, because the other id names no installation.
				resource.TestStep{
					Config:           c.config("Stays", c.installation(uuid.NewString())),
					ConfigPlanChecks: expectChatIntegration(plancheck.ResourceActionDestroyBeforeCreate),
					ExpectError:      regexp.MustCompile(`(?s)Installation\s+not\s+found`),
				},
			)
		})
	}
}

const importedChatIntegrationAddress = "allquiet_outbound_integration.imported"

// imports adds a second resource that imports the integration of the first, with settings of its own. The state of
// the first cannot be imported into again while it holds the integration.
func (c chatInstallationCase) imports(created string, settings string) string {
	block := ""
	if settings != "" {
		block = fmt.Sprintf("\n  %s = {\n%s\n  }\n", c.settings, settings)
	}
	return created + fmt.Sprintf(`
import {
  to = allquiet_outbound_integration.imported
  id = allquiet_outbound_integration.chat.id
}

resource "allquiet_outbound_integration" "imported" {
  display_name = allquiet_outbound_integration.chat.display_name
  team_id      = allquiet_team.test.id
  type         = %[1]q
%[2]s}
`, c.integrationType, block)
}

// forgetsTheImport takes the second resource out of the state, so that the integration is deleted once.
func (c chatInstallationCase) forgetsTheImport(created string) resource.TestStep {
	return resource.TestStep{Config: created + `
removed {
  from = allquiet_outbound_integration.imported

  lifecycle {
    destroy = false
  }
}
`}
}

func expectImportedChatIntegration(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(importedChatIntegrationAddress, action)}}
}

// The state of an import holds no installation id. With the id of its installation in the configuration, the first
// apply stores the id in the state and changes nothing in All Quiet.
func TestAccOutboundIntegrationResourceChatInstallation_AnImportPlansNoReplacement(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			installationId := c.installationId(t)
			created := c.config("Imported", c.installation(installationId))
			imported := c.imports(created, c.installation(installationId))

			testAccSteps(t,
				resource.TestStep{Config: created},
				importStep(chatIntegrationAddress, c.notReadByAnImport),
				resource.TestStep{
					Config:           imported,
					ConfigPlanChecks: expectImportedChatIntegration(plancheck.ResourceActionUpdate),
					Check: resource.ComposeAggregateTestCheckFunc(
						c.holdsTheInstallationId(importedChatIntegrationAddress, installationId),
						resource.TestCheckResourceAttr(importedChatIntegrationAddress, "is_connected", "true"),
					),
				},
				resource.TestStep{
					Config:           imported,
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				},
				c.forgetsTheImport(created),
			)
		})
	}
}

func TestAccOutboundIntegrationResourceChatInstallation_AnImportWithoutTheInstallationIdPlansNoChange(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			created := c.config("Imported", c.installation(c.installationId(t)))
			imported := c.imports(created, c.settingsWithoutInstallation)

			testAccSteps(t,
				resource.TestStep{Config: created},
				resource.TestStep{
					Config:           imported,
					ConfigPlanChecks: expectImportedChatIntegration(plancheck.ResourceActionNoop),
					Check:            resource.TestCheckNoResourceAttr(importedChatIntegrationAddress, c.settings+".installation_id"),
				},
				resource.TestStep{
					Config:           imported,
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				},
				c.forgetsTheImport(created),
			)
		})
	}
}

func TestAccOutboundIntegrationResourceChatInstallation_AnImportWithAnotherInstallationIdIsRefused(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			created := c.config("Imported", c.installation(c.installationId(t)))

			testAccSteps(t,
				resource.TestStep{Config: created},
				resource.TestStep{
					Config:           c.imports(created, c.installation(uuid.NewString())),
					ConfigPlanChecks: expectImportedChatIntegration(plancheck.ResourceActionUpdate),
					ExpectError:      regexp.MustCompile(`(?s)installation\s+of\s+an\s+integration\s+cannot\s+be\s+changed`),
				},
				c.forgetsTheImport(created),
			)
		})
	}
}

func TestAccOutboundIntegrationResourceChatInstallation_WithoutAnInstallationIdIsRefusedInThePlan(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			refusal := regexp.MustCompile(`(?s)Add\s+the\s+All\s+Quiet\s+app\s+to\s+a\s+.*` + regexp.QuoteMeta(c.settings+".installation_id"))

			testAccSteps(t,
				resource.TestStep{Config: c.config("No installation", ""), PlanOnly: true, ExpectError: refusal},
				resource.TestStep{Config: c.config("No installation", "    # no installation_id"), PlanOnly: true, ExpectError: refusal},
			)
		})
	}
}

// The refused value is marked with a character that nothing else in the output of Terraform holds, so the expression
// fails when Terraform prints the value anywhere, also as the line of the configuration.
func TestAccOutboundIntegrationResourceChatInstallation_AnIdThatIsNoUuidIsRefusedInThePlanWithoutPrintingIt(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			refusedWithoutTheValue := regexp.MustCompile(`(?s)\A[^~]*The\s+installation\s+id\s+is\s+not\s+valid[^~]*` +
				regexp.QuoteMeta(c.settings+".installation_id") + `\s+is\s+not\s+an\s+installation\s+id[^~]*\z`)

			testAccSteps(t, resource.TestStep{
				Config:      c.config("No installation", c.installation("https://example.com/~install~/"+uuid.NewString())),
				PlanOnly:    true,
				ExpectError: refusedWithoutTheValue,
			})
		})
	}
}

func TestAccOutboundIntegrationResourceChatInstallation_AnUnknownInstallationIsRefused(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			testAccSteps(t, resource.TestStep{
				Config:      c.config("No installation", c.installation(uuid.NewString())),
				ExpectError: regexp.MustCompile(`(?s)Installation\s+not\s+found`),
			})
		})
	}
}

// The released provider knows neither installation_id nor google_chat_settings. It manages such an integration after
// an import, so its state holds no installation id.
func TestAccUpgrade_ChatIntegrationsOfAnInstallationPlanNoChange(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			installationId := c.installationId(t)
			released := releasedProvider(t)
			withoutSettings := c.config("Upgraded", "")
			withInstallation := c.config("Upgraded", c.installation(installationId))

			resource.Test(t, resource.TestCase{
				PreCheck: func() { testAccPreCheck(t) },
				Steps: []resource.TestStep{
					{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Config: withInstallation},
					{ExternalProviders: released, Config: withoutSettings},
					{
						ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
						Config:                   withoutSettings,
						ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
					},
					{
						ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
						Config:                   withInstallation,
						ConfigPlanChecks:         expectChatIntegration(plancheck.ResourceActionUpdate),
						Check:                    c.holdsTheInstallationId(chatIntegrationAddress, installationId),
					},
				},
			})
		})
	}
}

// Terraform plans again during the apply, when the id is known. A provider that then asks for a replacement changes
// the planned action, which Terraform reports as a bug of the provider. So the plan refuses what it cannot judge.
func TestAccOutboundIntegrationResourceChatInstallation_AnIdKnownOnlyAfterTheApplyIsRefusedInThePlanOfAnIntegrationThatHasOne(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			installationId := c.installationId(t)
			created := c.config("Known later", c.installation(installationId))
			knownLater := `
resource "terraform_data" "other_installation" {
  input = "` + uuid.NewString() + `"
}
` + c.config("Known later", "    installation_id = terraform_data.other_installation.output")

			testAccSteps(t,
				resource.TestStep{Config: created},
				resource.TestStep{
					Config:      knownLater,
					ExpectError: regexp.MustCompile(`(?s)The\s+installation\s+id\s+is\s+not\s+known\s+yet.*` + regexp.QuoteMeta(c.settings+".installation_id") + `\s+is\s+known\s+only\s+after\s+the\s+apply`),
				},
				resource.TestStep{
					Config:   created,
					PlanOnly: true,
					Check:    c.holdsTheInstallationId(chatIntegrationAddress, installationId),
				},
			)
		})
	}
}

// The input is marked sensitive so that no plan shows the id on its way through the other resource.
func TestAccOutboundIntegrationResourceChatInstallation_AnIdKnownOnlyAfterTheApplyCreatesTheIntegration(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			installationId := c.installationId(t)
			knownLater := `
resource "terraform_data" "installation" {
  input = sensitive("` + installationId + `")
}
` + c.config("Known at the apply", "    installation_id = terraform_data.installation.output")

			testAccSteps(t,
				resource.TestStep{
					Config: knownLater,
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(chatIntegrationAddress, plancheck.ResourceActionCreate),
						plancheck.ExpectUnknownValue(chatIntegrationAddress, tfjsonpath.New(c.settings).AtMapKey("installation_id")),
					}},
					Check: c.holdsTheInstallationId(chatIntegrationAddress, installationId),
				},
				resource.TestStep{Config: knownLater, PlanOnly: true},
			)
		})
	}
}

// Terraform plans the configuration before it destroys, and the provider cannot tell that plan from any other, so the
// refusal of an id that is not known yet stops a destroy as well. With the id known, the destroy goes through.
func TestAccOutboundIntegrationResourceChatInstallation_ADestroyIsRefusedWhileTheIdIsNotKnownAndWorksOnceItIs(t *testing.T) {
	for name, c := range chatInstallationCases {
		t.Run(name, func(t *testing.T) {
			installationId := c.installationId(t)
			created := c.config("Destroyed", c.installation(installationId))
			knownLater := `
resource "terraform_data" "other_installation" {
  input = "` + uuid.NewString() + `"
}
` + c.config("Destroyed", "    installation_id = terraform_data.other_installation.output")

			testAccSteps(t,
				resource.TestStep{Config: created},
				resource.TestStep{
					Config:      knownLater,
					Destroy:     true,
					ExpectError: regexp.MustCompile(`(?s)The\s+installation\s+id\s+is\s+not\s+known\s+yet.*terraform\s+destroy\s+-refresh=false`),
				},
				resource.TestStep{Config: created, PlanOnly: true, Check: c.holdsTheInstallationId(chatIntegrationAddress, installationId)},
				resource.TestStep{Config: created, Destroy: true},
			)
		})
	}
}
