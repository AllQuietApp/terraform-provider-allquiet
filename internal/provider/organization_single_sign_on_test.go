package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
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
	client := testAccUseOwnerToken(t)
	organizationId := testAccOrganizationOfTheOwner(t, "ALLQUIET_TEST_ORGANIZATION_WITHOUT_SIGN_IN_ID")
	first, second := madeUpDomain(), madeUpDomain()
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "first-client",
		clientSecret: "EXAMPLE_SECRET_first", domains: []string{first}, breakGlassEmails: []string{"break-glass@" + first},
	}
	changed := config
	changed.clientId, changed.domains = "second-client", []string{first, second}
	var requestId string

	testAccSingleSignOn(t, noSingleSignOnRequestWaits(client, organizationId),
		resource.TestStep{
			Config: config.String(),
			Check: resource.ComposeAggregateTestCheckFunc(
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
			Check: resource.ComposeAggregateTestCheckFunc(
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
	client := testAccUseOwnerToken(t)
	organizationId := testAccOrganizationOfTheOwner(t, "ALLQUIET_TEST_ORGANIZATION_WITHOUT_SIGN_IN_ID")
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
	client := testAccUseOwnerToken(t)
	organizationId := testAccOrganizationOfTheOwner(t, "ALLQUIET_TEST_ORGANIZATION_WITH_SIGN_IN_ID")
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

func TestAccOrganizationSingleSignOn_AnActiveTenantIsImportedAndStaysOnDestroy(t *testing.T) {
	client := testAccUseOwnerToken(t)
	organizationId := testAccOrganizationOfTheOwner(t, "ALLQUIET_TEST_ORGANIZATION_WITH_SIGN_IN_ID")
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

func TestAccOrganizationSingleSignOn_AnOrganizationApiKeyIsRefusedWithTheCredentialThatIsNeeded(t *testing.T) {
	organizationId := testAccOrganizationOfTheOwner(t, "ALLQUIET_TEST_ORGANIZATION_WITHOUT_SIGN_IN_ID")
	key := os.Getenv("ALLQUIET_TEST_OWNER_ORGANIZATION_API_KEY")
	if key == "" {
		t.Skip("ALLQUIET_TEST_OWNER_ORGANIZATION_API_KEY is not set")
	}
	t.Setenv("ALLQUIET_API_KEY", key)
	domain := madeUpDomain()
	config := singleSignOnConfig{
		organizationId: organizationId, authority: madeUpAuthority(), clientId: "client",
		clientSecret: "EXAMPLE_SECRET_refused", domains: []string{domain}, breakGlassEmails: []string{"break-glass@" + domain},
	}

	testAccSteps(t, resource.TestStep{
		Config:      config.String(),
		ExpectError: regexp.MustCompile(`(?s)personal\s+access\s+token\s+of\s+a\s+user\s+who\s+is\s+Owner.*An\s+organization\s+API\s+key\s+is\s+refused`),
	})
}

func TestAccOrganizationSingleSignOn_WhatAllQuietWouldStoreDifferentlyIsRefusedInThePlan(t *testing.T) {
	testAccUseOwnerToken(t)
	organizationId := testAccOrganizationOfTheOwner(t, "ALLQUIET_TEST_ORGANIZATION_WITHOUT_SIGN_IN_ID")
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
