package provider

import (
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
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

func TestAccOutboundIntegrationResourceSalesforceLoginHost(t *testing.T) {
	loginHost := func(host string) resource.TestCheckFunc {
		return resource.TestCheckResourceAttr(salesforceIntegrationAddress, "salesforce_settings.login_host", host)
	}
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
		// Left out, the stored host stays: in the plan, and when another setting changes.
		resource.TestStep{
			Config:           testAccSalesforceConfig(`    # the login host stays`),
			ConfigPlanChecks: emptyPlan,
			Check:            loginHost("test.salesforce.com"),
		},
		resource.TestStep{
			Config:           testAccSalesforceConfig(`    case_create_origin = "Web"`),
			ConfigPlanChecks: expectSalesforceIntegration(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				loginHost("test.salesforce.com"),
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

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: config},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   config,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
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
