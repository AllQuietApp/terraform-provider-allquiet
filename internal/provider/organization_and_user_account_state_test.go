package provider

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// The organization of the API key of the test, which has exactly one.
func testAccOrganizationId(t *testing.T) string {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skip("acceptance test")
	}
	type organizationList struct {
		Items []organizationResponse `json:"items"`
	}
	organizations, err := getJSON[organizationList](context.Background(), testAccClient(os.Getenv("ALLQUIET_API_KEY"), testAccEndpoint()), "/organizations")
	if err != nil {
		t.Fatal(err)
	}
	if len(organizations.Items) != 1 {
		t.Fatalf("the key has %d organizations, the test needs one", len(organizations.Items))
	}
	return organizations.Items[0].Id
}

func testAccUserWithAccountStateConfig(displayName, email string) string {
	return `
resource "allquiet_user" "test" {
  display_name = "` + displayName + `"
  email        = "` + email + `"
}

data "allquiet_user" "by_email" {
  email = allquiet_user.test.email
}

data "allquiet_user" "by_display_name" {
  display_name = allquiet_user.test.display_name
}

data "allquiet_users" "by_email" {
  email      = "` + email + `"
  depends_on = [allquiet_user.test]
}
`
}

func TestAccUser_AccountStateOfAUserThatTerraformCreates(t *testing.T) {
	id := uuid.New().String()
	email := "acceptance-tests+account-state+" + id + "@allquiet.app"
	accountState := func(address, prefix string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(address, prefix+"email_confirmed", "false"),
			resource.TestCheckResourceAttr(address, prefix+"is_provisioned", "true"),
			resource.TestCheckResourceAttr(address, prefix+"provisioning_source", "Terraform"),
		)
	}
	checks := func(displayName string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("allquiet_user.test", "display_name", displayName),
			accountState("allquiet_user.test", ""),
			accountState("data.allquiet_user.by_email", ""),
			accountState("data.allquiet_users.by_email", "users.0."),
			resource.TestCheckResourceAttrPair("data.allquiet_user.by_display_name", "id", "allquiet_user.test", "id"),
			accountState("data.allquiet_user.by_display_name", ""),
		)
	}

	testAccSteps(t,
		resource.TestStep{Config: testAccUserWithAccountStateConfig("Account state "+id, email), Check: checks("Account state " + id)},
		importStep("allquiet_user.test"),
		resource.TestStep{Config: testAccUserWithAccountStateConfig("Account state renamed "+id, email), Check: checks("Account state renamed " + id)},
		resource.TestStep{
			Config:           testAccUserWithAccountStateConfig("Account state renamed "+id, email),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
		},
	)
}

func TestAccUser_AccountStateCannotBeConfigured(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config: `
resource "allquiet_user" "test" {
  display_name    = "Account state"
  email           = "acceptance-tests+account-state@allquiet.app"
  email_confirmed = true
}
`,
		ExpectError: regexp.MustCompile(`(?si)read-only|decided\s+automatically`),
	})
}

// The name is part of the names of two users. Only the user with exactly this name is read.
func TestAccUserDataSource_ByDisplayName(t *testing.T) {
	id := uuid.New().String()
	config := func(lookedUp string) string {
		return `
resource "allquiet_user" "exact" {
  display_name = "Display name ` + id + `"
  email        = "acceptance-tests+display-name+` + id + `@allquiet.app"
}

resource "allquiet_user" "longer" {
  display_name = "Display name ` + id + ` junior"
  email        = "acceptance-tests+display-name-junior+` + id + `@allquiet.app"
}

data "allquiet_user" "test" {
  display_name = "` + lookedUp + `"
  depends_on   = [allquiet_user.exact, allquiet_user.longer]
}
`
	}

	testAccSteps(t,
		resource.TestStep{Config: config("Display name " + id), Check: resource.TestCheckResourceAttrPair("data.allquiet_user.test", "id", "allquiet_user.exact", "id")},
		resource.TestStep{Config: config("Display name " + id + " jun"), ExpectError: regexp.MustCompile(`(?s)found\s+no\s+user\s+with\s+the\s+display\s+name`)},
	)
}

func TestAccOrganizationUsersDataSource(t *testing.T) {
	organizationId := testAccOrganizationId(t)
	id := uuid.New().String()
	config := `
resource "allquiet_user" "millie" {
  display_name = "Directory Millie ` + id + `"
  email        = "acceptance-tests+directory-millie+` + id + `@allquiet.app"
}

resource "allquiet_user" "taylor" {
  display_name = "Directory Taylor ` + id + `"
  email        = "acceptance-tests+directory-taylor+` + id + `@allquiet.app"
}

data "allquiet_organization_users" "by_name" {
  organization_id = "` + organizationId + `"
  search          = "` + strings.ToUpper("directory millie "+id) + `"
  depends_on      = [allquiet_user.millie, allquiet_user.taylor]
}

data "allquiet_organization_users" "by_email" {
  organization_id = "` + organizationId + `"
  search          = "` + id + `@allquiet.app"
  depends_on      = [allquiet_user.millie, allquiet_user.taylor]
}

data "allquiet_organization_users" "all" {
  organization_id = "` + organizationId + `"
  depends_on      = [allquiet_user.millie, allquiet_user.taylor]
}

# All Quiet shows the account state only of the users the organization provisioned.
output "members_with_an_account_state" {
  value = length([for user in data.allquiet_organization_users.all.users : user.id if user.association == "member" && (user.email_confirmed != null || user.is_provisioned != null || user.provisioning_source != null)])
}

output "listed_without_search" {
  value = length([for user in data.allquiet_organization_users.all.users : user.id if contains([allquiet_user.millie.id, allquiet_user.taylor.id], user.id)])
}
`
	byName := "data.allquiet_organization_users.by_name"

	testAccSteps(t,
		resource.TestStep{Config: config, Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(byName, "users.#", "1"),
			resource.TestCheckResourceAttrPair(byName, "users.0.id", "allquiet_user.millie", "id"),
			resource.TestCheckResourceAttrPair(byName, "users.0.email", "allquiet_user.millie", "email"),
			resource.TestCheckResourceAttrPair(byName, "users.0.display_name", "allquiet_user.millie", "display_name"),
			resource.TestCheckResourceAttr(byName, "users.0.time_zone_id", "UTC"),
			resource.TestCheckResourceAttr(byName, "users.0.email_confirmed", "false"),
			resource.TestCheckResourceAttr(byName, "users.0.is_provisioned", "true"),
			resource.TestCheckResourceAttr(byName, "users.0.provisioning_source", "Terraform"),
			resource.TestCheckResourceAttr(byName, "users.0.association", "provisioned"),
			resource.TestCheckResourceAttr("data.allquiet_organization_users.by_email", "users.#", "2"),
			resource.TestCheckResourceAttrPair("data.allquiet_organization_users.by_email", "users.0.id", "allquiet_user.millie", "id"),
			resource.TestCheckResourceAttrPair("data.allquiet_organization_users.by_email", "users.1.id", "allquiet_user.taylor", "id"),
			resource.TestCheckOutput("listed_without_search", "2"),
			resource.TestCheckOutput("members_with_an_account_state", "0"),
		)},
	)
}

func TestAccOrganizationUsersDataSource_RefusesAnOrganizationTheKeyDoesNotCover(t *testing.T) {
	testAccSteps(t,
		resource.TestStep{Config: `data "allquiet_organization_users" "test" {}`, ExpectError: regexp.MustCompile(`(?s)organization_id.*is\s+required`)},
		resource.TestStep{Config: `data "allquiet_organization_users" "test" { organization_id = "` + uuid.New().String() + `" }`, ExpectError: regexp.MustCompile(`403`)},
	)
}

func TestAccOrganizationUsersDataSourceExample(t *testing.T) {
	organizationId := testAccOrganizationId(t)
	content, err := os.ReadFile("../../examples/data-sources/allquiet_organization_users/data-source.tf")
	if err != nil {
		t.Fatal(err)
	}
	example := strings.Replace(string(content), `display_name = "Europe"`, `id = "`+organizationId+`"`, 1)
	if example == string(content) {
		t.Fatal("the example no longer looks the organization up by its display name")
	}

	testAccSteps(t, resource.TestStep{Config: example, Check: resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrSet("data.allquiet_organization_users.millie", "users.#"),
		resource.TestCheckResourceAttrSet("data.allquiet_organization_users.all", "users.0.association"),
	)})
}
