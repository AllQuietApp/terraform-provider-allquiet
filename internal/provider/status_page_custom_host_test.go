package provider

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

const (
	verificationAddress = "allquiet_status_page_custom_host_verification.test"
	hostRecords         = "custom_host_settings.dns_records."
)

func customHost(host string) string {
	return fmt.Sprintf("custom_host_settings = { host = %q }", host)
}

func verificationConfig(more string) string {
	return fmt.Sprintf(`
resource "allquiet_status_page_custom_host_verification" "test" {
  status_page_id = allquiet_status_page.test.id
  host           = allquiet_status_page.test.custom_host_settings.host
  %s
}
`, more)
}

func TestStatusPageCustomHost_ListsEveryRecordAfterTheFirstApply(t *testing.T) {
	fake := &fakeStatusPageAPI{}
	startFakeStatusPageAPI(t, fake)

	fakeSteps(t,
		resource.TestStep{
			Config: fakeStatusPageConfig(customHost("status.example.com")),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(statusPageAddress, "custom_host_settings.status", "Pending"),
				resource.TestCheckResourceAttr(statusPageAddress, "custom_host_settings.cname_target", "pages.example.com"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"#", "3"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"0.type", "CNAME"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"2.purpose", "SslValidation"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"2.name", "_acme.status.example.com"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"2.value", "certificate"),
				fake.expectRequests("POST /custom-host/verify", 1),
			),
		},
		resource.TestStep{
			Config: fakeStatusPageConfig(customHost("status2.example.com")),
			Check:  resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"2.name", "_acme.status2.example.com"),
		},
	)
}

func TestStatusPageCustomHost_KeepsTheRecordsThatAllQuietNoLongerListsOnceTheHostIsActive(t *testing.T) {
	fake := &fakeStatusPageAPI{activeAfter: 3}
	startFakeStatusPageAPI(t, fake)
	config := fakeStatusPageConfig(customHost("status.example.com")) + verificationConfig("")
	records := `
output "certificate" {
  value = [for record in allquiet_status_page.test.custom_host_settings.dns_records : record.name if record.purpose == "SslValidation"][0]
}`

	fakeSteps(t,
		resource.TestStep{
			Config: config + records,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckOutput("certificate", "_acme.status.example.com"),
				resource.TestCheckResourceAttr(verificationAddress, "id", fakeStatusPageId),
				fake.expectRequests("POST /custom-host/verify", 3),
			),
		},
		resource.TestStep{
			Config:           config + records,
			ConfigPlanChecks: planAction(plancheck.ResourceActionNoop),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(statusPageAddress, "custom_host_settings.status", "Active"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"#", "3"),
			),
		},
		resource.TestStep{
			Config:           fakeStatusPageConfig(customHost("status.example.com")+"\n  public_description = \"Changed\"") + verificationConfig("") + records,
			ConfigPlanChecks: planAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckOutput("certificate", "_acme.status.example.com"),
				fake.expectRequests("POST /custom-host/verify", 3),
			),
		},
	)
}

func TestStatusPageCustomHost_TheExamplePublishesEveryValueOfTheCertificate(t *testing.T) {
	fake := &fakeStatusPageAPI{moreCertificateValues: []string{"second"}}
	startFakeStatusPageAPI(t, fake)
	example, err := os.ReadFile("../../examples/resources/allquiet_status_page_custom_host_verification/resource.tf")
	if err != nil {
		t.Fatal(err)
	}
	locals := regexp.MustCompile(`(?s)\nlocals \{\n.*?\n\}\n`).FindString(string(example))

	fakeSteps(t, resource.TestStep{
		Config: fakeStatusPageConfig(customHost("status.example.com")) + strings.ReplaceAll(locals, "allquiet_status_page.public.", "allquiet_status_page.test.") + `
output "certificate" {
  value = join(",", local.certificate[*].value)
}`,
		Check: resource.TestCheckOutput("certificate", "certificate,second"),
	})
}

func TestStatusPageCustomHost_AnOlderAPIThatListsNoRecordsIsNotAskedToVerify(t *testing.T) {
	fake := &fakeStatusPageAPI{older: true}
	startFakeStatusPageAPI(t, fake)

	fakeSteps(t, resource.TestStep{
		Config: fakeStatusPageConfig(customHost("status.example.com")),
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckNoResourceAttr(statusPageAddress, "custom_host_settings.status"),
			resource.TestCheckNoResourceAttr(statusPageAddress, "organization_id"),
			fake.expectRequests("POST /custom-host/verify", 0),
		),
	})
}

func TestCustomHostVerification_NamesTheRecordsWhenTheHostDoesNotBecomeActiveInTime(t *testing.T) {
	fake := &fakeStatusPageAPI{}
	startFakeStatusPageAPI(t, fake)
	shorten(t)

	fakeSteps(t, resource.TestStep{
		Config:      fakeStatusPageConfig(customHost("status.example.com")) + verificationConfig(""),
		ExpectError: regexp.MustCompile(`(?s)is still Pending.*CNAME.*status\.example\.com.*TXT.*_acme\.status\.example\.com`),
	})
}

func TestCustomHostVerification_WaitsAgainForAnotherHostAndWhenTheHostIsNoLongerActive(t *testing.T) {
	fake := &fakeStatusPageAPI{activeAfter: 1}
	startFakeStatusPageAPI(t, fake)
	expect := func(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
		return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(verificationAddress, action)}}
	}
	config := fakeStatusPageConfig(customHost("status.example.com")) + verificationConfig("")

	fakeSteps(t,
		resource.TestStep{Config: config},
		resource.TestStep{
			PreConfig: fake.change(func(page map[string]any) {
				page["customHostSettings"].(map[string]any)["status"] = "Pending"
			}),
			Config:           config,
			ConfigPlanChecks: expect(plancheck.ResourceActionCreate),
		},
		resource.TestStep{
			Config:           fakeStatusPageConfig(customHost("status2.example.com")) + verificationConfig(""),
			ConfigPlanChecks: expect(plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttr(verificationAddress, "host", "status2.example.com"),
		},
		resource.TestStep{
			Config:           fakeStatusPageConfig(customHost("status2.example.com")) + verificationConfig("timeout_in_minutes = 5"),
			ConfigPlanChecks: expect(plancheck.ResourceActionUpdate),
		},
		resource.TestStep{ResourceName: verificationAddress, ImportState: true, ImportStateId: fakeStatusPageId, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"timeout_in_minutes"}},
	)
}

func TestCustomHostVerification_RefusesAHostThatTheStatusPageDoesNotUse(t *testing.T) {
	fake := &fakeStatusPageAPI{activeAfter: 1}
	startFakeStatusPageAPI(t, fake)

	fakeSteps(t, resource.TestStep{
		Config: fakeStatusPageConfig(customHost("status.example.com")) + `
resource "allquiet_status_page_custom_host_verification" "test" {
  status_page_id = allquiet_status_page.test.id
  host           = "other.example.com"
}`,
		ExpectError: regexp.MustCompile("status.example.com"),
	})
}

func TestCustomHostVerification_AnImportedIdStaysOnePartOfTheRequestPath(t *testing.T) {
	fake := &fakeStatusPageAPI{activeAfter: 1}
	startFakeStatusPageAPI(t, fake)
	config := fakeStatusPageConfig(customHost("status.example.com")) + verificationConfig("")

	fakeSteps(t,
		resource.TestStep{Config: config},
		resource.TestStep{
			Config:        config,
			ResourceName:  verificationAddress,
			ImportState:   true,
			ImportStateId: fakeStatusPageId + "?part=2",
			ExpectError:   regexp.MustCompile("Unable to read the status page"),
		},
	)
}

func shorten(t *testing.T) {
	t.Helper()
	unit := verificationTimeoutUnit
	verificationTimeoutUnit = time.Millisecond
	t.Cleanup(func() { verificationTimeoutUnit = unit })
}
