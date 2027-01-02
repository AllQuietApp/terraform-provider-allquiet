package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const singleSignOnAddress = "allquiet_organization_single_sign_on.test"

type singleSignOnConfig struct {
	organizationId   string
	authority        string
	clientId         string
	clientSecret     string
	domains          []string
	breakGlassEmails []string
	more             string
}

func (c singleSignOnConfig) String() string {
	return fmt.Sprintf(`
resource "allquiet_organization_single_sign_on" "test" {
  organization_id = %q
  authority       = %q
  client_id       = %q
  client_secret   = %q
  domains         = %s

  break_glass_emails = %s
  scopes             = ["openid", "profile", "email"]%s
}
`, c.organizationId, c.authority, c.clientId, c.clientSecret, quoted(c.domains), quoted(c.breakGlassEmails), c.more)
}

// All Quiet accepts only an authority whose host resolves.
func madeUpAuthority() string {
	return "https://example.com/idp-" + uuid.New().String() + "/"
}

func madeUpDomain() string {
	return "sso-" + strings.ReplaceAll(uuid.New().String(), "-", "") + ".example.com"
}

func differsFrom(address string, attribute string, remembered *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(address, attribute, func(value string) error {
		if value == *remembered {
			return fmt.Errorf("%s is unchanged", attribute)
		}
		return nil
	})
}

func noSingleSignOnRequestWaits(client *AllQuietAPIClient, organizationId string) func(*terraform.State) error {
	return func(*terraform.State) error {
		remote, err := client.ReadSingleSignOn(context.Background(), organizationId)
		if err != nil {
			return err
		}
		if remote.Request != nil {
			return fmt.Errorf("a single sign-on request still waits")
		}
		return nil
	}
}

func testAccSingleSignOn(t *testing.T, checkDestroy func(*terraform.State) error, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkDestroy,
		Steps:                    steps,
	})
}

func TestAccOrganizationSingleSignOn_ARequestIsSubmittedResubmittedOnAChangeAndCancelledOnDestroy(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithoutSignIn)
	first, second := madeUpDomain(), madeUpDomain()
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "first-client",
		clientSecret: "EXAMPLE_SECRET_first", domains: []string{first}, breakGlassEmails: []string{"break-glass@" + first},
	}
	changed := config
	changed.clientId, changed.domains = "second-client", []string{first, second}
	var requestId, txtValue string
	txtRecords := tfjsonpath.New("dns_txt_records")

	testAccSingleSignOn(t, noSingleSignOnRequestWaits(client, organizationId),
		resource.TestStep{
			Config: config.String(),
			Check: resource.ComposeAggregateTestCheckFunc(
				rememberAttribute(singleSignOnAddress, "dns_txt_records."+first, &txtValue),
				resource.TestCheckResourceAttr(singleSignOnAddress, "id", organizationId),
				resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Pending"),
				resource.TestCheckResourceAttrSet(singleSignOnAddress, "dns_txt_records."+first),
				resource.TestCheckResourceAttrSet(singleSignOnAddress, "request.expires_at"),
				resource.TestCheckResourceAttr(singleSignOnAddress, "request.all_domains_verified", "false"),
				resource.TestCheckResourceAttr(singleSignOnAddress, "request.break_glass_email_states.%", "1"),
				resource.TestCheckNoResourceAttr(singleSignOnAddress, "active_tenant.id"),
				rememberAttribute(singleSignOnAddress, "request.id", &requestId),
			),
		},
		resource.TestStep{Config: config.String(), PlanOnly: true},
		resource.TestStep{
			Config: changed.String(),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectKnownValue(singleSignOnAddress, txtRecords.AtMapKey(first), knownvalue.NotNull()),
				plancheck.ExpectUnknownValue(singleSignOnAddress, txtRecords.AtMapKey(second)),
			}},
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrWith(singleSignOnAddress, "dns_txt_records."+first, func(value string) error {
					if value != txtValue {
						return fmt.Errorf("the TXT value of a domain that stays changed")
					}
					return nil
				}),
				resource.TestCheckResourceAttr(singleSignOnAddress, "client_id", "second-client"),
				resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Pending"),
				differsFrom(singleSignOnAddress, "request.id", &requestId),
				resource.TestCheckResourceAttrSet(singleSignOnAddress, "dns_txt_records."+first),
				resource.TestCheckResourceAttrSet(singleSignOnAddress, "dns_txt_records."+second),
			),
		},
		importStep(singleSignOnAddress, "client_secret"),
	)
}

func TestAccOrganizationSingleSignOn_ARequestCancelledElsewhereIsSubmittedAgain(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithoutSignIn)
	domain := madeUpDomain()
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "client",
		clientSecret: "EXAMPLE_SECRET_cancelled", domains: []string{domain}, breakGlassEmails: []string{"break-glass@" + domain},
	}
	var requestId string

	testAccSingleSignOn(t, noSingleSignOnRequestWaits(client, organizationId),
		resource.TestStep{Config: config.String(), Check: rememberAttribute(singleSignOnAddress, "request.id", &requestId)},
		resource.TestStep{
			PreConfig: func() {
				if _, err := client.CancelSingleSignOnRequest(context.Background(), organizationId); err != nil {
					t.Fatal(err)
				}
			},
			Config: config.String(),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Pending"),
				differsFrom(singleSignOnAddress, "request.id", &requestId),
			),
		},
	)
}

func activeSingleSignOnOf(t *testing.T, client *AllQuietAPIClient, organizationId string) *singleSignOnTenantResponse {
	t.Helper()
	remote, err := client.ReadSingleSignOn(context.Background(), organizationId)
	if err != nil {
		t.Fatal(err)
	}
	if remote.Tenant == nil {
		t.Fatal("the organization has no sign-in tenant")
	}
	if remote.Request != nil {
		t.Fatal("a single sign-on request of another test still waits")
	}
	return remote.Tenant
}

func theSignInTenantStaysWithoutARequest(client *AllQuietAPIClient, organizationId string, tenant *singleSignOnTenantResponse) func(*terraform.State) error {
	return func(*terraform.State) error {
		remote, err := client.ReadSingleSignOn(context.Background(), organizationId)
		if err != nil {
			return err
		}
		if remote.Request != nil {
			return fmt.Errorf("a single sign-on request still waits")
		}
		if remote.Tenant == nil || remote.Tenant.Authority != tenant.Authority || remote.Tenant.ClientId != tenant.ClientId {
			return fmt.Errorf("the sign-in tenant did not stay as it was")
		}
		return nil
	}
}

func TestAccOrganizationSingleSignOn_AnActiveTenantIsRenewedByARequestAndKeepsItsValuesUntilApproval(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithSignIn)
	tenant := activeSingleSignOnOf(t, client, organizationId)
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "renewed-client",
		clientSecret: "EXAMPLE_SECRET_renewed", domains: tenant.Domains, breakGlassEmails: tenant.BreakGlassEmails,
	}
	var requestId string

	testAccSingleSignOn(t, theSignInTenantStaysWithoutARequest(client, organizationId, tenant),
		resource.TestStep{
			Config: config.String(),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Pending"),
				resource.TestCheckResourceAttr(singleSignOnAddress, "authority", config.authority),
				resource.TestCheckResourceAttr(singleSignOnAddress, "active_tenant.authority", tenant.Authority),
				resource.TestCheckResourceAttr(singleSignOnAddress, "active_tenant.client_id", tenant.ClientId),
				resource.TestCheckResourceAttr(singleSignOnAddress, "request.needs_owner_confirmation", "true"),
				resource.TestCheckNoResourceAttr(singleSignOnAddress, "request.owner_confirmed_at"),
				resource.TestCheckResourceAttrSet(singleSignOnAddress, "request.automatic_approval_blocked_reason"),
				rememberAttribute(singleSignOnAddress, "request.id", &requestId),
			),
		},
		resource.TestStep{Config: config.String(), PlanOnly: true},
		resource.TestStep{
			PreConfig: func() {
				if _, err := client.CancelSingleSignOnRequest(context.Background(), organizationId); err != nil {
					t.Fatal(err)
				}
			},
			Config: config.String(),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Pending"),
				resource.TestCheckResourceAttr(singleSignOnAddress, "client_id", "renewed-client"),
				differsFrom(singleSignOnAddress, "request.id", &requestId),
			),
		},
	)
}

func TestAccOrganizationSingleSignOn_ANewClientForTheSameIdentityProviderNeedsNoOwner(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithSignIn)
	tenant := activeSingleSignOnOf(t, client, organizationId)
	config := singleSignOnConfig{
		organizationId: organizationId, authority: tenant.Authority, clientId: "rotated-client",
		clientSecret: "EXAMPLE_SECRET_rotated", domains: tenant.Domains, breakGlassEmails: tenant.BreakGlassEmails,
	}

	testAccSingleSignOn(t, theSignInTenantStaysWithoutARequest(client, organizationId, tenant),
		resource.TestStep{
			Config: config.String(),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Pending"),
				resource.TestCheckResourceAttr(singleSignOnAddress, "request.needs_owner_confirmation", "false"),
			),
		},
	)
}

func TestAccOrganizationSingleSignOn_AnActiveTenantIsImportedAndStaysOnDestroy(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithSignIn)
	tenant := activeSingleSignOnOf(t, client, organizationId)
	config := singleSignOnConfig{
		organizationId: organizationId, authority: tenant.Authority, clientId: tenant.ClientId,
		clientSecret: "EXAMPLE_SECRET_not_sent", domains: tenant.Domains, breakGlassEmails: tenant.BreakGlassEmails,
		more: `

  lifecycle {
    ignore_changes = [client_secret]
  }`,
	}

	testAccSingleSignOn(t, theSignInTenantStaysWithoutARequest(client, organizationId, tenant),
		resource.TestStep{
			Config: config.String() + fmt.Sprintf(`
import {
  to = allquiet_organization_single_sign_on.test
  id = %q
}
`, organizationId),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Active"),
				resource.TestCheckResourceAttr(singleSignOnAddress, "active_tenant.id", tenant.Id),
				resource.TestCheckNoResourceAttr(singleSignOnAddress, "request.id"),
				resource.TestCheckNoResourceAttr(singleSignOnAddress, "client_secret"),
			),
		},
	)
}

func TestAccOrganizationSingleSignOn_AnotherIdentityProviderWhileARequestWaitsGivesANewTxtValue(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithoutSignIn)
	domain := madeUpDomain()
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "client",
		clientSecret: "EXAMPLE_SECRET_moved", domains: []string{domain}, breakGlassEmails: []string{"break-glass@" + domain},
	}
	moved := config
	moved.authority = madeUpAuthority()
	sameInAnotherSpelling := moved
	sameInAnotherSpelling.authority = strings.Replace(strings.TrimSuffix(moved.authority, "/"), "https://example.com", "https://Example.com", 1)
	var txtValue, movedTxtValue string
	txtRecord := tfjsonpath.New("dns_txt_records").AtMapKey(domain)

	testAccSingleSignOn(t, noSingleSignOnRequestWaits(client, organizationId),
		resource.TestStep{
			Config: config.String(),
			Check:  rememberAttribute(singleSignOnAddress, "dns_txt_records."+domain, &txtValue),
		},
		resource.TestStep{
			Config: moved.String(),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectUnknownValue(singleSignOnAddress, tfjsonpath.New("dns_txt_records")),
			}},
			Check: resource.ComposeAggregateTestCheckFunc(
				differsFrom(singleSignOnAddress, "dns_txt_records."+domain, &txtValue),
				rememberAttribute(singleSignOnAddress, "dns_txt_records."+domain, &movedTxtValue),
			),
		},
		resource.TestStep{Config: moved.String(), PlanOnly: true},
		resource.TestStep{
			Config: sameInAnotherSpelling.String(),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectKnownValue(singleSignOnAddress, txtRecord, knownvalue.NotNull()),
			}},
			Check: resource.TestCheckResourceAttrWith(singleSignOnAddress, "dns_txt_records."+domain, func(value string) error {
				if value != movedTxtValue {
					return fmt.Errorf("the same identity provider in another spelling must keep the TXT value")
				}
				return nil
			}),
		},
	)
}

func TestAccOrganizationSingleSignOn_ARefusedChangeLeavesNoRequestWaitingAndTheStateSaysSo(t *testing.T) {
	client, organizationId := testAccUseKeyOfOrganization(t, organizationWithoutSignIn)
	domain := madeUpDomain()
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "client",
		clientSecret: "EXAMPLE_SECRET_refused_change", domains: []string{domain}, breakGlassEmails: []string{"break-glass@" + domain},
	}
	refused := config
	refused.authority = "https://" + uuid.New().String() + ".invalid/"

	testAccSingleSignOn(t, noSingleSignOnRequestWaits(client, organizationId),
		resource.TestStep{
			Config: config.String(),
			Check:  resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Pending"),
		},
		resource.TestStep{
			Config:      refused.String(),
			ExpectError: regexp.MustCompile(`No single sign-on request is waiting now`),
		},
		resource.TestStep{
			PreConfig: func() {
				remote, err := client.ReadSingleSignOn(context.Background(), organizationId)
				if err != nil || remote.Request != nil {
					t.Fatalf("no request may wait after the refused change: %v", err)
				}
			},
			Config: config.String(),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(singleSignOnAddress, plancheck.ResourceActionCreate),
			}},
			Check: resource.TestCheckResourceAttr(singleSignOnAddress, "status", "Pending"),
		},
	)
}

func refusedSingleSignOn(t *testing.T, organizationVariable string, keyVariable string, expected string) {
	t.Helper()
	organizationId := testAccVariable(t, organizationVariable)
	t.Setenv("ALLQUIET_API_KEY", testAccVariable(t, keyVariable))
	domain := madeUpDomain()
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "client",
		clientSecret: "EXAMPLE_SECRET_refused", domains: []string{domain}, breakGlassEmails: []string{"break-glass@" + domain},
	}

	testAccSteps(t, resource.TestStep{Config: config.String(), ExpectError: regexp.MustCompile(expected)})
}

func TestAccOrganizationSingleSignOn_AKeyThatIsRestrictedToTeamsIsRefusedWithTheKeyThatIsNeeded(t *testing.T) {
	refusedSingleSignOn(t, organizationWithoutSignIn+"_ID", "ALLQUIET_TEST_TEAM_RESTRICTED_API_KEY", setupKeyRefusal)
}

func TestAccOrganizationSingleSignOn_APersonalAccessTokenIsRefusedAndNamed(t *testing.T) {
	refusedSingleSignOn(t, organizationWithoutSignIn+"_ID", "ALLQUIET_TEST_PERSONAL_ACCESS_TOKEN",
		`(?s)The\s+key\s+of\s+this\s+provider\s+is\s+a\s+personal\s+access\s+token.*All\s+Quiet\s+answered`)
}

func TestAccOrganizationSingleSignOn_TheKeyOfTheRootOrganizationIsRefusedForASubOrganization(t *testing.T) {
	refusedSingleSignOn(t, "ALLQUIET_TEST_SUB_ORGANIZATION_ID", "ALLQUIET_TEST_ROOT_OF_SUB_ORGANIZATION_API_KEY", setupKeyRefusal)
}

func TestAccOrganizationSingleSignOn_WhatAllQuietWouldStoreDifferentlyIsRefusedInThePlan(t *testing.T) {
	_, organizationId := testAccUseKeyOfOrganization(t, organizationWithoutSignIn)
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "client",
		clientSecret: "EXAMPLE_SECRET_refused", domains: []string{"Upper.Example.com"}, breakGlassEmails: []string{"break-glass@example.com"},
	}
	withoutOpenid := config
	withoutOpenid.domains = []string{"example.com"}

	testAccSteps(t,
		resource.TestStep{Config: config.String(), PlanOnly: true, ExpectError: regexp.MustCompile(`Not a domain`)},
		resource.TestStep{
			Config:      strings.Replace(withoutOpenid.String(), `"openid", `, "", 1),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`The scope openid is missing`),
		},
	)
}
