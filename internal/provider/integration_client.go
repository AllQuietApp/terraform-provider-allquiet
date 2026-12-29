package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

type integrationResponse struct {
	Id                     string                                `json:"id"`
	DisplayName            string                                `json:"displayName"`
	TeamId                 string                                `json:"teamId"`
	Labels                 *[]string                             `json:"labels"`
	IsMuted                bool                                  `json:"isMuted"`
	IsInMaintenance        bool                                  `json:"isInMaintenance"`
	Type                   string                                `json:"type"`
	WebhookUrl             *string                               `json:"webhookUrl"`
	SnoozeSettings         *snoozeSettingsResponse               `json:"snoozeSettings"`
	NoiseLimitInSeconds    *int64                                `json:"noiseLimitInSeconds"`
	WebhookAuthentication  *webhookAuthenticationResponse        `json:"webhookAuthentication"`
	IntegrationSettings    *integrationSettingsResponse          `json:"integrationSettings"`
	Category               *string                               `json:"category"`
	ReadOnly               *bool                                 `json:"readOnly"`
	CreatedAt              *string                               `json:"createdAt"`
	UpdatedAt              *string                               `json:"updatedAt"`
	IsPaused               *bool                                 `json:"isPaused"`
	MaintenanceStatus      *integrationMaintenanceStatusResponse `json:"maintenanceStatus"`
	IsCurrentlySnoozed     *bool                                 `json:"isCurrentlySnoozed"`
	SupportsPayloadMapping *bool                                 `json:"supportsPayloadMapping"`
}

type integrationMaintenanceStatusResponse struct {
	IsInMaintenance             *bool     `json:"isInMaintenance"`
	IsMuted                     *bool     `json:"isMuted"`
	CurrentMaintenanceWindowIds *[]string `json:"currentMaintenanceWindowIds"`
}

type integrationCreateRequest struct {
	DisplayName           string                         `json:"displayName"`
	TeamId                string                         `json:"teamId"`
	Labels                *[]string                      `json:"labels,omitempty"`
	IsMuted               bool                           `json:"isMuted"`
	IsInMaintenance       bool                           `json:"isInMaintenance"`
	Type                  string                         `json:"type"`
	SnoozeSettings        *snoozeSettingsResponse        `json:"snoozeSettings"`
	NoiseLimitInSeconds   *int64                         `json:"noiseLimitInSeconds"`
	WebhookAuthentication *webhookAuthenticationResponse `json:"webhookAuthentication"`
	IntegrationSettings   *integrationSettingsResponse   `json:"integrationSettings"`
}

type webhookAuthenticationResponse struct {
	Type            string                               `json:"type"`
	PrivateIpFilter *string                              `json:"privateIpFilter"`
	Bearer          *webhookAuthenticationBearerResponse `json:"bearer"`
}

type webhookAuthenticationBearerResponse struct {
	Token    string `json:"token"`
	HasToken *bool  `json:"hasToken,omitempty"`
}

type integrationSettingsResponse struct {
	HttpMonitoring   *httpMonitoringResponse           `json:"httpMonitoring"`
	HeartbeatMonitor *heartbeatMonitorResponse         `json:"heartbeatMonitor"`
	CronjobMonitor   *cronjobMonitorResponse           `json:"cronjobMonitor"`
	PingMonitor      *pingMonitorResponse              `json:"pingMonitor"`
	Email            *emailResponse                    `json:"email"`
	Twilio           *twilioSettingsResponse           `json:"twilio"`
	Checkly          *checklySettings                  `json:"checkly,omitempty"`
	Honeycomb        *honeycombSettingsResponse        `json:"honeycomb,omitempty"`
	Netdata          *netdataSettingsResponse          `json:"netdata,omitempty"`
	AmazonCloudWatch *amazonCloudWatchSettingsResponse `json:"amazonCloudWatch,omitempty"`
}

type emailResponse struct {
	Aliases      *[]string `json:"aliases,omitempty"`
	EmailAddress string    `json:"emailAddress"`
}

type pingMonitorResponse struct {
	Host                  string `json:"host"`
	TimeoutInMilliseconds int64  `json:"timeoutInMilliseconds"`
	MaxRetries            int64  `json:"maxRetries"`
	IntervalInSeconds     int64  `json:"intervalInSeconds"`
	SeverityDegraded      string `json:"severityDegraded"`
	SeverityDown          string `json:"severityDown"`
	IsPaused              bool   `json:"isPaused"`
}

type heartbeatMonitorResponse struct {
	IntervalInSec    int64  `json:"intervalInSec"`
	GracePeriodInSec int64  `json:"gracePeriodInSec"`
	Severity         string `json:"severity"`
}

type cronjobMonitorResponse struct {
	CronExpression   string  `json:"cronExpression"`
	GracePeriodInSec int64   `json:"gracePeriodInSec"`
	Severity         string  `json:"severity"`
	TimeZoneId       *string `json:"timeZoneId"`
}

type httpMonitoringResponse struct {
	Url                                string             `json:"url"`
	Method                             string             `json:"method"`
	TimeoutInMilliseconds              int64              `json:"timeoutInMilliseconds"`
	MaxRetries                         int64              `json:"maxRetries"`
	IntervalInSeconds                  int64              `json:"intervalInSeconds"`
	AuthenticationType                 *string            `json:"authenticationType"`
	BasicAuthenticationUsername        *string            `json:"basicAuthenticationUsername"`
	BasicAuthenticationPassword        *string            `json:"basicAuthenticationPassword"`
	BearerAuthenticationToken          *string            `json:"bearerAuthenticationToken"`
	HasBasicAuthenticationPassword     *bool              `json:"hasBasicAuthenticationPassword,omitempty"`
	HasBearerAuthenticationToken       *bool              `json:"hasBearerAuthenticationToken,omitempty"`
	Headers                            *map[string]string `json:"headers"`
	Body                               *string            `json:"body"`
	IsPaused                           bool               `json:"isPaused"`
	ContentTest                        *string            `json:"contentTest"`
	ContentTestMode                    *string            `json:"contentTestMode"`
	SSLCertificateMaxAgeInDaysDegraded *int64             `json:"sslCertificateMaxAgeInDaysDegraded"`
	SSLCertificateMaxAgeInDaysDown     *int64             `json:"sslCertificateMaxAgeInDaysDown"`
	SeverityDegraded                   *string            `json:"severityDegraded"`
	SeverityDown                       *string            `json:"severityDown"`
	OverrideAcceptedStatusCodes        *[]int             `json:"overrideAcceptedStatusCodes"`
	IgnoreNonHttpErrors                bool               `json:"ignoreNonHttpErrors"`
	DisableFollowRedirect              bool               `json:"disableFollowRedirect"`
	LogResponseBody                    bool               `json:"logResponseBody"`
}

type snoozeSettingsResponse struct {
	SnoozeWindowInMinutes *int64                  `json:"snoozeWindowInMinutes"`
	Filters               *[]snoozeFilterResponse `json:"filters"`
}

type snoozeFilterResponse struct {
	SelectedDays               *[]string `json:"selectedDays"`
	From                       *string   `json:"from"`
	Until                      *string   `json:"until"`
	SnoozeWindowInMinutes      *int64    `json:"snoozeWindowInMinutes"`
	SnoozeUntilAbsolute        *string   `json:"snoozeUntilAbsolute"`
	SnoozeUntilWeekdayAbsolute *string   `json:"snoozeUntilWeekdayAbsolute"`
}

func mapIntegrationCreateRequest(plan *IntegrationModel) *integrationCreateRequest {
	return &integrationCreateRequest{
		DisplayName:           plan.DisplayName.ValueString(),
		TeamId:                plan.TeamId.ValueString(),
		Labels:                ListToStringArray(plan.Labels),
		IsMuted:               plan.IsMuted.ValueBool(),
		IsInMaintenance:       plan.IsInMaintenance.ValueBool(),
		Type:                  plan.Type.ValueString(),
		SnoozeSettings:        mapSnoozeSettingsCreateRequest(plan.SnoozeSettings),
		NoiseLimitInSeconds:   plan.NoiseLimitInSeconds.ValueInt64Pointer(),
		WebhookAuthentication: mapWebhookAuthenticationCreateRequest(plan.WebhookAuthentication),
		IntegrationSettings:   mapIntegrationSettingsCreateRequest(plan.IntegrationSettings),
	}
}

func mapIntegrationUpdateRequest(plan *IntegrationModel, priorState *IntegrationModel) *integrationCreateRequest {
	request := mapIntegrationCreateRequest(plan)
	var priorWebhookAuth *WebhookAuthenticationModel
	if priorState != nil {
		priorWebhookAuth = priorState.WebhookAuthentication
	}
	request.WebhookAuthentication = mapWebhookAuthenticationUpdateRequest(plan.WebhookAuthentication, priorWebhookAuth)
	if priorState != nil {
		clearInboundCredentialsMissingInPlan(request, plan, priorState)
	}
	return request
}

func mapWebhookAuthenticationUpdateRequest(plan *WebhookAuthenticationModel, prior *WebhookAuthenticationModel) *webhookAuthenticationResponse {
	if plan != nil {
		return mapWebhookAuthenticationCreateRequest(plan)
	}
	if prior != nil {
		return &webhookAuthenticationResponse{Type: "none"}
	}
	return nil
}

func mapIntegrationSettingsCreateRequest(plan *IntegrationSettingsModel) *integrationSettingsResponse {
	if plan == nil {
		return nil
	}

	return &integrationSettingsResponse{
		HttpMonitoring:   mapHttpMonitoringCreateRequest(plan.HttpMonitoring),
		HeartbeatMonitor: mapHeartbeatMonitorCreateRequest(plan.HeartbeatMonitor),
		CronjobMonitor:   mapCronjobMonitorCreateRequest(plan.CronjobMonitor),
		PingMonitor:      mapPingMonitorCreateRequest(plan.PingMonitor),
		Email:            mapEmailCreateRequest(plan.Email),
		Twilio:           mapTwilioCreateRequest(plan.Twilio),
		Checkly:          mapChecklyCreateRequest(plan.Checkly),
	}
}

func mapEmailCreateRequest(plan *EmailSettingsModel) *emailResponse {
	if plan == nil {
		return nil
	}

	var aliases *[]string
	if !plan.Aliases.IsNull() && !plan.Aliases.IsUnknown() {
		aliases = ListToStringArray(plan.Aliases)
	}

	return &emailResponse{
		Aliases: aliases,
	}
}

func mapPingMonitorCreateRequest(plan *PingMonitorModel) *pingMonitorResponse {
	if plan == nil {
		return nil
	}

	return &pingMonitorResponse{
		Host:                  plan.Host.ValueString(),
		TimeoutInMilliseconds: plan.TimeoutInMilliseconds.ValueInt64(),
		IntervalInSeconds:     plan.IntervalInSeconds.ValueInt64(),
		MaxRetries:            plan.MaxRetries.ValueInt64(),
		SeverityDegraded:      plan.SeverityDegraded.ValueString(),
		SeverityDown:          plan.SeverityDown.ValueString(),
		IsPaused:              plan.IsPaused.ValueBool(),
	}
}

func mapHeartbeatMonitorCreateRequest(plan *HeartbeatMonitorModel) *heartbeatMonitorResponse {

	if plan == nil {
		return nil
	}

	return &heartbeatMonitorResponse{
		IntervalInSec:    plan.IntervalInSec.ValueInt64(),
		GracePeriodInSec: plan.GracePeriodInSec.ValueInt64(),
		Severity:         plan.Severity.ValueString(),
	}
}

func mapCronjobMonitorCreateRequest(plan *CronjobMonitorModel) *cronjobMonitorResponse {

	if plan == nil {
		return nil
	}

	return &cronjobMonitorResponse{
		CronExpression:   plan.CronExpression.ValueString(),
		GracePeriodInSec: plan.GracePeriodInSec.ValueInt64(),
		Severity:         plan.Severity.ValueString(),
		TimeZoneId:       plan.TimeZoneId.ValueStringPointer(),
	}
}

func listInt64ToIntSlice(list types.List) *[]int {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}
	elems := list.Elements()
	if len(elems) == 0 {
		return nil
	}
	result := make([]int, len(elems))
	for i, item := range elems {
		if v, ok := item.(types.Int64); ok && !v.IsNull() && !v.IsUnknown() {
			result[i] = int(v.ValueInt64())
		}
	}
	return &result
}

func mapHttpMonitoringCreateRequest(plan *HttpMonitoringModel) *httpMonitoringResponse {
	if plan == nil {
		return nil
	}

	return &httpMonitoringResponse{
		Url:                                plan.Url.ValueString(),
		Method:                             plan.Method.ValueString(),
		TimeoutInMilliseconds:              plan.TimeoutInMilliseconds.ValueInt64(),
		MaxRetries:                         plan.MaxRetries.ValueInt64(),
		IntervalInSeconds:                  plan.IntervalInSeconds.ValueInt64(),
		AuthenticationType:                 plan.AuthenticationType.ValueStringPointer(),
		BasicAuthenticationUsername:        plan.BasicAuthenticationUsername.ValueStringPointer(),
		BasicAuthenticationPassword:        plan.BasicAuthenticationPassword.ValueStringPointer(),
		BearerAuthenticationToken:          plan.BearerAuthenticationToken.ValueStringPointer(),
		Headers:                            mapHeadersCreateRequest(plan.Headers),
		Body:                               plan.Body.ValueStringPointer(),
		IsPaused:                           plan.IsPaused.ValueBool(),
		ContentTest:                        plan.ContentTest.ValueStringPointer(),
		ContentTestMode:                    plan.ContentTestMode.ValueStringPointer(),
		SSLCertificateMaxAgeInDaysDegraded: plan.SSLCertificateMaxAgeInDaysDegraded.ValueInt64Pointer(),
		SSLCertificateMaxAgeInDaysDown:     plan.SSLCertificateMaxAgeInDaysDown.ValueInt64Pointer(),
		SeverityDegraded:                   plan.SeverityDegraded.ValueStringPointer(),
		SeverityDown:                       plan.SeverityDown.ValueStringPointer(),
		OverrideAcceptedStatusCodes:        listInt64ToIntSlice(plan.OverrideAcceptedStatusCodes),
		IgnoreNonHttpErrors:                plan.IgnoreNonHttpErrors.ValueBool(),
		DisableFollowRedirect:              plan.DisableFollowRedirect.ValueBool(),
		LogResponseBody:                    plan.LogResponseBody.ValueBool(),
	}
}

func mapHeadersCreateRequest(plan types.Map) *map[string]string {
	if plan.IsNull() || plan.IsUnknown() {
		return nil
	}

	headers := make(map[string]string)
	for k, v := range plan.Elements() {
		if v.IsNull() || v.IsUnknown() {
			continue
		}
		str, ok := v.(types.String)
		if !ok {
			continue
		}
		headers[k] = str.ValueString()
	}

	return &headers
}

func mapWebhookAuthenticationCreateRequest(plan *WebhookAuthenticationModel) *webhookAuthenticationResponse {
	if plan == nil {
		return nil
	}

	return &webhookAuthenticationResponse{
		Type:            plan.Type.ValueString(),
		PrivateIpFilter: plan.PrivateIpFilter.ValueStringPointer(),
		Bearer:          mapWebhookAuthenticationBearerCreateRequest(plan.Bearer),
	}
}

func mapWebhookAuthenticationBearerCreateRequest(plan *BearerModel) *webhookAuthenticationBearerResponse {
	if plan == nil {
		return nil
	}

	return &webhookAuthenticationBearerResponse{
		Token: plan.Token.ValueString(),
	}
}

func mapSnoozeSettingsCreateRequest(plan *SnoozeSettingsModel) *snoozeSettingsResponse {
	if plan == nil {
		return nil
	}

	return &snoozeSettingsResponse{
		SnoozeWindowInMinutes: plan.SnoozeWindowInMinutes.ValueInt64Pointer(),
		Filters:               mapSnoozeFiltersCreateRequest(plan.Filters),
	}
}

func mapSnoozeFiltersCreateRequest(plan *[]SnoozeFilterModel) *[]snoozeFilterResponse {
	if plan == nil {
		return nil
	}

	filters := make([]snoozeFilterResponse, len(*plan))
	for i, filter := range *plan {
		filters[i] = *mapSnoozeFilterCreateRequest(&filter)
	}
	return &filters
}

func mapSnoozeFilterCreateRequest(plan *SnoozeFilterModel) *snoozeFilterResponse {
	if plan == nil {
		return nil
	}

	return &snoozeFilterResponse{
		SelectedDays:               ListToStringArray(plan.SelectedDays),
		From:                       plan.From.ValueStringPointer(),
		Until:                      plan.Until.ValueStringPointer(),
		SnoozeWindowInMinutes:      plan.SnoozeWindowInMinutes.ValueInt64Pointer(),
		SnoozeUntilAbsolute:        plan.SnoozeUntilAbsolute.ValueStringPointer(),
		SnoozeUntilWeekdayAbsolute: plan.SnoozeUntilWeekdayAbsolute.ValueStringPointer(),
	}
}

func (c *AllQuietAPIClient) CreateIntegrationResource(ctx context.Context, plan *IntegrationModel) (*integrationResponse, error) {
	request := &integrationCreateRequest{
		DisplayName:           plan.DisplayName.ValueString(),
		TeamId:                plan.TeamId.ValueString(),
		Labels:                ListToStringArray(plan.Labels),
		IsMuted:               plan.IsMuted.ValueBool(),
		IsInMaintenance:       plan.IsInMaintenance.ValueBool(),
		Type:                  plan.Type.ValueString(),
		SnoozeSettings:        mapSnoozeSettingsCreateRequest(plan.SnoozeSettings),
		NoiseLimitInSeconds:   plan.NoiseLimitInSeconds.ValueInt64Pointer(),
		WebhookAuthentication: mapWebhookAuthenticationCreateRequest(plan.WebhookAuthentication),
		IntegrationSettings:   mapIntegrationSettingsCreateRequest(plan.IntegrationSettings),
	}

	url := "/inbound-integration"
	httpResp, err := c.post(ctx, url, request)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if err := ensureCreateSuccess(httpResp, request); err != nil {
		return nil, err
	}

	var result integrationResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) DeleteIntegrationResource(ctx context.Context, id string) error {
	url := fmt.Sprintf("/inbound-integration/%s", url.PathEscape(id))
	httpResp, err := c.delete(ctx, url)
	if err != nil {
		return err
	}
	defer httpResp.Body.Close()

	if err := ensureDeleteSuccess(httpResp); err != nil {
		return err
	}

	return nil
}

func (c *AllQuietAPIClient) UpdateIntegrationResource(ctx context.Context, id string, plan *IntegrationModel, priorState *IntegrationModel) (*integrationResponse, error) {
	reqBody := mapIntegrationUpdateRequest(plan, priorState)

	url := fmt.Sprintf("/inbound-integration/%s", url.PathEscape(id))
	httpResp, err := c.put(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, reqBody)
	}

	var result integrationResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) GetIntegrationResource(ctx context.Context, id string) (*integrationResponse, error) {
	url := fmt.Sprintf("/inbound-integration/%s", url.PathEscape(id))
	httpResp, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result integrationResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}
