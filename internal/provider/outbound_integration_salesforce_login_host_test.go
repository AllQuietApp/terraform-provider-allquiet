package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const salesforceIntegrationAddress = "allquiet_outbound_integration.salesforce"

func testAccSalesforceConfig(settings string) string {
	if settings == "" {
		return testAccOutboundIntegrationSettingsConfig("salesforce", "Salesforce", "", "")
	}
	return testAccOutboundIntegrationSettingsConfig("salesforce", "Salesforce", "salesforce_settings", "\n"+settings+"\n")
}

func expectSalesforceIntegration(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(salesforceIntegrationAddress, action)}}
}

func expectTheSalesforceLoginHostToBeCleared(address string) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
		plancheck.ExpectKnownValue(address, tfjsonpath.New("salesforce_settings").AtMapKey("login_host"), knownvalue.Null()),
	}}
}

func rememberTheId(address string, id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(address, "id", func(value string) error {
		*id = value
		return nil
	})
}

func allQuietStoresNoSalesforceLoginHost(address string) resource.TestCheckFunc {
	return allQuietStoresTheSalesforceLoginHost(address, "")
}

func allQuietStoresTheSalesforceLoginHost(address string, wanted string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(address, "id", func(id string) error {
		integration, err := testAccClient(os.Getenv("ALLQUIET_API_KEY"), testAccEndpoint()).GetOutboundIntegrationResource(context.Background(), id)
		if err != nil {
			return err
		}
		stored := ""
		if integration.SalesforceSettings != nil && integration.SalesforceSettings.LoginHost != nil {
			stored = *integration.SalesforceSettings.LoginHost
		}
		if stored != wanted {
			return fmt.Errorf("expected All Quiet to store the login host %q, got %q", wanted, stored)
		}
		return nil
	})
}

// storesASalesforceLoginHostOutsideTerraform does what choosing a host in the web app does.
func storesASalesforceLoginHostOutsideTerraform(t *testing.T, id *string, host string, caseCreateOrigin types.String) func() {
	return func() {
		client := testAccClient(os.Getenv("ALLQUIET_API_KEY"), testAccEndpoint())
		integration, err := client.GetOutboundIntegrationResource(context.Background(), *id)
		if err != nil {
			t.Fatal(err)
		}
		withHost := &OutboundIntegrationModel{
			DisplayName:        types.StringValue(integration.DisplayName),
			TeamId:             types.StringValue(integration.TeamId),
			Type:               types.StringValue(integration.Type),
			SalesforceSettings: &SalesforceSettings{LoginHost: types.StringValue(host), CaseCreateOrigin: caseCreateOrigin},
		}
		if _, err := client.UpdateOutboundIntegrationResource(context.Background(), *id, withHost, withHost); err != nil {
			t.Fatal(err)
		}
	}
}

// A salesforce_settings block without login_host resets the host, also one that was chosen in the web app. The plan
// shows that before it happens.
func TestAccOutboundIntegrationResourceSalesforceLoginHost_AHostStoredOutsideTerraformIsClearedVisibly(t *testing.T) {
	var id string
	config := testAccSalesforceConfig(`    case_create_origin = "Web"`)

	testAccSteps(t,
		resource.TestStep{Config: config, Check: rememberTheId(salesforceIntegrationAddress, &id)},
		resource.TestStep{
			PreConfig:          storesASalesforceLoginHostOutsideTerraform(t, &id, "test.salesforce.com", types.StringValue("Web")),
			RefreshState:       true,
			Check:              resource.TestCheckResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host", "test.salesforce.com"),
			ExpectNonEmptyPlan: true,
		},
		resource.TestStep{
			Config:           config,
			ConfigPlanChecks: expectTheSalesforceLoginHostToBeCleared(salesforceIntegrationAddress),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host"),
				allQuietStoresNoSalesforceLoginHost(salesforceIntegrationAddress),
			),
		},
	)
}

// Without a salesforce_settings block Terraform does not manage the settings, so the host of the web app stays.
func TestAccOutboundIntegrationResourceSalesforceLoginHost_WithoutTheBlockAHostStoredOutsideTerraformStays(t *testing.T) {
	var id string
	config := testAccSalesforceConfig("")

	testAccSteps(t,
		resource.TestStep{Config: config, Check: rememberTheId(salesforceIntegrationAddress, &id)},
		resource.TestStep{
			PreConfig:        storesASalesforceLoginHostOutsideTerraform(t, &id, "test.salesforce.com", types.StringNull()),
			Config:           config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			Check:            allQuietStoresTheSalesforceLoginHost(salesforceIntegrationAddress, "test.salesforce.com"),
		},
	)
}

// The state holds no salesforce_settings while the configuration has no block, so the plan that adds the block cannot
// show the stored host as a value that goes. It warns; the unit tests hold the text.
func TestAccOutboundIntegrationResourceSalesforceLoginHost_AddingTheBlockWithoutAHostClearsOneStoredOutsideTerraform(t *testing.T) {
	var id string
	config := testAccSalesforceConfig("")

	testAccSteps(t,
		resource.TestStep{Config: config, Check: rememberTheId(salesforceIntegrationAddress, &id)},
		resource.TestStep{
			PreConfig:        storesASalesforceLoginHostOutsideTerraform(t, &id, "test.salesforce.com", types.StringNull()),
			Config:           testAccSalesforceConfig(`    case_create_origin = "Web"`),
			ConfigPlanChecks: expectSalesforceIntegration(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host"),
				allQuietStoresNoSalesforceLoginHost(salesforceIntegrationAddress),
			),
		},
		resource.TestStep{
			PreConfig:        storesASalesforceLoginHostOutsideTerraform(t, &id, "test.salesforce.com", types.StringValue("Web")),
			Config:           testAccSalesforceConfig("    case_create_origin = \"Web\"\n    login_host         = \"test.salesforce.com\""),
			ConfigPlanChecks: expectSalesforceIntegration(plancheck.ResourceActionNoop),
			Check:            allQuietStoresTheSalesforceLoginHost(salesforceIntegrationAddress, "test.salesforce.com"),
		},
	)
}

const importedSalesforceIntegrationAddress = "allquiet_outbound_integration.imported"

func testAccSalesforceImportConfig(importedSettings string) string {
	return testAccSalesforceConfig(`    login_host = "test.salesforce.com"`) + `
import {
  to = allquiet_outbound_integration.imported
  id = allquiet_outbound_integration.salesforce.id
}

resource "allquiet_outbound_integration" "imported" {
  display_name = allquiet_outbound_integration.salesforce.display_name
  team_id      = allquiet_team.test.id
  type         = "Salesforce"
  salesforce_settings = {
` + importedSettings + `
  }
}
`
}

// The import reads the stored host into the state. The integration is then managed at two addresses, so the last
// step takes the second one out of the state and the integration is deleted once.
func TestAccOutboundIntegrationResourceSalesforceLoginHost_AnImportPlansNoChangeWithTheStoredHostAndShowsTheClearWithoutIt(t *testing.T) {
	forgetsTheImport := testAccSalesforceConfig(`    login_host = "test.salesforce.com"`) + `
removed {
  from = allquiet_outbound_integration.imported

  lifecycle {
    destroy = false
  }
}
`
	t.Run("with the stored host", func(t *testing.T) {
		testAccSteps(t,
			resource.TestStep{Config: testAccSalesforceConfig(`    login_host = "test.salesforce.com"`)},
			resource.TestStep{
				Config: testAccSalesforceImportConfig(`    login_host = "test.salesforce.com"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(importedSalesforceIntegrationAddress, plancheck.ResourceActionNoop),
				}},
				Check: resource.TestCheckResourceAttr(importedSalesforceIntegrationAddress, "salesforce_settings.login_host", "test.salesforce.com"),
			},
			resource.TestStep{Config: forgetsTheImport},
		)
	})

	t.Run("without the host", func(t *testing.T) {
		testAccSteps(t,
			resource.TestStep{Config: testAccSalesforceConfig(`    login_host = "test.salesforce.com"`)},
			resource.TestStep{
				Config:             testAccSalesforceImportConfig(`    # no login host`),
				ConfigPlanChecks:   expectTheSalesforceLoginHostToBeCleared(importedSalesforceIntegrationAddress),
				Check:              allQuietStoresNoSalesforceLoginHost(importedSalesforceIntegrationAddress),
				ExpectNonEmptyPlan: true,
			},
			resource.TestStep{Config: forgetsTheImport},
		)
	})
}

func TestAccOutboundIntegrationResourceSalesforceLoginHost(t *testing.T) {
	loginHost := func(host string) resource.TestCheckFunc {
		return resource.TestCheckResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host", host)
	}
	noLoginHost := resource.TestCheckNoResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host")
	emptyPlan := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	testAccSteps(t,
		resource.TestStep{
			Config: testAccSalesforceConfig(`    login_host = "example.my.salesforce.com"`),
			Check:  loginHost("example.my.salesforce.com"),
		},
		importStep(salesforceIntegrationAddress),
		resource.TestStep{
			Config:           testAccSalesforceConfig(`    login_host = "test.salesforce.com"`),
			ConfigPlanChecks: expectSalesforceIntegration(plancheck.ResourceActionUpdate),
			Check:            loginHost("test.salesforce.com"),
		},
		// Left out of the block, the plan shows that the host goes, and the apply clears it.
		resource.TestStep{
			Config:           testAccSalesforceConfig(`    # the login host goes`),
			ConfigPlanChecks: expectTheSalesforceLoginHostToBeCleared(salesforceIntegrationAddress),
			Check:            resource.ComposeAggregateTestCheckFunc(noLoginHost, allQuietStoresNoSalesforceLoginHost(salesforceIntegrationAddress)),
		},
		resource.TestStep{
			Config:           testAccSalesforceConfig(`    # the login host goes`),
			ConfigPlanChecks: emptyPlan,
		},
		resource.TestStep{
			Config:           testAccSalesforceConfig(`    case_create_origin = "Web"`),
			ConfigPlanChecks: expectSalesforceIntegration(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				noLoginHost,
				resource.TestCheckResourceAttr(salesforceIntegrationAddress, "salesforce_settings.case_create_origin", "Web"),
			),
		},
		resource.TestStep{
			Config: testAccSalesforceConfig(`    case_create_origin = "Web"
    login_host         = "login.salesforce.com"`),
			ConfigPlanChecks: expectSalesforceIntegration(plancheck.ResourceActionUpdate),
			Check:            loginHost("login.salesforce.com"),
		},
		resource.TestStep{
			Config: testAccSalesforceConfig(`    case_create_origin = "Web"
    login_host         = "login.salesforce.com"`),
			ConfigPlanChecks: emptyPlan,
		},
	)
}

func TestAccOutboundIntegrationResourceSalesforceLoginHost_WithoutOneAllQuietStoresNone(t *testing.T) {
	testAccSteps(t,
		resource.TestStep{
			Config: testAccSalesforceConfig(`    case_create_origin = "Web"`),
			Check:  resource.TestCheckNoResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host"),
		},
		resource.TestStep{
			Config:           testAccSalesforceConfig(`    case_create_origin = "Phone"`),
			ConfigPlanChecks: expectSalesforceIntegration(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckNoResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host"),
		},
	)
}

func TestAccOutboundIntegrationResourceSalesforceLoginHost_AnInvalidHostIsRefused(t *testing.T) {
	refused := func(host string, planOnly bool, reason string) resource.TestStep {
		return resource.TestStep{
			Config:      testAccSalesforceConfig(`    login_host = "` + host + `"`),
			PlanOnly:    planOnly,
			ExpectError: regexp.MustCompile(`(?s)` + strings.ReplaceAll(regexp.QuoteMeta(reason), " ", `\s+`)),
		}
	}
	inThePlan := "host name in lower case"

	testAccSteps(t,
		refused("https://example.my.salesforce.com/", true, inThePlan),
		refused("Example.my.salesforce.com", true, inThePlan),
		refused("example.my.salesforce.com/setup", true, inThePlan),
		refused("example.file.force.com", true, "example.my.salesforce.com"),
		refused("salesforce.example.com", false, "The Salesforce domain is not valid."),
	)
}

func TestAccSalesforcePackageStatusDataSource_AnIntegrationThatIsNotConnectedIsRefusedWithTheReason(t *testing.T) {
	testAccTicketLookupIsRefused(t, "Salesforce", "No Salesforce access token found.",
		`data "allquiet_outbound_integration_salesforce_package_status" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`)
}

func TestAccSalesforcePackageStatusDataSource_AnIntegrationOfAnotherTypeIsRefusedWithTheReason(t *testing.T) {
	testAccTicketLookupIsRefused(t, "Webhook", "The integration is not of type Salesforce.",
		`data "allquiet_outbound_integration_salesforce_package_status" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`)
}

// The released provider knows no salesforce_settings, so its state holds no login host.
func TestAccUpgrade_ASalesforceIntegrationOfTheReleasedProviderGetsALoginHostInPlace(t *testing.T) {
	released := releasedProvider(t)
	config := testAccSalesforceConfig("")
	var id string

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: config, Check: rememberTheId(salesforceIntegrationAddress, &id)},
			// The released provider sends no Salesforce settings, so a host chosen in the web app stays.
			{
				PreConfig:         storesASalesforceLoginHostOutsideTerraform(t, &id, "example.my.salesforce.com", types.StringNull()),
				ExternalProviders: released,
				Config:            strings.Replace(config, "Outbound settings (", "Renamed by the released provider (", 1),
				Check:             allQuietStoresTheSalesforceLoginHost(salesforceIntegrationAddress, "example.my.salesforce.com"),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   strings.Replace(config, "Outbound settings (", "Renamed by the released provider (", 1),
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				Check:                    allQuietStoresTheSalesforceLoginHost(salesforceIntegrationAddress, "example.my.salesforce.com"),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   testAccSalesforceConfig(`    login_host = "test.salesforce.com"`),
				ConfigPlanChecks:         expectSalesforceIntegration(plancheck.ResourceActionUpdate),
				Check:                    resource.TestCheckResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host", "test.salesforce.com"),
			},
		},
	})
}
