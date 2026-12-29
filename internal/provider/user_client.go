package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

type userResponse struct {
	Id                                    string                                `json:"id"`
	DisplayName                           string                                `json:"displayName"`
	Email                                 string                                `json:"email"`
	UserName                              *string                               `json:"userName"`
	CalendarPublishingSettings            *calendarPublishingSettingsResponse   `json:"calendarPublishingSettings"`
	PhoneNumber                           *string                               `json:"phoneNumber"`
	TimeZoneId                            string                                `json:"timeZoneId"`
	DisableWeeklyIncidentEngagementReport bool                                  `json:"disableWeeklyIncidentEngagementReport"`
	IncidentNotificationSettings          *incidentNotificationSettingsResponse `json:"incidentNotificationSettings"`
	// ALL-3246 begin
	EmailConfirmed     *bool   `json:"emailConfirmed"`
	IsProvisioned      *bool   `json:"isProvisioned"`
	ProvisioningSource *string `json:"provisioningSource"`
	// ALL-3246 end
}

type incidentNotificationSettingsResponse struct {
	ShouldSendSMS bool      `json:"shouldSendSms"`
	DelayInMinSMS int64     `json:"delayInMinSms"`
	SeveritiesSMS *[]string `json:"severitiesSms"`

	ShouldCallVoice bool      `json:"shouldCallVoice"`
	DelayInMinVoice int64     `json:"delayInMinVoice"`
	SeveritiesVoice *[]string `json:"severitiesVoice"`

	ShouldSendPush bool      `json:"shouldSendPush"`
	DelayInMinPush int64     `json:"delayInMinPush"`
	SeveritiesPush *[]string `json:"severitiesPush"`

	ShouldSendEmail bool      `json:"shouldSendEmail"`
	DelayInMinEmail int64     `json:"delayInMinEmail"`
	SeveritiesEmail *[]string `json:"severitiesEmail"`

	DisabledIntentsEmail *[]string `json:"disabledIntentsEmail"`
	DisabledIntentsVoice *[]string `json:"disabledIntentsVoice"`
	DisabledIntentsPush  *[]string `json:"disabledIntentsPush"`
	DisabledIntentsSMS   *[]string `json:"disabledIntentsSMS"`
}

type userCreateRequest struct {
	DisplayName                           string                             `json:"displayName"`
	Email                                 string                             `json:"email"`
	UserName                              *string                            `json:"userName,omitempty"`
	CalendarPublishingSettings            *calendarPublishingSettingsRequest `json:"calendarPublishingSettings,omitempty"`
	TimeZoneId                            string                             `json:"timeZoneId"`
	DisableWeeklyIncidentEngagementReport *bool                              `json:"disableWeeklyIncidentEngagementReport,omitempty"`
}

func mapUserCreateRequest(ctx context.Context, plan *UserModel, diagnostics *diag.Diagnostics) *userCreateRequest {
	request := &userCreateRequest{
		DisplayName:                plan.DisplayName.ValueString(),
		Email:                      plan.Email.ValueString(),
		UserName:                   knownStringPointer(plan.UserName),
		CalendarPublishingSettings: mapCalendarPublishingSettingsRequest(ctx, plan.CalendarPublishingSettings, diagnostics),
		TimeZoneId:                 plan.TimeZoneId.ValueString(),
	}

	if !plan.DisableWeeklyIncidentEngagementReport.IsNull() && !plan.DisableWeeklyIncidentEngagementReport.IsUnknown() {
		value := plan.DisableWeeklyIncidentEngagementReport.ValueBool()
		request.DisableWeeklyIncidentEngagementReport = &value
	}

	return request
}

func (c *AllQuietAPIClient) CreateUserResource(ctx context.Context, data *UserModel, diagnostics *diag.Diagnostics) (*userResponse, error) {
	reqBody := mapUserCreateRequest(ctx, data, diagnostics)

	url := "/user"
	httpResp, err := c.post(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if err := ensureCreateSuccess(httpResp, nil); err != nil {
		return nil, err
	}

	var result userResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) DeleteUserResource(ctx context.Context, id string) error {
	url := fmt.Sprintf("/user/%s", url.PathEscape(id))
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

func (c *AllQuietAPIClient) UpdateUserResource(ctx context.Context, id string, data *UserModel, diagnostics *diag.Diagnostics) (*userResponse, error) {
	reqBody := mapUserCreateRequest(ctx, data, diagnostics)

	url := fmt.Sprintf("/user/%s", url.PathEscape(id))
	httpResp, err := c.put(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result userResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) GetUserResource(ctx context.Context, id string) (*userResponse, error) {
	url := fmt.Sprintf("/user/%s", url.PathEscape(id))
	httpResp, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result userResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}
