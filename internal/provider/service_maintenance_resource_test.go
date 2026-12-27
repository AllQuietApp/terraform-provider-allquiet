package provider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const serviceMaintenanceAddress = "allquiet_service_maintenance.test"

func testAccCheckServiceMaintenanceDestroyed(state *terraform.State) error {
	for _, resourceState := range state.RootModule().Resources {
		if resourceState.Type != "allquiet_service_maintenance" {
			continue
		}
		_, err := testAccClient(os.Getenv("ALLQUIET_API_KEY"), testAccEndpoint()).GetServiceMaintenance(context.Background(), resourceState.Primary.ID)
		if err == nil {
			return fmt.Errorf("the service maintenance %s still exists after the destroy", resourceState.Primary.ID)
		}
		if !errors.Is(err, errNotFound) {
			return err
		}
	}
	return nil
}

func TestAccServiceMaintenanceResource(t *testing.T) {
	var createdId string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckServiceMaintenanceDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceMaintenanceConfig(`
  display_name = "Database upgrade"
  service_ids  = [allquiet_service.one.id]
  start        = "2035-01-13T22:00:00Z"
  end          = "2035-01-14T02:00:00Z"
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrWith(serviceMaintenanceAddress, "id", func(id string) error {
						createdId = id
						return nil
					}),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "display_name", "Database upgrade"),
					resource.TestCheckResourceAttrPair(serviceMaintenanceAddress, "service_ids.0", "allquiet_service.one", "id"),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "start", "2035-01-13T22:00:00Z"),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "end", "2035-01-14T02:00:00Z"),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "time_zone_id", "UTC"),
					resource.TestCheckNoResourceAttr(serviceMaintenanceAddress, "public_description"),
				),
			},
			{ResourceName: serviceMaintenanceAddress, ImportState: true, ImportStateVerify: true},
			{
				Config: testAccServiceMaintenanceConfig(`
  display_name       = "Database upgrade, second attempt"
  public_description = "Payments can be delayed."
  service_ids        = [allquiet_service.two.id, allquiet_service.one.id]
  start              = "2035-02-13T22:00:00Z"
  end                = "2035-02-14T02:00:00Z"
  time_zone_id       = "Europe/Berlin"
`),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(serviceMaintenanceAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrWith(serviceMaintenanceAddress, "id", func(id string) error {
						if id != createdId {
							return fmt.Errorf("the update replaced the maintenance: id %s, created as %s", id, createdId)
						}
						return nil
					}),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "display_name", "Database upgrade, second attempt"),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "public_description", "Payments can be delayed."),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "service_ids.#", "2"),
					resource.TestCheckResourceAttrPair(serviceMaintenanceAddress, "service_ids.0", "allquiet_service.two", "id"),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "start", "2035-02-13T22:00:00Z"),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "time_zone_id", "Europe/Berlin"),
				),
			},
			{ResourceName: serviceMaintenanceAddress, ImportState: true, ImportStateVerify: true},
			{
				Config: testAccServiceMaintenanceConfig(`
  display_name = "Unscheduled"
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(serviceMaintenanceAddress, "public_description"),
					resource.TestCheckNoResourceAttr(serviceMaintenanceAddress, "service_ids"),
					resource.TestCheckNoResourceAttr(serviceMaintenanceAddress, "start"),
					resource.TestCheckNoResourceAttr(serviceMaintenanceAddress, "end"),
					resource.TestCheckResourceAttr(serviceMaintenanceAddress, "time_zone_id", "Europe/Berlin"),
				),
			},
		},
	})
}

func TestAccServiceMaintenanceResource_ShowsTheReasonOfARefusal(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceMaintenanceConfig(`
  display_name = "Ends before it starts"
  start        = "2035-01-14T02:00:00Z"
  end          = "2035-01-13T22:00:00Z"
`),
				ExpectError: regexp.MustCompile(`Start must be before end`),
			},
			{
				Config: testAccServiceMaintenanceConfig(`
  display_name = "Local time without a zone"
  start        = "2035-01-14 02:00"
`),
				ExpectError: regexp.MustCompile(`Not a valid date`),
			},
			{
				Config: testAccServiceMaintenanceConfig(`
  display_name = "Fractions of a second"
  start        = "2035-01-13T22:00:00.000Z"
  end          = "2035-01-14T02:00:00Z"
`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`without\s+fractions\s+of\s+a\s+second`),
			},
			{Config: testAccServiceMaintenanceConfig(`display_name = "Valid"`)},
		},
	})
}

func TestAccServiceMaintenanceResourceExample(t *testing.T) {
	const address = "allquiet_service_maintenance.database_upgrade"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccServiceMaintenanceExample(t),
				Check:  resource.TestCheckResourceAttr(address, "display_name", "Database upgrade"),
			},
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
		},
	})
}

func testAccServiceMaintenanceExample(t *testing.T) string {
	content, err := os.ReadFile(filepath.Join("..", "..", "examples", "resources", "allquiet_service_maintenance", "resource.tf"))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func testAccServiceMaintenanceConfig(attributes string) string {
	return fmt.Sprintf(`
resource "allquiet_service" "one" {
  display_name = "Service one"
  public_title = "Service one"
}

resource "allquiet_service" "two" {
  display_name = "Service two"
  public_title = "Service two"
}

resource "allquiet_service_maintenance" "test" {
  %s
}
`, attributes)
}

func TestAccServiceMaintenanceResource_IsPlannedAgainAfterItWasDeletedElsewhere(t *testing.T) {
	config := testAccServiceMaintenanceConfig(`display_name = "Deleted in the web app"`)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: func(state *terraform.State) error {
					id := state.RootModule().Resources[serviceMaintenanceAddress].Primary.ID
					return testAccClient(os.Getenv("ALLQUIET_API_KEY"), testAccEndpoint()).DeleteServiceMaintenance(context.Background(), id)
				},
				ExpectNonEmptyPlan: true,
			},
			{Config: config},
		},
	})
}
