// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func outboundSettingsUpdateJSON(t *testing.T, plan *OutboundIntegrationModel, prior *OutboundIntegrationModel) string {
	t.Helper()
	request := mapOutboundIntegrationCreateRequest(plan)
	clearOutboundCredentialsMissingInPlan(request, plan, prior)
	return requestJSON(t, request)
}

func readOutboundSettings(t *testing.T, body string, state *OutboundIntegrationModel) *OutboundIntegrationModel {
	t.Helper()
	var response outboundIntegrationResponse
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	mapOutboundIntegrationResponseToModel(context.Background(), &response, state)
	dropOutboundCredentialsRemovedElsewhere(&response, state)
	return state
}

func TestWebhookSettingsUpdate_TheSigningSecretInTheRequest(t *testing.T) {
	signed := &WebhookSettings{
		Template:      types.StringValue("template"),
		Model:         types.StringValue("{}"),
		SigningMethod: types.StringValue("HMAC_SHA256_AllQuiet"),
		SigningSecret: types.StringValue("EXAMPLE_SECRET_SIGNING"),
	}
	withoutSecret := &WebhookSettings{Template: signed.Template, Model: signed.Model, SigningMethod: signed.SigningMethod}

	cases := map[string]struct {
		plan    *WebhookSettings
		prior   *WebhookSettings
		want    string
		notWant string
	}{
		"sent while configured":              {signed, signed, `"signingSecret":"EXAMPLE_SECRET_SIGNING"`, ""},
		"cleared when the attribute is gone": {withoutSecret, signed, `"signingSecret":""`, ""},
		"left out when never supplied":       {withoutSecret, withoutSecret, `"signingSecret":null`, ""},
		"no settings when the block is gone": {nil, signed, `"displayName"`, "webhookSettings"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := outboundSettingsUpdateJSON(t, &OutboundIntegrationModel{WebhookSettings: tc.plan}, &OutboundIntegrationModel{WebhookSettings: tc.prior})
			if !strings.Contains(body, tc.want) {
				t.Errorf("request does not contain %s", tc.want)
			}
			if tc.notWant != "" && strings.Contains(body, tc.notWant) {
				t.Errorf("request contains %s", tc.notWant)
			}
		})
	}
}

func TestServiceNowSettingsUpdate_ThePasswordIsNeverSentEmpty(t *testing.T) {
	supplied := &ServiceNowSettings{Username: types.StringValue("integration.user"), Password: types.StringValue("EXAMPLE_SECRET_SERVICENOW")}
	withoutPassword := &ServiceNowSettings{Username: supplied.Username}

	sent := outboundSettingsUpdateJSON(t, &OutboundIntegrationModel{ServiceNowSettings: supplied}, &OutboundIntegrationModel{ServiceNowSettings: supplied})
	if !strings.Contains(sent, `"password":"EXAMPLE_SECRET_SERVICENOW"`) {
		t.Error("expected the configured password in the request")
	}

	removed := outboundSettingsUpdateJSON(t, &OutboundIntegrationModel{ServiceNowSettings: withoutPassword}, &OutboundIntegrationModel{ServiceNowSettings: supplied})
	if strings.Contains(removed, `"password"`) {
		t.Error("expected no password in the request, All Quiet refuses an empty one")
	}
}

func TestOutboundSettingsRead_TheStateHoldsABlockOnlyWhileTheConfigurationDoes(t *testing.T) {
	body := `{"webhookSettings":{"template":"returned","model":"{}","hasSigningSecret":false},"serviceNowSettings":{"username":"returned.user","tableName":"incident","hasPassword":true}}`

	unmanaged := readOutboundSettings(t, body, &OutboundIntegrationModel{})
	if unmanaged.WebhookSettings != nil || unmanaged.ServiceNowSettings != nil {
		t.Fatal("expected no settings in the state of a configuration without the blocks")
	}

	managed := readOutboundSettings(t, body, &OutboundIntegrationModel{
		WebhookSettings:    &WebhookSettings{Template: types.StringValue("configured"), SigningSecret: types.StringValue("EXAMPLE_SECRET_SIGNING")},
		ServiceNowSettings: &ServiceNowSettings{Username: types.StringValue("configured.user"), Password: types.StringValue("EXAMPLE_SECRET_SERVICENOW")},
	})
	if managed.WebhookSettings.Template.ValueString() != "returned" || managed.ServiceNowSettings.Username.ValueString() != "returned.user" {
		t.Error("expected the returned template and user name in the state")
	}
	if !managed.WebhookSettings.SigningSecret.IsNull() {
		t.Error("expected a signing secret that was removed elsewhere to leave the state")
	}
	if managed.ServiceNowSettings.Password.ValueString() != "EXAMPLE_SECRET_SERVICENOW" {
		t.Error("expected the configured password to stay in the state while it is set")
	}
}

func TestOutboundSettingsRead_ValuesAllQuietDoesNotReturnStayAsConfigured(t *testing.T) {
	state := readOutboundSettings(t, `{"webhookSettings":{"hasSigningSecret":true},"serviceNowSettings":{"instanceUrl":"https://example.service-now.com","hasPassword":false}}`, &OutboundIntegrationModel{
		WebhookSettings:    &WebhookSettings{Template: types.StringValue("configured"), Model: types.StringValue("{}")},
		ServiceNowSettings: &ServiceNowSettings{InstanceUrl: types.StringValue("https://example.service-now.com/"), Username: types.StringValue("configured.user")},
	})

	if state.WebhookSettings.Template.ValueString() != "configured" || state.ServiceNowSettings.Username.ValueString() != "configured.user" {
		t.Error("expected template and user name of the configuration for a key that may not read them")
	}
	if state.ServiceNowSettings.InstanceUrl.ValueString() != "https://example.service-now.com/" {
		t.Error("expected the instance URL as the configuration spells it")
	}
}

func TestOutboundDataSource_ShowsTheReturnedSettingsWithoutCredentials(t *testing.T) {
	var response outboundIntegrationResponse
	body := `{"webhookSettings":{"template":"returned","model":"{}","signingMethod":"HMAC_SHA256_AllQuiet","hasSigningSecret":true},"serviceNowSettings":{"username":"returned.user","tableName":"incident","hasPassword":true}}`
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	data := &OutboundIntegrationModel{}

	mapOutboundIntegrationResponseToDataSource(context.Background(), &response, data)

	if data.WebhookSettings == nil || data.WebhookSettings.Template.ValueString() != "returned" || data.WebhookSettings.SigningMethod.ValueString() != "HMAC_SHA256_AllQuiet" {
		t.Fatal("expected the returned webhook settings")
	}
	if data.ServiceNowSettings == nil || data.ServiceNowSettings.TableName.ValueString() != "incident" {
		t.Fatal("expected the returned ServiceNow settings")
	}
	if !data.WebhookSettings.SigningSecret.IsNull() || !data.ServiceNowSettings.Password.IsNull() {
		t.Error("expected no credential in a data source")
	}
}
