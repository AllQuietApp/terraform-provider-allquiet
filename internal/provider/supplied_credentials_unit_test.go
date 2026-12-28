package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func requestJSON(t *testing.T, request any) string {
	t.Helper()
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func outboundUpdateJSON(t *testing.T, plan *MattermostSettings, prior *MattermostSettings) string {
	t.Helper()
	planned := &OutboundIntegrationModel{MattermostSettings: plan}
	request := mapOutboundIntegrationCreateRequest(planned)
	clearOutboundCredentialsMissingInPlan(request, planned, &OutboundIntegrationModel{MattermostSettings: prior})
	return requestJSON(t, request)
}

func TestOutboundUpdate_CredentialsInTheRequest(t *testing.T) {
	supplied := &MattermostSettings{BotToken: types.StringValue("EXAMPLE_SECRET_BOT"), SlashCommandToken: types.StringValue("EXAMPLE_SECRET_SLASH")}

	cases := map[string]struct {
		plan  *MattermostSettings
		prior *MattermostSettings
		want  []string
	}{
		"sent while configured": {supplied, supplied, []string{`"botToken":"EXAMPLE_SECRET_BOT"`, `"slashCommandToken":"EXAMPLE_SECRET_SLASH"`}},
		"sent with a new server URL": {
			&MattermostSettings{BaseUrl: types.StringValue("https://mattermost.example.org"), BotToken: supplied.BotToken},
			&MattermostSettings{BaseUrl: types.StringValue("https://mattermost.example.com"), BotToken: supplied.BotToken},
			[]string{`"baseUrl":"https://mattermost.example.org"`, `"botToken":"EXAMPLE_SECRET_BOT"`},
		},
		"cleared when the attribute is gone": {&MattermostSettings{SlashCommandToken: supplied.SlashCommandToken}, supplied, []string{`"botToken":""`, `"slashCommandToken":"EXAMPLE_SECRET_SLASH"`}},
		"cleared when the block is gone":     {nil, supplied, []string{`"botToken":""`, `"slashCommandToken":""`}},
		"left out when never supplied":       {&MattermostSettings{}, &MattermostSettings{}, []string{`"botToken":null`, `"slashCommandToken":null`}},
		"no block without credentials":       {nil, &MattermostSettings{}, []string{`"mattermostSettings":null`}},
		"no block before and after":          {nil, nil, []string{`"mattermostSettings":null`}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := outboundUpdateJSON(t, tc.plan, tc.prior)
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Errorf("request does not contain %s", want)
				}
			}
		})
	}
}

func TestInboundUpdate_ClearsTheWebhookTokenWhenTheBlockIsGone(t *testing.T) {
	prior := &IntegrationModel{WebhookAuthentication: &WebhookAuthenticationModel{
		Type:   types.StringValue("bearer"),
		Bearer: &BearerModel{Token: types.StringValue("EXAMPLE_SECRET_WEBHOOK")},
	}}

	body := requestJSON(t, mapIntegrationUpdateRequest(&IntegrationModel{}, prior))

	if !strings.Contains(body, `"webhookAuthentication":{"type":"none","privateIpFilter":null,"bearer":{"token":""}}`) {
		t.Fatal("expected the request to clear the bearer token")
	}
}

func readOutbound(t *testing.T, body string, state *MattermostSettings) *MattermostSettings {
	t.Helper()
	var response outboundIntegrationResponse
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	data := &OutboundIntegrationModel{MattermostSettings: state}
	mapOutboundIntegrationResponseToModel(context.Background(), &response, data)
	dropOutboundCredentialsRemovedElsewhere(&response, data)
	return data.MattermostSettings
}

func TestOutboundRead_CredentialsInTheState(t *testing.T) {
	cases := map[string]struct {
		body string
		want types.String
	}{
		"kept when the API returns another value": {`{"mattermostSettings":{"botToken":"EXAMPLE_SECRET_RETURNED"}}`, types.StringValue("EXAMPLE_SECRET_BOT")},
		"kept while it is set":                    {`{"mattermostSettings":{"hasBotToken":true}}`, types.StringValue("EXAMPLE_SECRET_BOT")},
		"dropped after it was removed elsewhere":  {`{"mattermostSettings":{"hasBotToken":false}}`, types.StringNull()},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			settings := readOutbound(t, tc.body, &MattermostSettings{BotToken: types.StringValue("EXAMPLE_SECRET_BOT")})
			if settings == nil || !settings.BotToken.Equal(tc.want) {
				t.Fatal("the state does not hold the expected bot token")
			}
		})
	}
}

func TestOutboundRead_KeepsAnExplicitlyEmptyCredential(t *testing.T) {
	settings := readOutbound(t, `{"mattermostSettings":{"hasBotToken":false}}`, &MattermostSettings{BotToken: types.StringValue("")})
	if settings == nil || !settings.BotToken.Equal(types.StringValue("")) {
		t.Fatal("expected the empty value of the configuration in the state")
	}
}

func TestInboundRead_DropsCredentialsRemovedElsewhere(t *testing.T) {
	var response integrationResponse
	body := `{
		"webhookAuthentication":{"type":"bearer","bearer":{"hasToken":false}},
		"integrationSettings":{"httpMonitoring":{"hasBasicAuthenticationPassword":false,"hasBearerAuthenticationToken":true}}
	}`
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	secret := types.StringValue("EXAMPLE_SECRET_INBOUND")
	data := &IntegrationModel{
		WebhookAuthentication: &WebhookAuthenticationModel{Type: types.StringValue("bearer"), Bearer: &BearerModel{Token: secret}},
		IntegrationSettings:   &IntegrationSettingsModel{HttpMonitoring: &HttpMonitoringModel{BasicAuthenticationPassword: secret, BearerAuthenticationToken: secret}},
	}

	mapIntegrationResponseToModel(context.Background(), &response, data, data.IntegrationSettings)
	dropInboundCredentialsRemovedElsewhere(&response, data)

	if data.WebhookAuthentication.Bearer != nil {
		t.Error("expected no webhook bearer token")
	}
	if !data.IntegrationSettings.HttpMonitoring.BasicAuthenticationPassword.IsNull() {
		t.Error("expected no basic authentication password")
	}
	if !data.IntegrationSettings.HttpMonitoring.BearerAuthenticationToken.Equal(secret) {
		t.Error("expected the bearer authentication token to stay")
	}
}

var suppliedOrNot = map[string]types.String{
	"kept when the API returns another value": types.StringValue("EXAMPLE_SECRET_SUPPLIED"),
	"empty when none was supplied":            types.StringNull(),
}

func TestOutboundRead_NeverTakesTheSlashCommandTokenFromTheAPI(t *testing.T) {
	body := `{"mattermostSettings":{"slashCommandToken":"EXAMPLE_SECRET_RETURNED"}}`

	for name, supplied := range suppliedOrNot {
		t.Run(name, func(t *testing.T) {
			settings := readOutbound(t, body, &MattermostSettings{SlashCommandToken: supplied})
			if settings == nil || !settings.SlashCommandToken.Equal(supplied) {
				t.Fatal("the state does not hold what the configuration supplied as slash command token")
			}
		})
	}
}

func TestInboundRead_NeverTakesTheMonitorCredentialsFromTheAPI(t *testing.T) {
	var response integrationResponse
	body := `{"integrationSettings":{"httpMonitoring":{
		"basicAuthenticationPassword":"EXAMPLE_SECRET_RETURNED",
		"bearerAuthenticationToken":"EXAMPLE_SECRET_RETURNED"
	}}}`
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}

	for name, supplied := range suppliedOrNot {
		t.Run(name, func(t *testing.T) {
			data := &IntegrationModel{IntegrationSettings: &IntegrationSettingsModel{HttpMonitoring: &HttpMonitoringModel{
				BasicAuthenticationPassword: supplied,
				BearerAuthenticationToken:   supplied,
			}}}

			mapIntegrationResponseToModel(context.Background(), &response, data, data.IntegrationSettings)
			dropInboundCredentialsRemovedElsewhere(&response, data)

			monitoring := data.IntegrationSettings.HttpMonitoring
			if !monitoring.BasicAuthenticationPassword.Equal(supplied) {
				t.Error("the state does not hold what the configuration supplied as basic authentication password")
			}
			if !monitoring.BearerAuthenticationToken.Equal(supplied) {
				t.Error("the state does not hold what the configuration supplied as bearer authentication token")
			}
		})
	}
}
