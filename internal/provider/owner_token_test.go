package provider

import (
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Single sign-on and SCIM are set up with the personal access token of an Owner, so these tests replace the API key
// of the other tests with it.
func testAccUseOwnerToken(t *testing.T) *AllQuietAPIClient {
	t.Helper()
	token := os.Getenv("ALLQUIET_TEST_OWNER_TOKEN")
	if token == "" {
		t.Skip("ALLQUIET_TEST_OWNER_TOKEN is not set")
	}
	t.Setenv("ALLQUIET_API_KEY", token)
	return testAccClient(token, testAccEndpoint())
}

func testAccOrganizationOfTheOwner(t *testing.T, variable string) string {
	t.Helper()
	organizationId := os.Getenv(variable)
	if organizationId == "" {
		t.Skip(variable + " is not set")
	}
	return organizationId
}

func quoted(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	return `["` + strings.Join(values, `", "`) + `"]`
}

func rememberAttribute(address string, attribute string, remembered *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(address, attribute, func(value string) error {
		*remembered = value
		return nil
	})
}
