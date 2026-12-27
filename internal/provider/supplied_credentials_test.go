package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

var suppliedCredentialFlags = map[string]string{
	"botToken":                    "hasBotToken",
	"slashCommandToken":           "hasSlashCommandToken",
	"basicAuthenticationPassword": "hasBasicAuthenticationPassword",
	"bearerAuthenticationToken":   "hasBearerAuthenticationToken",
	"token":                       "hasToken",
}

// startWriteOnlyApi answers like the API once supplied credentials are write-only: a flag stands in for each value.
func startWriteOnlyApi(t *testing.T) string {
	t.Helper()
	endpoint, err := url.Parse(os.Getenv("ALLQUIET_ENDPOINT"))
	if err != nil {
		t.Fatal(err)
	}

	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: endpoint.Scheme, Host: endpoint.Host})
	forward := proxy.Director
	proxy.Director = func(request *http.Request) {
		forward(request)
		request.Host = endpoint.Host
		request.Header.Set("Accept-Encoding", "identity")
	}
	proxy.ModifyResponse = func(response *http.Response) error {
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		var content any
		if json.Unmarshal(body, &content) == nil {
			replaceCredentialsWithFlags(content)
			if body, err = json.Marshal(content); err != nil {
				return err
			}
		}
		response.Body = io.NopCloser(bytes.NewReader(body))
		response.ContentLength = int64(len(body))
		response.Header.Set("Content-Length", strconv.Itoa(len(body)))
		return nil
	}

	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	return server.URL + endpoint.Path
}

func replaceCredentialsWithFlags(content any) {
	switch value := content.(type) {
	case []any:
		for _, item := range value {
			replaceCredentialsWithFlags(item)
		}
	case map[string]any:
		for _, item := range value {
			replaceCredentialsWithFlags(item)
		}
		for name, flag := range suppliedCredentialFlags {
			if credential, returned := value[name]; returned {
				text, _ := credential.(string)
				value[flag] = text != ""
				delete(value, name)
			}
		}
	}
}

func testAccSuppliedCredentialsConfig(name string, mattermost string, basic string, bearer string, webhook string) string {
	return fmt.Sprintf(`
resource "allquiet_team" "test" {
  display_name = "Supplied credentials"
}

resource "allquiet_outbound_integration" "mattermost" {
  display_name = "%[1]s"
  team_id      = allquiet_team.test.id
  type         = "Mattermost"
  mattermost_settings = {
    send_incidents_to_mattermost     = false
    create_incidents_from_mattermost = false
    is_message_read_only             = false
    %[2]s
  }
}

resource "allquiet_integration" "basic" {
  display_name = "%[1]s"
  team_id      = allquiet_team.test.id
  type         = "HttpMonitoring"
  integration_settings = {
    http_monitoring = {
      url                     = "https://example.com"
      method                  = "GET"
      timeout_in_milliseconds = 1000
      interval_in_seconds     = 60
      is_paused               = true
      %[3]s
    }
  }
}

resource "allquiet_integration" "bearer" {
  display_name = "%[1]s"
  team_id      = allquiet_team.test.id
  type         = "HttpMonitoring"
  integration_settings = {
    http_monitoring = {
      url                     = "https://example.com"
      method                  = "GET"
      timeout_in_milliseconds = 1000
      interval_in_seconds     = 60
      is_paused               = true
      %[4]s
    }
  }
}

resource "allquiet_integration" "webhook" {
  display_name = "%[1]s"
  team_id      = allquiet_team.test.id
  type         = "Webhook"
  %[5]s
}
`, name, mattermost, basic, bearer, webhook)
}

func testAccConfigWithCredentials(name string, credential string) string {
	return testAccSuppliedCredentialsConfig(name,
		fmt.Sprintf(`slash_command_token = "%s"`, credential),
		fmt.Sprintf(`authentication_type = "Basic"
      basic_authentication_username = "monitor"
      basic_authentication_password = "%s"`, credential),
		fmt.Sprintf(`authentication_type = "Bearer"
      bearer_authentication_token = "%s"`, credential),
		fmt.Sprintf(`webhook_authentication = {
    type   = "bearer"
    bearer = { token = "%s" }
  }`, credential))
}

type suppliedCredentialAttribute struct {
	address   string
	attribute string
	apiPath   string
	flag      string
}

var suppliedCredentialAttributes = []suppliedCredentialAttribute{
	{"allquiet_outbound_integration.mattermost", "mattermost_settings.slash_command_token", "/outbound-integration/", "hasSlashCommandToken"},
	{"allquiet_integration.basic", "integration_settings.http_monitoring.basic_authentication_password", "/inbound-integration/", "hasBasicAuthenticationPassword"},
	{"allquiet_integration.bearer", "integration_settings.http_monitoring.bearer_authentication_token", "/inbound-integration/", "hasBearerAuthenticationToken"},
	{"allquiet_integration.webhook", "webhook_authentication.bearer.token", "/inbound-integration/", "hasToken"},
}

func checkCredentials(writeOnlyEndpoint string, credential string) resource.TestCheckFunc {
	return checkCredentialsOf(suppliedCredentialAttributes, writeOnlyEndpoint, credential)
}

func checkCredentialsOf(attributes []suppliedCredentialAttribute, writeOnlyEndpoint string, credential string) resource.TestCheckFunc {
	var checks []resource.TestCheckFunc
	for _, item := range attributes {
		if credential == "" {
			checks = append(checks, resource.TestCheckNoResourceAttr(item.address, item.attribute))
		} else {
			checks = append(checks, resource.TestCheckResourceAttr(item.address, item.attribute, credential))
		}
		checks = append(checks, func(state *terraform.State) error {
			client := NewAllQuietAPIClient(os.Getenv("ALLQUIET_API_KEY"), writeOnlyEndpoint, nil, "test")
			response, err := client.get(context.Background(), item.apiPath+state.RootModule().Resources[item.address].Primary.ID)
			if err != nil {
				return err
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				return err
			}
			if isSet := strings.Contains(string(body), `"`+item.flag+`":true`); isSet != (credential != "") {
				return fmt.Errorf("%s: %s is %t in the API", item.address, item.flag, isSet)
			}
			return nil
		})
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func TestAccSuppliedCredentials(t *testing.T) {
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skip("acceptance test")
	}

	for name, writeOnly := range map[string]bool{"API that returns credentials": false, "API with write-only credentials": true} {
		t.Run(name, func(t *testing.T) {
			writeOnlyEndpoint := startWriteOnlyApi(t)
			if writeOnly {
				t.Setenv("ALLQUIET_ENDPOINT", writeOnlyEndpoint)
			}

			steps := []resource.TestStep{
				{Config: testAccConfigWithCredentials("Created", "EXAMPLE_SECRET_1"), Check: checkCredentials(writeOnlyEndpoint, "EXAMPLE_SECRET_1")},
				{Config: testAccConfigWithCredentials("Created", "EXAMPLE_SECRET_1"), PlanOnly: true},
			}
			for _, item := range suppliedCredentialAttributes {
				steps = append(steps, resource.TestStep{
					ResourceName: item.address,
					ImportState:  true,
					ImportStateCheck: func(states []*terraform.InstanceState) error {
						if value, known := states[0].Attributes[item.attribute]; known {
							return fmt.Errorf("%s: %s has %d characters after the import", item.address, item.attribute, len(value))
						}
						return nil
					},
				})
			}
			steps = append(steps,
				resource.TestStep{Config: testAccConfigWithCredentials("Renamed", "EXAMPLE_SECRET_1"), Check: checkCredentials(writeOnlyEndpoint, "EXAMPLE_SECRET_1")},
				resource.TestStep{Config: testAccConfigWithCredentials("Renamed", "EXAMPLE_SECRET_2"), Check: checkCredentials(writeOnlyEndpoint, "EXAMPLE_SECRET_2")},
				resource.TestStep{Config: testAccSuppliedCredentialsConfig("Removed", "", "", "", ""), Check: checkCredentials(writeOnlyEndpoint, "")},
				resource.TestStep{Config: testAccSuppliedCredentialsConfig("Removed", "", "", "", ""), PlanOnly: true},
			)

			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { testAccPreCheck(t) },
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps:                    steps,
			})
		})
	}
}
