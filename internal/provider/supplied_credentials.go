package provider

import "github.com/hashicorp/terraform-plugin-framework/types"

// Credentials that the customer supplies are write-only: the state holds what the configuration supplied, never what
// the API returned. The API answers with a flag that says whether a credential is set.

const clearedCredential = ""

func isSuppliedCredential(value types.String) bool {
	return !value.IsUnknown() && value.ValueString() != clearedCredential
}

// credentialForUpdate clears a credential that left the configuration. The API keeps one that a request leaves out.
func credentialForUpdate(planned types.String, prior types.String) *string {
	if planned.IsNull() && isSuppliedCredential(prior) {
		cleared := clearedCredential
		return &cleared
	}
	return knownStringPointer(planned)
}

// credentialAfterRead drops a credential that was removed outside Terraform, so that the next plan sets it again.
// An API without the flag cannot tell, and the state stays.
func credentialAfterRead(prior types.String, isSet *bool) types.String {
	if isSet != nil && !*isSet && isSuppliedCredential(prior) {
		return types.StringNull()
	}
	return prior
}

func clearOutboundCredentialsMissingInPlan(request *outboundIntegrationCreateRequest, plan *OutboundIntegrationModel, prior *OutboundIntegrationModel) {
	clearWebhookSigningSecretMissingInPlan(request, plan, prior)
	if prior.MattermostSettings == nil {
		return
	}

	planned := plan.MattermostSettings
	if planned == nil {
		planned = &MattermostSettings{}
	}
	botToken := credentialForUpdate(planned.BotToken, prior.MattermostSettings.BotToken)
	slashCommandToken := credentialForUpdate(planned.SlashCommandToken, prior.MattermostSettings.SlashCommandToken)

	if request.MattermostSettings == nil {
		if botToken == nil && slashCommandToken == nil {
			return
		}
		request.MattermostSettings = &mattermostSettings{}
	}
	request.MattermostSettings.BotToken = botToken
	request.MattermostSettings.SlashCommandToken = slashCommandToken
}

// The webhook settings are sent only as a whole, so a block that left the configuration clears nothing.
func clearWebhookSigningSecretMissingInPlan(request *outboundIntegrationCreateRequest, plan *OutboundIntegrationModel, prior *OutboundIntegrationModel) {
	if request.WebhookSettings == nil || plan.WebhookSettings == nil || prior.WebhookSettings == nil {
		return
	}
	request.WebhookSettings.SigningSecret = credentialForUpdate(plan.WebhookSettings.SigningSecret, prior.WebhookSettings.SigningSecret)
}

func clearInboundCredentialsMissingInPlan(request *integrationCreateRequest, plan *IntegrationModel, prior *IntegrationModel) {
	planned := httpMonitoringOf(plan)
	stored := httpMonitoringOf(prior)
	if planned != nil && stored != nil {
		request.IntegrationSettings.HttpMonitoring.BasicAuthenticationPassword = credentialForUpdate(planned.BasicAuthenticationPassword, stored.BasicAuthenticationPassword)
		request.IntegrationSettings.HttpMonitoring.BearerAuthenticationToken = credentialForUpdate(planned.BearerAuthenticationToken, stored.BearerAuthenticationToken)
	}

	storedToken := webhookBearerTokenOf(prior)
	if request.WebhookAuthentication != nil && request.WebhookAuthentication.Bearer == nil && isSuppliedCredential(storedToken) {
		request.WebhookAuthentication.Bearer = &webhookAuthenticationBearerResponse{Token: clearedCredential}
	}

	clearChecklyWebhookSecretMissingInPlan(request, plan, prior)
}

func dropOutboundCredentialsRemovedElsewhere(response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	if response.WebhookSettings != nil && data.WebhookSettings != nil {
		data.WebhookSettings.SigningSecret = credentialAfterRead(data.WebhookSettings.SigningSecret, response.WebhookSettings.HasSigningSecret)
	}
	if response.ServiceNowSettings != nil && data.ServiceNowSettings != nil {
		data.ServiceNowSettings.Password = credentialAfterRead(data.ServiceNowSettings.Password, response.ServiceNowSettings.HasPassword)
	}
	if response.MattermostSettings == nil || data.MattermostSettings == nil {
		return
	}
	data.MattermostSettings.BotToken = credentialAfterRead(data.MattermostSettings.BotToken, response.MattermostSettings.HasBotToken)
	data.MattermostSettings.SlashCommandToken = credentialAfterRead(data.MattermostSettings.SlashCommandToken, response.MattermostSettings.HasSlashCommandToken)
}

func dropInboundCredentialsRemovedElsewhere(response *integrationResponse, data *IntegrationModel) {
	if monitoring := httpMonitoringOf(data); monitoring != nil && response.IntegrationSettings != nil && response.IntegrationSettings.HttpMonitoring != nil {
		returned := response.IntegrationSettings.HttpMonitoring
		monitoring.BasicAuthenticationPassword = credentialAfterRead(monitoring.BasicAuthenticationPassword, returned.HasBasicAuthenticationPassword)
		monitoring.BearerAuthenticationToken = credentialAfterRead(monitoring.BearerAuthenticationToken, returned.HasBearerAuthenticationToken)
	}

	if response.WebhookAuthentication != nil && response.WebhookAuthentication.Bearer != nil && isSuppliedCredential(webhookBearerTokenOf(data)) {
		if credentialAfterRead(webhookBearerTokenOf(data), response.WebhookAuthentication.Bearer.HasToken).IsNull() {
			data.WebhookAuthentication.Bearer = nil
		}
	}

	dropChecklyWebhookSecretRemovedElsewhere(response, data)
}

func httpMonitoringOf(data *IntegrationModel) *HttpMonitoringModel {
	if data == nil || data.IntegrationSettings == nil {
		return nil
	}
	return data.IntegrationSettings.HttpMonitoring
}

func webhookBearerTokenOf(data *IntegrationModel) types.String {
	if data == nil || data.WebhookAuthentication == nil || data.WebhookAuthentication.Bearer == nil {
		return types.StringNull()
	}
	return data.WebhookAuthentication.Bearer.Token
}
