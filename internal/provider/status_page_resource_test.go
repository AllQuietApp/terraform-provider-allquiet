// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccStatusPageResource(t *testing.T) {
	var slug = "public-status-page-test" + uuid.New().String()
	var host = "spt-" + uuid.New().String() + ".allquiet.com"
	var host2 = "spt-" + uuid.New().String() + ".allquiet.com"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccStatusPageResourceConfig("Status Page One", slug, host),
				Check: func() resource.TestCheckFunc {
					checks := []resource.TestCheckFunc{
						resource.TestCheckResourceAttr("allquiet_status_page.test", "display_name", "Status Page One"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "public_title", "Status Page One"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "public_description", "Payment APIs and integrations"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "history_in_days", "30"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "disable_public_subscription", "false"),
						// Color attributes
						resource.TestCheckResourceAttr("allquiet_status_page.test", "banner_background_color", "#000000"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "banner_background_color_dark_mode", "#447788"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "banner_text_color", "#ffffff"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "banner_text_color_dark_mode", "#ffffff"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "body_background_color", "#ffffff"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "body_background_color_dark_mode", "#000000"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "secondary_background_color", "#e0e0e0"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "secondary_background_color_dark_mode", "#222222"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "primary_text_color", "#111111"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "primary_text_color_dark_mode", "#f5f5f5"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "secondary_text_color", "#333333"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "secondary_text_color_dark_mode", "#cccccc"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "button_background_color", "#0066cc"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "button_background_color_dark_mode", "#3399ff"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "button_text_color", "#ffffff"),
						resource.TestCheckResourceAttr("allquiet_status_page.test", "button_text_color_dark_mode", "#ffffff"),
					}

					if IsAccTestAgainstProduction() {
						checks = append(checks,

							resource.TestCheckResourceAttr("allquiet_status_page.test_custom_host_settings", "custom_host_settings.host", host),
							resource.TestCheckResourceAttr("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.success", "true"),
							resource.TestCheckResourceAttrSet("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.result.hostname"),
							resource.TestCheckResourceAttrSet("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.result.id"),
							resource.TestCheckResourceAttrSet("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.result.ownership_verification.name"),
							resource.TestCheckResourceAttrSet("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.result.ownership_verification.type"),
							resource.TestCheckResourceAttrSet("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.result.ownership_verification.value"),
							resource.TestCheckResourceAttrSet("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.result.ssl.id"),
							resource.TestCheckResourceAttrSet("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.result.ssl.method"),
							resource.TestCheckResourceAttrSet("allquiet_status_page.test_custom_host_settings", "custom_host_settings.cloudflare_create_custom_hostname_response.result.ssl.status"),
						)
					}

					return resource.ComposeAggregateTestCheckFunc(checks...)
				}(),
			},
			// ImportState testing
			{
				ResourceName:      "allquiet_status_page.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "allquiet_status_page.test_custom_host_settings",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Update and Read testing
			{
				Config: testAccStatusPageResourceConfig("Status Page Two", slug, host2),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_status_page.test", "display_name", "Status Page Two"),
					resource.TestCheckResourceAttr("allquiet_status_page.test", "public_title", "Status Page Two"),
					resource.TestCheckResourceAttr("allquiet_status_page.test", "public_description", "Payment APIs and integrations"),
					resource.TestCheckResourceAttr("allquiet_status_page.test", "history_in_days", "30"),
					resource.TestCheckResourceAttr("allquiet_status_page.test", "disable_public_subscription", "false"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_custom_host_settings", "custom_host_settings.host", host2),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func TestAccStatusPageResourceWithGroups(t *testing.T) {
	var slug = "public-status-page-test" + uuid.New().String()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccStatusPageResourceWithGroupsConfig("Status Page One", slug),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "display_name", "Status Page One"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "public_title", "Status Page One"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "public_description", "Payment APIs and integrations"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "history_in_days", "30"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "disable_public_subscription", "false"),
					// Color attributes
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "banner_background_color", "#000000"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "banner_background_color_dark_mode", "#447788"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "banner_text_color", "#ffffff"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "banner_text_color_dark_mode", "#ffffff"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "body_background_color", "#ffffff"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "body_background_color_dark_mode", "#000000"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "secondary_background_color", "#e0e0e0"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "secondary_background_color_dark_mode", "#222222"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "primary_text_color", "#111111"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "primary_text_color_dark_mode", "#f5f5f5"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "secondary_text_color", "#333333"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "secondary_text_color_dark_mode", "#cccccc"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "button_background_color", "#0066cc"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "button_background_color_dark_mode", "#3399ff"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "button_text_color", "#ffffff"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "button_text_color_dark_mode", "#ffffff"),
				),
			},
			// ImportState testing
			{
				ResourceName:      "allquiet_status_page.test_with_groups",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Update and Read testing
			{
				Config: testAccStatusPageResourceWithGroupsConfig("Status Page Two", slug),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "display_name", "Status Page Two"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "public_title", "Status Page Two"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "public_description", "Payment APIs and integrations"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "history_in_days", "30"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_with_groups", "disable_public_subscription", "false"),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func TestAccStatusPageResourceExample(t *testing.T) {
	var config = testAccStatusPageResourceExample(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_status_page.public_status_page", "display_name", "Public Status Page"),
				),
			},
			// ImportState testing
			{
				ResourceName:            "allquiet_status_page.public_status_page",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"logo", "logo_dark_mode", "favicon"},
			},
			// Update and Read testing
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_status_page.public_status_page", "display_name", "Public Status Page"),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func testAccStatusPageResourceConfig(display_name string, slug string, host string) string {
	return fmt.Sprintf(`
resource "allquiet_status_page" "test" {
  display_name = %[1]q
  public_title = %[1]q
  public_description = "Payment APIs and integrations"  
  history_in_days = 30
  disable_public_subscription = false
  banner_background_color = "#000000"
  banner_background_color_dark_mode = "#447788"
  banner_text_color = "#ffffff"
  banner_text_color_dark_mode = "#ffffff"
  body_background_color = "#ffffff"
  body_background_color_dark_mode = "#000000"
  secondary_background_color = "#e0e0e0"
  secondary_background_color_dark_mode = "#222222"
  primary_text_color = "#111111"
  primary_text_color_dark_mode = "#f5f5f5"
  secondary_text_color = "#333333"
  secondary_text_color_dark_mode = "#cccccc"
  button_background_color = "#0066cc"
  button_background_color_dark_mode = "#3399ff"
  button_text_color = "#ffffff"
  button_text_color_dark_mode = "#ffffff"
  slug = %[2]q
}
resource "allquiet_status_page" "test_custom_host_settings" {
  display_name = %[1]q
  public_title = %[1]q
  public_description = "Payment APIs and integrations"  
  history_in_days = 30
  disable_public_subscription = false
  banner_background_color = "#000000"
  banner_background_color_dark_mode = "#447788"
  banner_text_color = "#ffffff"
  banner_text_color_dark_mode = "#ffffff"
  body_background_color = "#ffffff"
  body_background_color_dark_mode = "#000000"
  secondary_background_color = "#e0e0e0"
  secondary_background_color_dark_mode = "#222222"
  primary_text_color = "#111111"
  primary_text_color_dark_mode = "#f5f5f5"
  secondary_text_color = "#333333"
  secondary_text_color_dark_mode = "#cccccc"
  button_background_color = "#0066cc"
  button_background_color_dark_mode = "#3399ff"
  button_text_color = "#ffffff"
  button_text_color_dark_mode = "#ffffff"
  custom_host_settings = {
    host = %[3]q
  }
}
	`, display_name, slug, host)
}

func testAccStatusPageResourceWithGroupsConfig(display_name string, slug string) string {
	return fmt.Sprintf(`
resource "allquiet_service" "test_service_1" {
  display_name = "Payment API 1"
  public_title = "Payment API 1"
}
resource "allquiet_service" "test_service_2" {
  display_name = "Payment API 2"
  public_title = "Payment API 2"
}
resource "allquiet_service" "test_service_3" {
  display_name = "AI API"
  public_title = "AI API"
}
resource "allquiet_status_page" "test_with_groups" {
  display_name = %[1]q
  public_title = %[1]q
  public_description = "Payment APIs and integrations"  
  history_in_days = 30
  disable_public_subscription = false
  banner_background_color = "#000000"
  banner_background_color_dark_mode = "#447788"
  banner_text_color = "#ffffff"
  banner_text_color_dark_mode = "#ffffff"
  body_background_color = "#ffffff"
  body_background_color_dark_mode = "#000000"
  secondary_background_color = "#e0e0e0"
  secondary_background_color_dark_mode = "#222222"
  primary_text_color = "#111111"
  primary_text_color_dark_mode = "#f5f5f5"
  secondary_text_color = "#333333"
  secondary_text_color_dark_mode = "#cccccc"
  button_background_color = "#0066cc"
  button_background_color_dark_mode = "#3399ff"
  button_text_color = "#ffffff"
  button_text_color_dark_mode = "#ffffff"
  slug = %[2]q
  service_groups = [
    {
      public_display_name = "Payment APIs"
	  public_description = "Payment APIs and integrations"
      services = [
        allquiet_service.test_service_1.id,
        allquiet_service.test_service_2.id,
      ]
    },
	{
		public_display_name = "Chat Bot"
		public_description = "AI APIs and integrations"
		services = [
			allquiet_service.test_service_3.id,
		]
	}
  ]
}
	`, display_name, slug)
}

func TestAccStatusPageResourcePrivacySettings(t *testing.T) {
	var slug = "privacy-status-page-test" + uuid.New().String()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccStatusPageResourcePrivacySettingsConfig("Privacy Status Page", slug),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_status_page.test_privacy", "display_name", "Privacy Status Page"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_privacy", "public_display_live_state_only", "true"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_privacy", "public_hide_incident_details", "true"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_privacy", "public_hide_maintenances", "true"),
				),
			},
			{
				ResourceName:      "allquiet_status_page.test_privacy",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccStatusPageResourcePrivacySettingsConfig("Privacy Status Page Updated", slug),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_status_page.test_privacy", "display_name", "Privacy Status Page Updated"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_privacy", "public_display_live_state_only", "false"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_privacy", "public_hide_incident_details", "false"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_privacy", "public_hide_maintenances", "false"),
				),
			},
		},
	})
}

func TestAccStatusPageResourceWithoutGroupTitle(t *testing.T) {
	slug := "ungrouped-status-page-test" + uuid.New().String()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccStatusPageResourceWithoutGroupTitleConfig("Ungrouped Status Page", slug),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("allquiet_status_page.test_ungrouped", "display_name", "Ungrouped Status Page"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_ungrouped", "service_groups.#", "2"),
					resource.TestCheckResourceAttr("allquiet_status_page.test_ungrouped", "service_groups.0.public_display_name", ""),
					resource.TestCheckResourceAttr("allquiet_status_page.test_ungrouped", "service_groups.1.public_display_name", ""),
				),
			},
			{
				ResourceName:      "allquiet_status_page.test_ungrouped",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccStatusPageResourceWithoutGroupTitleConfig(displayName string, slug string) string {
	return fmt.Sprintf(`
resource "allquiet_service" "ungrouped_service_1" {
  display_name = "Ungrouped Service 1"
  public_title = "Ungrouped Service 1"
}

resource "allquiet_service" "ungrouped_service_2" {
  display_name = "Ungrouped Service 2"
  public_title = "Ungrouped Service 2"
}

resource "allquiet_status_page" "test_ungrouped" {
  display_name                = %[1]q
  public_title                = %[1]q
  history_in_days             = 30
  disable_public_subscription = false
  slug                        = %[2]q
  service_groups = [
    {
      services = [allquiet_service.ungrouped_service_1.id]
    },
    {
      services = [allquiet_service.ungrouped_service_2.id]
    },
  ]
}
`, displayName, slug)
}

func testAccStatusPageResourcePrivacySettingsConfig(displayName string, slug string) string {
	return fmt.Sprintf(`
resource "allquiet_service" "privacy_test_service" {
  display_name = "Privacy Test Service"
  public_title = "Privacy Test Service"
}

resource "allquiet_status_page" "test_privacy" {
  slug                            = %[2]q
  display_name                    = %[1]q
  public_title                    = %[1]q
  history_in_days                 = 30
  disable_public_subscription     = false
  public_display_live_state_only  = %[3]t
  public_hide_incident_details    = %[3]t
  public_hide_maintenances        = %[3]t
  service_groups = [
    {
      public_display_name = "Services"
      services = [allquiet_service.privacy_test_service.id]
    }
  ]
}
`, displayName, slug, displayName == "Privacy Status Page")
}

func testAccStatusPageResourceExample(t *testing.T) string {
	absPath, _ := filepath.Abs("../../examples/resources/allquiet_status_page/resource.tf")

	dat, err := os.ReadFile(absPath)
	if err != nil {
		panic(err)
	}

	var result = RandomizeExample(string(dat))
	result = strings.Replace(result, "public-status-page-test", "public-status-page-test"+uuid.New().String(), -1)
	result = strings.Replace(result, "private-status-page-test", "private-status-page-test"+uuid.New().String(), -1)
	result = strings.Replace(result, "privacy-status-page-test", "privacy-status-page-test"+uuid.New().String(), -1)
	result = strings.Replace(result, "ungrouped-status-page-test", "ungrouped-status-page-test"+uuid.New().String(), -1)
	result = strings.Replace(result, "status-page-test-resource.allquiet.com", "status-page-test-resource-"+uuid.New().String()+".allquiet.com", -1)
	return strings.ReplaceAll(result, "${path.module}", writeSvgImages(t, "logo.svg", "logo-dark-mode.svg", "favicon.svg"))
}
