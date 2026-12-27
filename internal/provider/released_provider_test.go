package provider

import (
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The upgrade tests apply with this released version first and with the provider of this repository second.
const (
	releasedProviderNamespace = "AllQuietApp"
	releasedProviderVersion   = "3.2.4"
)

// releasedProvider is the provider of the first step of an upgrade test. Terraform installs it from the
// registry, or from a mirror when the CLI configuration names one, and fails the step when it gets neither.
func releasedProvider(t *testing.T) map[string]resource.ExternalProvider {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skip("acceptance test")
	}

	// The state of the first step names the provider by its address in the registry. With this namespace the
	// provider of this repository answers to the same address in the later steps.
	t.Setenv("TF_ACC_PROVIDER_NAMESPACE", releasedProviderNamespace)
	giveTheReleasedProviderTheLogin(t)

	return map[string]resource.ExternalProvider{
		"allquiet": {Source: releasedProviderNamespace + "/allquiet", VersionConstraint: releasedProviderVersion},
	}
}

// The released version reads the login of a protected environment from two variables, later versions from one.
// Neither part is printed. A login that cannot be split is left out, and the API then answers 401.
func giveTheReleasedProviderTheLogin(t *testing.T) {
	t.Helper()
	username, password, found := strings.Cut(os.Getenv("ALLQUIET_BASIC_AUTH"), ":")
	if !found || username == "" || password == "" {
		return
	}
	t.Setenv("ALLQUIET_BASIC_AUTH_USERNAME", username)
	t.Setenv("ALLQUIET_BASIC_AUTH_PASSWORD", password)
}

func TestReleasedProvider_GetsTheLoginInItsTwoVariables(t *testing.T) {
	cases := map[string]struct {
		login    string
		username string
		password string
	}{
		"no login":                {"", "", ""},
		"no colon":                {"qa", "", ""},
		"no password":             {"qa:", "", ""},
		"no username":             {":EXAMPLE_SECRET_login", "", ""},
		"a login":                 {"qa:EXAMPLE_SECRET_login", "qa", "EXAMPLE_SECRET_login"},
		"a password with a colon": {"qa:EXAMPLE_SECRET:login", "qa", "EXAMPLE_SECRET:login"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("ALLQUIET_BASIC_AUTH", tc.login)
			t.Setenv("ALLQUIET_BASIC_AUTH_USERNAME", "")
			t.Setenv("ALLQUIET_BASIC_AUTH_PASSWORD", "")

			giveTheReleasedProviderTheLogin(t)

			if os.Getenv("ALLQUIET_BASIC_AUTH_USERNAME") != tc.username {
				t.Error("ALLQUIET_BASIC_AUTH_USERNAME is not the part of ALLQUIET_BASIC_AUTH before the first colon")
			}
			if os.Getenv("ALLQUIET_BASIC_AUTH_PASSWORD") != tc.password {
				t.Error("ALLQUIET_BASIC_AUTH_PASSWORD is not the part of ALLQUIET_BASIC_AUTH after the first colon")
			}
		})
	}
}
