package provider

import (
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Single sign-on and SCIM are set up with an API key of the organization itself. The name is the common start of the
// variables that hold the id of a seeded organization and its key, which replaces the key of the other tests.
func testAccUseKeyOfOrganization(t *testing.T, name string) (*AllQuietAPIClient, string) {
	t.Helper()
	organizationId := testAccVariable(t, name+"_ID")
	key := testAccVariable(t, name+"_API_KEY")
	t.Setenv("ALLQUIET_API_KEY", key)
	return testAccClient(key, testAccEndpoint()), organizationId
}

func testAccVariable(t *testing.T, variable string) string {
	t.Helper()
	value := os.Getenv(variable)
	if value == "" {
		t.Skip(variable + " is not set")
	}
	return value
}

const (
	organizationWithoutSignIn = "ALLQUIET_TEST_ORGANIZATION_WITHOUT_SIGN_IN"
	organizationWithSignIn    = "ALLQUIET_TEST_ORGANIZATION_WITH_SIGN_IN"
	organizationWithScim      = "ALLQUIET_TEST_ORGANIZATION_WITH_SCIM"
)

const setupKeyRefusal = `(?s)API\s+key\s+of\s+the\s+organization\s+itself\s+that\s+is\s+not\s+restricted\s+to\s+teams.*All\s+Quiet\s+answered`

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
