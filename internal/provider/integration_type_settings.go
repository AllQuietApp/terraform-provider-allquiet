package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The settings of the types Checkly, Honeycomb, Netdata and Amazon CloudWatch. Only the webhook secret of Checkly
// is configured; All Quiet fills everything else. The secrets that All Quiet generates for Honeycomb and Netdata are
// never read: All Quiet records reads of one in its audit log, so the state holds only whether they are set.

type ChecklySettingsModel struct {
	WebhookSecret    types.String `tfsdk:"webhook_secret"`
	HasWebhookSecret types.Bool   `tfsdk:"has_webhook_secret"`
}

type HoneycombSettingsModel struct {
	HasSharedSecret types.Bool `tfsdk:"has_shared_secret"`
}

type NetdataSettingsModel struct {
	HasChallengeSecret types.Bool `tfsdk:"has_challenge_secret"`
}

type AmazonCloudWatchSettingsModel struct {
	IsSubscriptionConfirmed types.Bool `tfsdk:"is_subscription_confirmed"`
}

type checklySettings struct {
	WebhookSecret    *string `json:"webhookSecret,omitempty"`
	HasWebhookSecret *bool   `json:"hasWebhookSecret,omitempty"`
}

type honeycombSettingsResponse struct {
	HasSharedSecret *bool `json:"hasSharedSecret,omitempty"`
}

type netdataSettingsResponse struct {
	HasChallengeSecret *bool `json:"hasChallengeSecret,omitempty"`
}

type amazonCloudWatchSettingsResponse struct {
	IsSubscriptionConfirmed *bool `json:"isSubscriptionConfirmed,omitempty"`
}

const integrationTypeSettingsStateNote = " Without the block the state of the resource does not hold it; the data source `allquiet_integration` always does."

func integrationTypeSettingsSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"checkly": schema.SingleNestedAttribute{
			MarkdownDescription: "The settings of an integration of type `Checkly`. All Quiet refuses the block for another type. Without the block Terraform leaves a webhook secret that was set elsewhere as it is.",
			Optional:            true,
			Attributes: map[string]schema.Attribute{
				"webhook_secret": schema.StringAttribute{
					MarkdownDescription: "The webhook secret that Checkly shows for the alert channel. All Quiet uses it to verify what Checkly sends. Write-only: it is never read back from All Quiet. Removing the attribute, or the block, clears a secret that Terraform set. Left out from the start, a secret that was set elsewhere stays.",
					Optional:            true,
					Sensitive:           true,
				},
				"has_webhook_secret": schema.BoolAttribute{
					MarkdownDescription: "Whether All Quiet holds a webhook secret for this integration.",
					Computed:            true,
				},
			},
		},
		"honeycomb": schema.SingleNestedAttribute{
			MarkdownDescription: "What All Quiet holds for an integration of type `Honeycomb`. The block has no arguments: write `honeycomb = {}` to read it." + integrationTypeSettingsStateNote,
			Optional:            true,
			Attributes: map[string]schema.Attribute{
				"has_shared_secret": schema.BoolAttribute{
					MarkdownDescription: "Whether the shared secret that All Quiet generated for this integration is set. Terraform does not read the secret itself, because All Quiet records reads of it in its audit log. Not set for another type.",
					Computed:            true,
				},
			},
		},
		"netdata": schema.SingleNestedAttribute{
			MarkdownDescription: "What All Quiet holds for an integration of type `Netdata`. The block has no arguments: write `netdata = {}` to read it." + integrationTypeSettingsStateNote,
			Optional:            true,
			Attributes: map[string]schema.Attribute{
				"has_challenge_secret": schema.BoolAttribute{
					MarkdownDescription: "Whether the challenge secret that All Quiet generated for this integration is set. Terraform does not read the secret itself, because All Quiet records reads of it in its audit log. Not set for another type.",
					Computed:            true,
				},
			},
		},
		"amazon_cloudwatch": schema.SingleNestedAttribute{
			MarkdownDescription: "What All Quiet holds for an integration of type `AmazonCloudWatch`. The block has no arguments: write `amazon_cloudwatch = {}` to read it." + integrationTypeSettingsStateNote,
			Optional:            true,
			Attributes: map[string]schema.Attribute{
				"is_subscription_confirmed": schema.BoolAttribute{
					MarkdownDescription: "Whether the integration has confirmed a subscription of Amazon SNS. Amazon confirms it after the webhook URL was subscribed to the topic, and the next refresh shows it. Not set for another type.",
					Computed:            true,
				},
			},
		},
	}
}

func integrationStateSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"category": schema.StringAttribute{
			MarkdownDescription: "The category of the integration's type, for example `CallRoutingNumber`. Not set for a type without category.",
			Computed:            true,
		},
		"read_only": schema.BoolAttribute{
			MarkdownDescription: "`true` for an integration that All Quiet manages. It cannot be changed or deleted.",
			Computed:            true,
		},
		"supports_payload_mapping": schema.BoolAttribute{
			MarkdownDescription: "Whether the integration has an attribute mapping with at least one attribute. A mapping that `allquiet_integration_mapping` applies shows here with the next refresh.",
			Computed:            true,
		},
	}
}

func mapChecklyCreateRequest(plan *ChecklySettingsModel) *checklySettings {
	if plan == nil {
		return nil
	}
	return &checklySettings{WebhookSecret: knownStringPointer(plan.WebhookSecret)}
}

func checklyOf(data *IntegrationModel) *ChecklySettingsModel {
	if data == nil || data.IntegrationSettings == nil {
		return nil
	}
	return data.IntegrationSettings.Checkly
}

// The API keeps a webhook secret that a request leaves out, so one that left the configuration is sent empty.
func clearChecklyWebhookSecretMissingInPlan(request *integrationCreateRequest, plan *IntegrationModel, prior *IntegrationModel) {
	stored := checklyOf(prior)
	if stored == nil || !isSuppliedCredential(stored.WebhookSecret) {
		return
	}

	if planned := checklyOf(plan); planned != nil {
		request.IntegrationSettings.Checkly.WebhookSecret = credentialForUpdate(planned.WebhookSecret, stored.WebhookSecret)
		return
	}

	if request.IntegrationSettings == nil {
		request.IntegrationSettings = &integrationSettingsResponse{}
	}
	cleared := clearedCredential
	request.IntegrationSettings.Checkly = &checklySettings{WebhookSecret: &cleared}
}

func hasTypeSettings(settings *IntegrationSettingsModel) bool {
	return settings != nil && (settings.Checkly != nil || settings.Honeycomb != nil || settings.Netdata != nil || settings.AmazonCloudWatch != nil)
}

// withConfiguredTypeSettings fills the blocks that the configuration has. A block of another type than the
// integration's stays, with nothing in it, because the state must hold what the configuration does.
func withConfiguredTypeSettings(mapped *IntegrationSettingsModel, response *integrationSettingsResponse, configured *IntegrationSettingsModel) *IntegrationSettingsModel {
	if !hasTypeSettings(configured) {
		return mapped
	}
	if mapped == nil {
		mapped = &IntegrationSettingsModel{}
	}
	if response == nil {
		response = &integrationSettingsResponse{}
	}

	if configured.Checkly != nil {
		mapped.Checkly = mapChecklyResponseToModel(response.Checkly, configured.Checkly.WebhookSecret)
	}
	if configured.Honeycomb != nil {
		mapped.Honeycomb = mapHoneycombResponseToModel(response.Honeycomb)
	}
	if configured.Netdata != nil {
		mapped.Netdata = mapNetdataResponseToModel(response.Netdata)
	}
	if configured.AmazonCloudWatch != nil {
		mapped.AmazonCloudWatch = mapAmazonCloudWatchResponseToModel(response.AmazonCloudWatch)
	}
	return mapped
}

// withReturnedTypeSettings fills every block that All Quiet returns, for the data source and for an import.
func withReturnedTypeSettings(mapped *IntegrationSettingsModel, response *integrationSettingsResponse) *IntegrationSettingsModel {
	if response == nil || (response.Checkly == nil && response.Honeycomb == nil && response.Netdata == nil && response.AmazonCloudWatch == nil) {
		return mapped
	}
	if mapped == nil {
		mapped = &IntegrationSettingsModel{}
	}

	if response.Checkly != nil {
		mapped.Checkly = mapChecklyResponseToModel(response.Checkly, types.StringNull())
	}
	if response.Honeycomb != nil {
		mapped.Honeycomb = mapHoneycombResponseToModel(response.Honeycomb)
	}
	if response.Netdata != nil {
		mapped.Netdata = mapNetdataResponseToModel(response.Netdata)
	}
	if response.AmazonCloudWatch != nil {
		mapped.AmazonCloudWatch = mapAmazonCloudWatchResponseToModel(response.AmazonCloudWatch)
	}
	return mapped
}

func mapChecklyResponseToModel(response *checklySettings, configuredSecret types.String) *ChecklySettingsModel {
	model := &ChecklySettingsModel{WebhookSecret: configuredSecret, HasWebhookSecret: types.BoolNull()}
	if response != nil {
		model.HasWebhookSecret = types.BoolPointerValue(response.HasWebhookSecret)
	}
	return model
}

func mapHoneycombResponseToModel(response *honeycombSettingsResponse) *HoneycombSettingsModel {
	if response == nil {
		return &HoneycombSettingsModel{HasSharedSecret: types.BoolNull()}
	}
	return &HoneycombSettingsModel{HasSharedSecret: types.BoolPointerValue(response.HasSharedSecret)}
}

func mapNetdataResponseToModel(response *netdataSettingsResponse) *NetdataSettingsModel {
	if response == nil {
		return &NetdataSettingsModel{HasChallengeSecret: types.BoolNull()}
	}
	return &NetdataSettingsModel{HasChallengeSecret: types.BoolPointerValue(response.HasChallengeSecret)}
}

func mapAmazonCloudWatchResponseToModel(response *amazonCloudWatchSettingsResponse) *AmazonCloudWatchSettingsModel {
	if response == nil {
		return &AmazonCloudWatchSettingsModel{IsSubscriptionConfirmed: types.BoolNull()}
	}
	return &AmazonCloudWatchSettingsModel{IsSubscriptionConfirmed: types.BoolPointerValue(response.IsSubscriptionConfirmed)}
}

func dropChecklyWebhookSecretRemovedElsewhere(response *integrationResponse, data *IntegrationModel) {
	stored := checklyOf(data)
	if stored == nil || response.IntegrationSettings == nil || response.IntegrationSettings.Checkly == nil {
		return
	}
	stored.WebhookSecret = credentialAfterRead(stored.WebhookSecret, response.IntegrationSettings.Checkly.HasWebhookSecret)
}

// The state of an import holds the id and nothing else. It gets every settings block All Quiet returns, without
// credentials. Later the state holds one of the type settings blocks only while the configuration does.
func mapIntegrationResponseToState(ctx context.Context, response *integrationResponse, data *IntegrationModel) {
	imported := data.DisplayName.IsNull()
	priorWebhookAuth := data.WebhookAuthentication

	mapIntegrationResponseToModel(ctx, response, data, data.IntegrationSettings)
	if imported {
		data.IntegrationSettings = withReturnedTypeSettings(data.IntegrationSettings, response.IntegrationSettings)
	}
	dropInboundCredentialsRemovedElsewhere(response, data)
	data.WebhookAuthentication = normalizeWebhookAuthenticationInState(data.WebhookAuthentication, priorWebhookAuth, false)
}

// The blocks of integration_settings that leave only the state when they leave the configuration.
var inboundTypeSettingsKeptWithoutABlock = []string{"checkly", "honeycomb", "netdata", "amazon_cloudwatch"}

// Terraform shows a block that the state holds and the configuration does not as removed, which it is only from the
// state: after an import, and after the block was taken out of the configuration. The exception is a Checkly webhook
// secret that Terraform set, which the apply clears.
func (r *Integration) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var stored, configured types.Object
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("integration_settings"), &stored)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("integration_settings"), &configured)...)
	if resp.Diagnostics.HasError() || configured.IsUnknown() {
		return
	}

	for _, block := range inboundTypeSettingsKeptWithoutABlock {
		storedBlock := blockOf(stored, block)
		if storedBlock == nil || blockOf(configured, block) != nil {
			continue
		}
		if secret, ok := storedBlock.Attributes()["webhook_secret"].(types.String); ok && isSuppliedCredential(secret) {
			continue
		}
		resp.Diagnostics.Append(typeSettingsLeaveOnlyTheState(block))
	}
}

func blockOf(settings types.Object, name string) *types.Object {
	if settings.IsNull() || settings.IsUnknown() {
		return nil
	}
	block, ok := settings.Attributes()[name].(types.Object)
	if !ok || block.IsNull() || block.IsUnknown() {
		return nil
	}
	return &block
}

func typeSettingsLeaveOnlyTheState(block string) diag.Diagnostic {
	return diag.NewAttributeWarningDiagnostic(path.Root("integration_settings").AtName(block), "Nothing changes in All Quiet",
		"The configuration has no "+block+" block in integration_settings, so applying removes the block from the Terraform state only. All Quiet keeps what it holds.")
}

// The blocks of integration_settings by the name All Quiet gives them in the list of types.
var integrationSettingsBlockNames = map[string]string{
	"httpMonitoring":   "http_monitoring",
	"heartbeatMonitor": "heartbeat_monitor",
	"cronJobMonitor":   "cronjob_monitor",
	"pingMonitor":      "ping_monitor",
	"email":            "email",
	"twilio":           "twilio",
	"checkly":          "checkly",
	"honeycomb":        "honeycomb",
	"netdata":          "netdata",
	"amazonCloudWatch": "amazon_cloudwatch",
}

// integrationSettingsBlockName returns nothing for a block that this version of the provider does not have.
func integrationSettingsBlockName(returned *string) *string {
	if returned == nil {
		return nil
	}
	name, known := integrationSettingsBlockNames[*returned]
	if !known {
		return nil
	}
	return &name
}

var _ resource.ResourceWithModifyPlan = &Integration{}
