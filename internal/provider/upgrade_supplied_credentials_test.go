package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strconv"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

type suppliedCredentialsOfARequest struct{}

// startApiThatReturnsCredentials answers like the API before supplied credentials became write-only: an answer
// carries the credentials a client supplied, and no client is refused for its version. It stands in front of the
// write-only API and keeps the supplied values in memory.
func startApiThatReturnsCredentials(t *testing.T, writeOnlyEndpoint string) string {
	t.Helper()
	endpoint, err := url.Parse(writeOnlyEndpoint)
	if err != nil {
		t.Fatal(err)
	}

	var mutex sync.Mutex
	suppliedPerIntegration := map[string]map[string]string{}

	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: endpoint.Scheme, Host: endpoint.Host})
	forward := proxy.Director
	proxy.Director = func(request *http.Request) {
		forward(request)
		request.Host = endpoint.Host
		request.Header.Set("Accept-Encoding", "identity")
		request.Header.Set("User-Agent", "terraform-provider-allquiet/test")
	}
	proxy.ModifyResponse = func(response *http.Response) error {
		body, err := io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		var content map[string]any
		if json.Unmarshal(body, &content) == nil {
			if id, isIntegration := content["id"].(string); isIntegration && response.StatusCode < http.StatusMultipleChoices {
				mutex.Lock()
				supplied := suppliedPerIntegration[id]
				if supplied == nil {
					supplied = map[string]string{}
					suppliedPerIntegration[id] = supplied
				}
				sent, _ := response.Request.Context().Value(suppliedCredentialsOfARequest{}).(map[string]string)
				for name, value := range sent {
					if value == "" {
						delete(supplied, name)
					} else {
						supplied[name] = value
					}
				}
				putCredentialsWhereTheFlagsAre(content, supplied)
				mutex.Unlock()
				if body, err = json.Marshal(content); err != nil {
					return err
				}
			}
		}
		response.Body = io.NopCloser(bytes.NewReader(body))
		response.ContentLength = int64(len(body))
		response.Header.Set("Content-Length", strconv.Itoa(len(body)))
		return nil
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		sent := map[string]string{}
		var content any
		if json.Unmarshal(body, &content) == nil {
			collectCredentials(content, sent)
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		proxy.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), suppliedCredentialsOfARequest{}, sent)))
	}))
	t.Cleanup(server.Close)
	return server.URL + endpoint.Path
}

func collectCredentials(content any, sent map[string]string) {
	switch value := content.(type) {
	case []any:
		for _, item := range value {
			collectCredentials(item, sent)
		}
	case map[string]any:
		for name, item := range value {
			if _, isCredential := suppliedCredentialFlags[name]; isCredential {
				if credential, isText := item.(string); isText {
					sent[name] = credential
				}
				continue
			}
			collectCredentials(item, sent)
		}
	}
}

func putCredentialsWhereTheFlagsAre(content any, supplied map[string]string) {
	switch value := content.(type) {
	case []any:
		for _, item := range value {
			putCredentialsWhereTheFlagsAre(item, supplied)
		}
	case map[string]any:
		for _, item := range value {
			putCredentialsWhereTheFlagsAre(item, supplied)
		}
		for name, flag := range suppliedCredentialFlags {
			if _, flagged := value[flag]; !flagged {
				continue
			}
			if credential, known := supplied[name]; known {
				value[name] = credential
			}
		}
	}
}

func TestAccUpgrade_SuppliedCredentialsStayInTheState(t *testing.T) {
	released := releasedProvider(t)
	writeOnlyEndpoint := startWriteOnlyApi(t)
	t.Setenv("ALLQUIET_ENDPOINT", startApiThatReturnsCredentials(t, writeOnlyEndpoint))

	config := testAccSuppliedCredentialsConfig("Upgrade",
		`bot_token = "EXAMPLE_SECRET_bot_token"
    slash_command_token = "EXAMPLE_SECRET_slash_command_token"`,
		`authentication_type = "Basic"
      basic_authentication_username = "monitor"
      basic_authentication_password = "EXAMPLE_SECRET_password"`,
		`authentication_type = "Bearer"
      bearer_authentication_token = "EXAMPLE_SECRET_monitor_token"`,
		`webhook_authentication = {
    type   = "bearer"
    bearer = { token = "EXAMPLE_SECRET_webhook_token" }
  }`)

	credentials := map[suppliedCredentialAttribute]string{
		{"allquiet_outbound_integration.mattermost", "mattermost_settings.bot_token", "/outbound-integration/", "hasBotToken"}:                                          "EXAMPLE_SECRET_bot_token",
		{"allquiet_outbound_integration.mattermost", "mattermost_settings.slash_command_token", "/outbound-integration/", "hasSlashCommandToken"}:                       "EXAMPLE_SECRET_slash_command_token",
		{"allquiet_integration.basic", "integration_settings.http_monitoring.basic_authentication_password", "/inbound-integration/", "hasBasicAuthenticationPassword"}: "EXAMPLE_SECRET_password",
		{"allquiet_integration.bearer", "integration_settings.http_monitoring.bearer_authentication_token", "/inbound-integration/", "hasBearerAuthenticationToken"}:    "EXAMPLE_SECRET_monitor_token",
		{"allquiet_integration.webhook", "webhook_authentication.bearer.token", "/inbound-integration/", "hasToken"}:                                                    "EXAMPLE_SECRET_webhook_token",
	}
	var stateAndApiKeepEachCredential []resource.TestCheckFunc
	for attribute, credential := range credentials {
		stateAndApiKeepEachCredential = append(stateAndApiKeepEachCredential,
			checkCredentialsOf([]suppliedCredentialAttribute{attribute}, writeOnlyEndpoint, credential))
	}

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				ExternalProviders: released,
				Config:            config,
				Check:             resource.ComposeAggregateTestCheckFunc(stateAndApiKeepEachCredential...),
			},
			{
				PreConfig:                func() { t.Setenv("ALLQUIET_ENDPOINT", writeOnlyEndpoint) },
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   config,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				Check:                    resource.ComposeAggregateTestCheckFunc(stateAndApiKeepEachCredential...),
			},
		},
	})
}

func TestAccUpgrade_TheIntegrationExampleWithItsCredentialsPlansNoChange(t *testing.T) {
	released := releasedProvider(t)
	config := withoutTheTypeSettings(t, testAccIntegrationResourceExample())
	writeOnlyEndpoint := startWriteOnlyApi(t)
	t.Setenv("ALLQUIET_ENDPOINT", startApiThatReturnsCredentials(t, writeOnlyEndpoint))

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ExternalProviders: released, Config: config},
			{
				PreConfig:                func() { t.Setenv("ALLQUIET_ENDPOINT", writeOnlyEndpoint) },
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   config,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("allquiet_integration.webhook", "webhook_authentication.bearer.token"),
					resource.TestCheckResourceAttrSet("allquiet_integration.http_monitoring_post", "integration_settings.http_monitoring.bearer_authentication_token"),
					resource.TestCheckResourceAttrSet("allquiet_integration.http_monitoring_head", "integration_settings.http_monitoring.bearer_authentication_token"),
					resource.TestCheckResourceAttrSet("allquiet_integration.http_monitoring_with_max_retries", "integration_settings.http_monitoring.bearer_authentication_token"),
				),
			},
		},
	})
}
