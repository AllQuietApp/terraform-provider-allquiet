package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func testAccUserOnCallRemindersEmail() string {
	return "acceptance-tests+reminders+" + uuid.New().String() + "@allquiet.app"
}

func testAccUserOnCallRemindersConfig(displayName string, email string, reminders string, others string) string {
	return `
resource "allquiet_user" "test" {
  display_name = "` + displayName + `"
  email        = "` + email + `"
` + reminders + `
}
` + others
}

const testAccUserOnCallRemindersLookup = `
data "allquiet_user" "by_email" {
  email      = allquiet_user.test.email
  depends_on = [allquiet_user.test]
}
`

func checkUserOnCallReminders(address string, mail string, push string) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(address, "on_call_reminder", mail),
		resource.TestCheckResourceAttr(address, "on_call_reminder_push", push),
	)
}

// What All Quiet stores, read without the provider.
func checkStoredUserOnCallReminders(address string, mail bool, push bool) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		user, found := state.RootModule().Resources[address]
		if !found {
			return fmt.Errorf("%s is not in the state", address)
		}
		stored, err := testAccClient(os.Getenv("ALLQUIET_API_KEY"), testAccEndpoint()).GetUserResource(context.Background(), user.Primary.ID)
		if err != nil {
			return err
		}
		if stored.NotificationSettings == nil {
			return fmt.Errorf("All Quiet does not show the reminders of the user")
		}
		if stored.NotificationSettings.OnCallReminder != mail || stored.NotificationSettings.OnCallReminderPush != push {
			return fmt.Errorf("expected the stored reminders %t and %t, got %t and %t", mail, push, stored.NotificationSettings.OnCallReminder, stored.NotificationSettings.OnCallReminderPush)
		}
		return nil
	}
}

// Stands for a choice made in the app: writes the reminders of a user without the provider.
func storeUserOnCallReminders(t *testing.T, email string, mail bool, push bool) {
	t.Helper()
	client := testAccClient(os.Getenv("ALLQUIET_API_KEY"), testAccEndpoint())
	found, err := client.get(context.Background(), "/user/search?email="+url.QueryEscape(email))
	if err != nil {
		t.Fatal(err)
	}
	defer found.Body.Close()
	var user userResponse
	if found.StatusCode != http.StatusOK {
		t.Fatalf("looking up the user answered %d", found.StatusCode)
	}
	if err := json.NewDecoder(found.Body).Decode(&user); err != nil {
		t.Fatal(err)
	}

	written, err := client.put(context.Background(), "/user/"+url.PathEscape(user.Id), userCreateRequest{
		DisplayName:          user.DisplayName,
		Email:                user.Email,
		TimeZoneId:           user.TimeZoneId,
		NotificationSettings: &userOnCallRemindersRequest{OnCallReminder: &mail, OnCallReminderPush: &push},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer written.Body.Close()
	if written.StatusCode != http.StatusOK {
		t.Fatalf("writing the reminders answered %d", written.StatusCode)
	}
}

func TestAccUser_OnCallReminders(t *testing.T) {
	address := "allquiet_user.test"
	email := testAccUserOnCallRemindersEmail()
	off := "  on_call_reminder      = false\n  on_call_reminder_push = false"

	testAccSteps(t,
		resource.TestStep{
			Config: testAccUserOnCallRemindersConfig("Reminded", email, "  on_call_reminder      = false\n  on_call_reminder_push = true", testAccUserOnCallRemindersLookup),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkUserOnCallReminders(address, "false", "true"),
				checkUserOnCallReminders("data.allquiet_user.by_email", "false", "true"),
				checkStoredUserOnCallReminders(address, false, true),
			),
		},
		resource.TestStep{
			Config:           testAccUserOnCallRemindersConfig("Reminded", email, "  on_call_reminder      = false\n  on_call_reminder_push = true", testAccUserOnCallRemindersLookup),
			ConfigPlanChecks: plansNoChange,
		},
		importStep(address),
		resource.TestStep{
			Config: testAccUserOnCallRemindersConfig("Reminded", email, "  on_call_reminder      = true\n  on_call_reminder_push = false", ""),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkUserOnCallReminders(address, "true", "false"),
				checkStoredUserOnCallReminders(address, true, false),
			),
		},
		resource.TestStep{
			Config: testAccUserOnCallRemindersConfig("Reminded", email, off, ""),
			Check:  checkStoredUserOnCallReminders(address, false, false),
		},
		resource.TestStep{
			Config:           testAccUserOnCallRemindersConfig("Reminded", email, "", ""),
			ConfigPlanChecks: plansNoChange,
			Check:            checkUserOnCallReminders(address, "false", "false"),
		},
		resource.TestStep{
			Config: testAccUserOnCallRemindersConfig("Reminded and renamed", email, "", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectKnownValue(address, tfjsonpath.New("on_call_reminder"), knownvalue.Bool(false)),
				plancheck.ExpectKnownValue(address, tfjsonpath.New("on_call_reminder_push"), knownvalue.Bool(false)),
			}},
			Check: resource.ComposeAggregateTestCheckFunc(
				checkUserOnCallReminders(address, "false", "false"),
				checkStoredUserOnCallReminders(address, false, false),
			),
		},
		resource.TestStep{
			Config: testAccUserOnCallRemindersConfig("Reminded and renamed", email, "  on_call_reminder_push = true", ""),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkUserOnCallReminders(address, "false", "true"),
				checkStoredUserOnCallReminders(address, false, true),
			),
		},
	)
}

func TestAccUser_WithoutOnCallReminders(t *testing.T) {
	address := "allquiet_user.test"
	email := testAccUserOnCallRemindersEmail()

	testAccSteps(t,
		resource.TestStep{
			Config: testAccUserOnCallRemindersConfig("Not configured", email, "", testAccUserOnCallRemindersLookup),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkUserOnCallReminders(address, "true", "true"),
				checkUserOnCallReminders("data.allquiet_user.by_email", "true", "true"),
				checkStoredUserOnCallReminders(address, true, true),
			),
		},
		resource.TestStep{
			Config:           testAccUserOnCallRemindersConfig("Not configured", email, "", testAccUserOnCallRemindersLookup),
			ConfigPlanChecks: plansNoChange,
		},
		importStep(address),
	)
}

func TestAccUser_AnOnCallReminderChosenInTheAppIsKeptWhileTheConfigurationLeavesItOut(t *testing.T) {
	address := "allquiet_user.test"
	email := testAccUserOnCallRemindersEmail()

	testAccSteps(t,
		resource.TestStep{
			Config: testAccUserOnCallRemindersConfig("Chooses in the app", email, "", ""),
			Check:  checkUserOnCallReminders(address, "true", "true"),
		},
		resource.TestStep{
			PreConfig:        func() { storeUserOnCallReminders(t, email, false, false) },
			Config:           testAccUserOnCallRemindersConfig("Chooses in the app", email, "", ""),
			ConfigPlanChecks: plansNoChange,
			Check:            checkUserOnCallReminders(address, "false", "false"),
		},
		resource.TestStep{
			PreConfig: func() { storeUserOnCallReminders(t, email, false, true) },
			Config:    testAccUserOnCallRemindersConfig("Chooses in the app and is renamed", email, "", ""),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkUserOnCallReminders(address, "false", "true"),
				checkStoredUserOnCallReminders(address, false, true),
			),
		},
		resource.TestStep{
			Config: testAccUserOnCallRemindersConfig("Chooses in the app and is renamed", email, "  on_call_reminder      = true", ""),
			Check: resource.ComposeAggregateTestCheckFunc(
				checkUserOnCallReminders(address, "true", "true"),
				checkStoredUserOnCallReminders(address, true, true),
			),
		},
	)
}

// The released provider does not know the on-call reminders, which the example shows last.
func withoutTheOnCallReminders(t *testing.T, example string) string {
	t.Helper()
	known, _, found := strings.Cut(example, "# The reminders before an on-call shift")
	if !found {
		t.Fatal("the example no longer marks where the on-call reminders start")
	}
	return known
}

func TestAccUpgrade_AUserOfTheReleasedProviderKeepsItsOnCallReminders(t *testing.T) {
	released := releasedProvider(t)
	address := "allquiet_user.test"
	email := testAccUserOnCallRemindersEmail()
	leftOut := testAccUserOnCallRemindersConfig("Applied with the released provider", email, "", "")

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: leftOut},
			{
				PreConfig:                func() { storeUserOnCallReminders(t, email, false, true) },
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   leftOut,
				ConfigPlanChecks:         plansNoChange,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkUserOnCallReminders(address, "false", "true"),
					checkStoredUserOnCallReminders(address, false, true),
				),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   testAccUserOnCallRemindersConfig("Renamed after the upgrade", email, "", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkUserOnCallReminders(address, "false", "true"),
					checkStoredUserOnCallReminders(address, false, true),
				),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   testAccUserOnCallRemindersConfig("Renamed after the upgrade", email, "  on_call_reminder_push = false", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkUserOnCallReminders(address, "false", "false"),
					checkStoredUserOnCallReminders(address, false, false),
				),
			},
		},
	})
}
