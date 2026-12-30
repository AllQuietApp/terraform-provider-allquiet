package provider

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func writeSvgImages(t *testing.T, names ...string) string {
	t.Helper()
	directory := t.TempDir()
	for _, name := range names {
		writeSvgImage(t, filepath.Join(directory, name), "#0066cc")
	}
	return directory
}

func writeSvgImage(t *testing.T, file, color string) {
	t.Helper()
	image := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32"><rect width="32" height="32" fill="%s"/></svg>`, color)
	if err := os.WriteFile(file, []byte(image), 0o600); err != nil {
		t.Fatal(err)
	}
}

func testAccStatusPageHosting(name, hosting string) string {
	return fmt.Sprintf(`
resource "allquiet_service" "test" {
  display_name = %[1]q
  public_title = %[1]q
}

resource "allquiet_status_page" "test" {
  display_name                = %[1]q
  public_title                = %[1]q
  history_in_days             = 30
  disable_public_subscription = false
  service_groups              = [{ services = [allquiet_service.test.id] }]
  %[2]s
}
`, name, hosting)
}

func TestAccStatusPage_Images(t *testing.T) {
	name := "Images " + uuid.New().String()
	directory := writeSvgImages(t, "logo.svg", "favicon.svg")
	slug := fmt.Sprintf("slug = %q", "images-"+uuid.New().String())
	withImages := testAccStatusPageHosting(name, fmt.Sprintf(`%s
  logo           = { source = "%[2]s/logo.svg" }
  logo_dark_mode = { source = "%[2]s/logo.svg" }
  favicon        = { source = "%[2]s/favicon.svg" }`, slug, directory))
	read := `
data "allquiet_status_page" "test" {
  id = allquiet_status_page.test.id
}
`

	testAccSteps(t,
		resource.TestStep{
			Config: withImages,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet(statusPageAddress, "logo.url"),
				resource.TestCheckResourceAttrSet(statusPageAddress, "logo_dark_mode.url"),
				resource.TestCheckResourceAttrSet(statusPageAddress, "favicon.url"),
				resource.TestCheckResourceAttrSet(statusPageAddress, "public_url"),
				resource.TestCheckResourceAttrPair(statusPageAddress, "organization_id", "allquiet_service.test", "organization_id"),
			),
		},
		resource.TestStep{
			Config: withImages + read,
			Check:  resource.TestCheckResourceAttrPair("data.allquiet_status_page.test", "logo.url", statusPageAddress, "logo.url"),
		},
		importStep(statusPageAddress, "logo", "logo_dark_mode", "favicon"),
		resource.TestStep{
			PreConfig:        func() { writeSvgImage(t, filepath.Join(directory, "logo.svg"), "#cc0000") },
			Config:           withImages,
			ConfigPlanChecks: planAction(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttrSet(statusPageAddress, "logo.url"),
		},
		resource.TestStep{Config: testAccStatusPageHosting(name, slug)},
		resource.TestStep{
			Config: testAccStatusPageHosting(name, slug) + read,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr("data.allquiet_status_page.test", "logo.url"),
				resource.TestCheckNoResourceAttr("data.allquiet_status_page.test", "logo_dark_mode.url"),
				resource.TestCheckNoResourceAttr("data.allquiet_status_page.test", "favicon.url"),
			),
		},
	)
}

func TestAccStatusPage_CustomHostListsItsDnsRecords(t *testing.T) {
	name := "Host " + uuid.New().String()
	host := "spt-" + uuid.New().String() + ".allquiet.com"
	config := testAccStatusPageHosting(name, fmt.Sprintf("custom_host_settings = { host = %q }", host))

	testAccSteps(t,
		resource.TestStep{
			Config: config,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(statusPageAddress, "public_url", "https://"+host),
				resource.TestCheckResourceAttr(statusPageAddress, "custom_host_settings.status", "Pending"),
				resource.TestCheckResourceAttrPair(statusPageAddress, "custom_host_settings.cname_target", statusPageAddress, hostRecords+"0.value"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"0.name", host),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"1.purpose", "OwnershipVerification"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"2.purpose", "SslValidation"),
			),
		},
		resource.TestStep{Config: config, ConfigPlanChecks: planAction(plancheck.ResourceActionNoop)},
	)
}

// Only the local stand-in for the certificate service issues a certificate without DNS records. It does for a host that
// starts with "active-".
func TestAccStatusPage_CustomHostVerificationWaitsUntilTheHostIsActive(t *testing.T) {
	if !strings.HasPrefix(os.Getenv("ALLQUIET_ENDPOINT"), "http://127.0.0.1:") {
		t.Skip("needs the local stand-in for the certificate service")
	}
	pause := customHostCheckPause
	customHostCheckPause = 4 * time.Second
	t.Cleanup(func() { customHostCheckPause = pause })

	name := "Verified " + uuid.New().String()
	config := func(description string) string {
		return testAccStatusPageHosting(name, fmt.Sprintf(`custom_host_settings = { host = "active-%s.example.com" }
  public_description   = %q`, name[len("Verified "):], description)) + verificationConfig("timeout_in_minutes = 1")
	}

	testAccSteps(t,
		resource.TestStep{
			Config: config("One"),
			Check:  resource.TestCheckResourceAttrPair(verificationAddress, "id", statusPageAddress, "id"),
		},
		resource.TestStep{
			Config:           config("One"),
			ConfigPlanChecks: planAction(plancheck.ResourceActionNoop),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(statusPageAddress, "custom_host_settings.status", "Active"),
				resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"#", "3"),
			),
		},
		resource.TestStep{
			Config:           config("Two"),
			ConfigPlanChecks: planAction(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(statusPageAddress, hostRecords+"2.purpose", "SslValidation"),
		},
		importStep(verificationAddress, "timeout_in_minutes"),
	)
}

func TestAccUpgrade_AStatusPageOfTheReleasedProviderPlansNoChange(t *testing.T) {
	released := releasedProvider(t)
	hosting := map[string]string{
		"slug": fmt.Sprintf("slug = %q", "upgrade-"+uuid.New().String()),
		"host": fmt.Sprintf(`custom_host_settings = { host = "spt-%s.allquiet.com" }`, uuid.New().String()),
	}
	for kind, settings := range hosting {
		t.Run(kind, func(t *testing.T) {
			name := "Upgrade " + uuid.New().String()
			unchanged := testAccStatusPageHosting(name, settings)
			resource.Test(t, resource.TestCase{
				PreCheck: func() { testAccPreCheck(t) },
				Steps: []resource.TestStep{
					{ExternalProviders: released, Config: unchanged},
					{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Config: unchanged, ConfigPlanChecks: plansNoChange},
					{
						ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
						Config:                   testAccStatusPageHosting(name, settings+"\n  public_description = \"Changed\""),
						ConfigPlanChecks:         planAction(plancheck.ResourceActionUpdate),
						Check:                    resource.TestCheckResourceAttrSet(statusPageAddress, "public_url"),
					},
				},
			})
		})
	}
}
