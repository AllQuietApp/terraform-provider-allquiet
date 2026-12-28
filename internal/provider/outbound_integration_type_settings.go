// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var webhookSigningMethods = []string{"HMAC_SHA256_AllQuiet", "HMAC_SHA256_AwsDevOpsAgent"}

type WebhookSettings struct {
	Template      types.String `tfsdk:"template"`
	Model         types.String `tfsdk:"model"`
	SigningMethod types.String `tfsdk:"signing_method"`
	SigningSecret types.String `tfsdk:"signing_secret"`
}

type webhookSettings struct {
	Template         *string `json:"template"`
	Model            *string `json:"model"`
	SigningMethod    *string `json:"signingMethod"`
	SigningSecret    *string `json:"signingSecret"`
	HasSigningSecret *bool   `json:"hasSigningSecret,omitempty"`
}

type ServiceNowSettings struct {
	InstanceUrl                   types.String `tfsdk:"instance_url"`
	Username                      types.String `tfsdk:"username"`
	Password                      types.String `tfsdk:"password"`
	TableName                     types.String `tfsdk:"table_name"`
	StateFieldName                types.String `tfsdk:"state_field_name"`
	CloseCodeFieldName            types.String `tfsdk:"close_code_field_name"`
	CloseNotesFieldName           types.String `tfsdk:"close_notes_field_name"`
	IssueUpdateResolvedState      types.String `tfsdk:"issue_update_resolved_state"`
	IssueUpdateOpenState          types.String `tfsdk:"issue_update_open_state"`
	IssueUpdateResolvedCloseCode  types.String `tfsdk:"issue_update_resolved_close_code"`
	IssueUpdateResolvedCloseNotes types.String `tfsdk:"issue_update_resolved_close_notes"`
	SeverityFieldName             types.String `tfsdk:"severity_field_name"`
	SeverityForCritical           types.String `tfsdk:"severity_for_critical"`
	SeverityForWarning            types.String `tfsdk:"severity_for_warning"`
	SeverityForMinor              types.String `tfsdk:"severity_for_minor"`
	SecondarySeverityFieldName    types.String `tfsdk:"secondary_severity_field_name"`
	SecondarySeverityForCritical  types.String `tfsdk:"secondary_severity_for_critical"`
	SecondarySeverityForWarning   types.String `tfsdk:"secondary_severity_for_warning"`
	SecondarySeverityForMinor     types.String `tfsdk:"secondary_severity_for_minor"`
}

type serviceNowSettings struct {
	InstanceUrl                   *string `json:"instanceUrl"`
	Username                      *string `json:"username"`
	Password                      *string `json:"password,omitempty"`
	HasPassword                   *bool   `json:"hasPassword,omitempty"`
	TableName                     *string `json:"tableName"`
	StateFieldName                *string `json:"stateFieldName"`
	CloseCodeFieldName            *string `json:"closeCodeFieldName"`
	CloseNotesFieldName           *string `json:"closeNotesFieldName"`
	IssueUpdateResolvedState      *string `json:"issueUpdateResolvedState"`
	IssueUpdateOpenState          *string `json:"issueUpdateOpenState"`
	IssueUpdateResolvedCloseCode  *string `json:"issueUpdateResolvedCloseCode"`
	IssueUpdateResolvedCloseNotes *string `json:"issueUpdateResolvedCloseNotes"`
	SeverityFieldName             *string `json:"severityFieldName"`
	SeverityForCritical           *string `json:"severityForCritical"`
	SeverityForWarning            *string `json:"severityForWarning"`
	SeverityForMinor              *string `json:"severityForMinor"`
	SecondarySeverityFieldName    *string `json:"secondarySeverityFieldName"`
	SecondarySeverityForCritical  *string `json:"secondarySeverityForCritical"`
	SecondarySeverityForWarning   *string `json:"secondarySeverityForWarning"`
	SecondarySeverityForMinor     *string `json:"secondarySeverityForMinor"`
}

func webhookSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "The request a webhook integration sends. Only applicable when type is 'Webhook'. Without this block Terraform leaves the settings as they are in All Quiet; removing the block does not reset them. An import reads the settings into the state, so the first plan after it shows what your configuration changes or removes; without the block that plan removes them from the state only.",
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"template": schema.StringAttribute{
				MarkdownDescription: "Handlebars template that renders the request as JSON: `method`, `url`, and optionally `headers` and `body`. All Quiet refuses a template that renders no request with `model`.",
				Required:            true,
			},
			"model": schema.StringAttribute{
				MarkdownDescription: "A sample incident as JSON text, with only fields an incident has in a webhook (for example `id`, `title`, `url`, `attributes`). The template is validated with it, and the web app shows it as the preview.",
				Required:            true,
			},
			"signing_method": schema.StringAttribute{
				MarkdownDescription: "How requests are signed. Possible values are: " + strings.Join(webhookSigningMethods, ", ") + ". Without it requests are not signed and a stored signing secret is removed.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.OneOf(webhookSigningMethods...)},
			},
			"signing_secret": schema.StringAttribute{
				MarkdownDescription: "The secret requests are signed with. Write-only: it is never read back from All Quiet. Removing the attribute clears it.",
				Optional:            true,
				Sensitive:           true,
			},
		},
	}
}

func serviceNowFieldWithDefault(description string, defaultValue string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description + " Defaults to `" + defaultValue + "`.",
		Optional:            true,
		Computed:            true,
		Default:             stringdefault.StaticString(defaultValue),
	}
}

func serviceNowField(description string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Optional: true}
}

func serviceNowSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Connection and field mapping of a ServiceNow integration. Only applicable when type is 'ServiceNow'. Without this block Terraform leaves the settings as they are in All Quiet; removing the block does not reset them. An import reads the settings into the state, so the first plan after it shows what your configuration changes or removes; without the block that plan removes them from the state only.",
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"instance_url": serviceNowField("The URL of the ServiceNow instance, for example `https://example.service-now.com`. When instance URL, user name and password are all set, All Quiet checks the connection before it saves. Changing the URL of an integration that has a password needs `password` in the configuration."),
			"username":     serviceNowField("The ServiceNow user All Quiet signs in as."),
			"password": schema.StringAttribute{
				MarkdownDescription: "The password of that user. Write-only: it is never read back from All Quiet. All Quiet keeps the stored password when the attribute is removed; it accepts no empty one.",
				Optional:            true,
				Sensitive:           true,
			},
			"table_name":                        serviceNowFieldWithDefault("The table records are created in.", "incident"),
			"state_field_name":                  serviceNowFieldWithDefault("The field that holds the state of a record.", "state"),
			"close_code_field_name":             serviceNowFieldWithDefault("The field that holds the close code.", "close_code"),
			"close_notes_field_name":            serviceNowFieldWithDefault("The field that holds the close notes.", "close_notes"),
			"issue_update_resolved_state":       serviceNowField("The state value written when the incident is resolved."),
			"issue_update_open_state":           serviceNowField("The state value written when the incident is open again."),
			"issue_update_resolved_close_code":  serviceNowField("The close code written when the incident is resolved."),
			"issue_update_resolved_close_notes": serviceNowField("The close notes written when the incident is resolved."),
			"severity_field_name":               serviceNowFieldWithDefault("The field the severity is written to.", "urgency"),
			"severity_for_critical":             serviceNowField("The value of the severity field for a critical incident."),
			"severity_for_warning":              serviceNowField("The value of the severity field for a warning."),
			"severity_for_minor":                serviceNowField("The value of the severity field for a minor incident."),
			"secondary_severity_field_name":     serviceNowField("A second field the severity is written to, for example `impact`."),
			"secondary_severity_for_critical":   serviceNowField("The value of the second field for a critical incident."),
			"secondary_severity_for_warning":    serviceNowField("The value of the second field for a warning."),
			"secondary_severity_for_minor":      serviceNowField("The value of the second field for a minor incident."),
		},
	}
}

func mapWebhookSettingsToRequest(settings *WebhookSettings) *webhookSettings {
	if settings == nil {
		return nil
	}
	return &webhookSettings{
		Template:      knownStringPointer(settings.Template),
		Model:         knownStringPointer(settings.Model),
		SigningMethod: knownStringPointer(settings.SigningMethod),
		SigningSecret: knownStringPointer(settings.SigningSecret),
	}
}

// The state holds the block only while the configuration does: All Quiet returns the settings of every webhook
// integration, also of one whose configuration never set them.
func mapWebhookSettingsResponseToModel(settings *webhookSettings, prior *WebhookSettings) *WebhookSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &WebhookSettings{
		Template:      returnedOrPrior(settings.Template, prior.Template),
		Model:         returnedOrPrior(settings.Model, prior.Model),
		SigningMethod: types.StringPointerValue(settings.SigningMethod),
		SigningSecret: prior.SigningSecret,
	}
}

func mapServiceNowSettingsToRequest(settings *ServiceNowSettings) *serviceNowSettings {
	if settings == nil {
		return nil
	}
	return &serviceNowSettings{
		InstanceUrl:                   knownStringPointer(settings.InstanceUrl),
		Username:                      knownStringPointer(settings.Username),
		Password:                      knownStringPointer(settings.Password),
		TableName:                     knownStringPointer(settings.TableName),
		StateFieldName:                knownStringPointer(settings.StateFieldName),
		CloseCodeFieldName:            knownStringPointer(settings.CloseCodeFieldName),
		CloseNotesFieldName:           knownStringPointer(settings.CloseNotesFieldName),
		IssueUpdateResolvedState:      knownStringPointer(settings.IssueUpdateResolvedState),
		IssueUpdateOpenState:          knownStringPointer(settings.IssueUpdateOpenState),
		IssueUpdateResolvedCloseCode:  knownStringPointer(settings.IssueUpdateResolvedCloseCode),
		IssueUpdateResolvedCloseNotes: knownStringPointer(settings.IssueUpdateResolvedCloseNotes),
		SeverityFieldName:             knownStringPointer(settings.SeverityFieldName),
		SeverityForCritical:           knownStringPointer(settings.SeverityForCritical),
		SeverityForWarning:            knownStringPointer(settings.SeverityForWarning),
		SeverityForMinor:              knownStringPointer(settings.SeverityForMinor),
		SecondarySeverityFieldName:    knownStringPointer(settings.SecondarySeverityFieldName),
		SecondarySeverityForCritical:  knownStringPointer(settings.SecondarySeverityForCritical),
		SecondarySeverityForWarning:   knownStringPointer(settings.SecondarySeverityForWarning),
		SecondarySeverityForMinor:     knownStringPointer(settings.SecondarySeverityForMinor),
	}
}

func mapServiceNowSettingsResponseToModel(settings *serviceNowSettings, prior *ServiceNowSettings) *ServiceNowSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &ServiceNowSettings{
		InstanceUrl:                   instanceUrlAsConfigured(settings.InstanceUrl, prior.InstanceUrl),
		Username:                      returnedOrPrior(settings.Username, prior.Username),
		Password:                      prior.Password,
		TableName:                     types.StringPointerValue(settings.TableName),
		StateFieldName:                types.StringPointerValue(settings.StateFieldName),
		CloseCodeFieldName:            types.StringPointerValue(settings.CloseCodeFieldName),
		CloseNotesFieldName:           types.StringPointerValue(settings.CloseNotesFieldName),
		IssueUpdateResolvedState:      types.StringPointerValue(settings.IssueUpdateResolvedState),
		IssueUpdateOpenState:          types.StringPointerValue(settings.IssueUpdateOpenState),
		IssueUpdateResolvedCloseCode:  types.StringPointerValue(settings.IssueUpdateResolvedCloseCode),
		IssueUpdateResolvedCloseNotes: types.StringPointerValue(settings.IssueUpdateResolvedCloseNotes),
		SeverityFieldName:             types.StringPointerValue(settings.SeverityFieldName),
		SeverityForCritical:           types.StringPointerValue(settings.SeverityForCritical),
		SeverityForWarning:            types.StringPointerValue(settings.SeverityForWarning),
		SeverityForMinor:              types.StringPointerValue(settings.SeverityForMinor),
		SecondarySeverityFieldName:    types.StringPointerValue(settings.SecondarySeverityFieldName),
		SecondarySeverityForCritical:  types.StringPointerValue(settings.SecondarySeverityForCritical),
		SecondarySeverityForWarning:   types.StringPointerValue(settings.SecondarySeverityForWarning),
		SecondarySeverityForMinor:     types.StringPointerValue(settings.SecondarySeverityForMinor),
	}
}

// A data source and an import have no configuration, so they show the settings All Quiet returns. The credentials
// stay empty.
func mapOutboundIntegrationResponseWithReturnedSettings(ctx context.Context, response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	if response.WebhookSettings != nil {
		data.WebhookSettings = &WebhookSettings{}
	}
	if response.ServiceNowSettings != nil {
		data.ServiceNowSettings = &ServiceNowSettings{}
	}
	showChatSettingsInDataSource(response, data)
	showReturnedDocumentSettings(response, data)
	showTicketSettingsInDataSource(response, data)
	mapOutboundIntegrationResponseToModel(ctx, response, data)
}

// All Quiet returns template, model and user name only to a key that may edit the integration.
func returnedOrPrior(returned *string, prior types.String) types.String {
	if returned == nil {
		return prior
	}
	return types.StringValue(*returned)
}

// All Quiet stores the instance URL without the slash at its end.
func instanceUrlAsConfigured(returned *string, prior types.String) types.String {
	if returned != nil && !prior.IsNull() && !prior.IsUnknown() && strings.TrimRight(strings.TrimSpace(prior.ValueString()), "/") == *returned {
		return prior
	}
	return types.StringPointerValue(returned)
}
