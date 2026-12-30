package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type statusPageResponse struct {
	Id                                     string
	OrganizationId                         *string
	PublicUrl                              *string
	PublicLogoUrl                          *string
	PublicLogoDarkModeUrl                  *string
	PublicFaviconUrl                       *string
	DisplayName                            string
	PublicTitle                            string
	PublicDescription                      *string
	Slug                                   *string
	ServiceIds                             *[]string
	PublicCompanyUrl                       *string
	PublicCompanyName                      *string
	PublicSupportUrl                       *string
	PublicSupportEmail                     *string
	HistoryInDays                          int64
	TimeZoneId                             *string
	DisablePublicSubscription              bool
	PublicSeverityMappingMinor             *string
	PublicSeverityMappingWarning           *string
	PublicSeverityMappingCritical          *string
	BannerBackgroundColor                  *string
	BannerBackgroundColorDarkMode          *string
	BannerTextColor                        *string
	BannerTextColorDarkMode                *string
	CustomHostSettings                     *customHostSettingsResponse
	ServiceGroups                          *[]statusPageServiceGroupResponse
	DisablePublicPage                      *bool
	DisablePublicJson                      *bool
	PrivateIpFilter                        *string
	PrivateUserAuthenticationRequired      *bool
	EnableSMSSubscription                  *bool
	BodyBackgroundColor                    *string
	BodyBackgroundColorDarkMode            *string
	SecondaryBackgroundColor               *string
	SecondaryBackgroundColorDarkMode       *string
	PrimaryTextColor                       *string
	PrimaryTextColorDarkMode               *string
	SecondaryTextColor                     *string
	SecondaryTextColorDarkMode             *string
	ButtonBackgroundColor                  *string
	ButtonBackgroundColorDarkMode          *string
	ButtonTextColor                        *string
	ButtonTextColorDarkMode                *string
	DecimalPlaces                          *int64
	PublicDisplayLiveStateOnly             bool
	PublicHideIncidentDetails              bool
	PublicHideMaintenances                 bool
	IsPasswordProtectionPasswordConfigured bool
}

type statusPageServiceGroupResponse struct {
	Id                string
	PublicDisplayName string
	PublicDescription *string
	ServiceIds        *[]string
}

type customHostSettingsResponse struct {
	Status                                 *string
	CnameTarget                            *string
	DnsRecords                             *[]customHostDnsRecordResponse
	Host                                   string                                  `json:"host"`
	CloudFlareCreateCustomHostNameResponse *cloudFlareCreateCustomHostNameResponse `json:"cloudFlareCreateCustomHostNameResponse"`
}

type cloudFlareCreateCustomHostNameResponse struct {
	Errors   *[]cloudFlareResponseInfo           `json:"errors"`
	Messages *[]cloudFlareResponseInfo           `json:"messages"`
	Success  bool                                `json:"success"`
	Result   *createCustomHostNameResponseResult `json:"result"`
}

type cloudFlareResponseInfo struct {
	Code    int     `json:"code"`
	Message *string `json:"message"`
}

type createCustomHostNameResponseResult struct {
	Id                        string                                       `json:"id"`
	Hostname                  string                                       `json:"hostname"`
	Status                    string                                       `json:"status"`
	OwnershipVerification     *customHostSettingsOwnershipVerification     `json:"ownershipVerification"`
	OwnershipVerificationHttp *customHostSettingsOwnershipVerificationHttp `json:"ownershipVerificationHttp"`
	VerificationErrors        *[]string                                    `json:"verificationErrors"`
	Ssl                       *customHostSettingsSsl                       `json:"ssl"`
}

type customHostSettingsOwnershipVerification struct {
	Type  *string `json:"type"`
	Name  *string `json:"name"`
	Value *string `json:"value"`
}

type customHostSettingsOwnershipVerificationHttp struct {
	HttpBody *string `json:"httpBody"`
	HttpUrl  *string `json:"httpUrl"`
}

type customHostSettingsSsl struct {
	Id                *string                                  `json:"id"`
	Method            *string                                  `json:"method"`
	Status            *string                                  `json:"status"`
	ValidationErrors  *[]string                                `json:"validationErrors"`
	ValidationRecords *[]customHostSettingsSslValidationRecord `json:"validationRecords"`
}

type customHostSettingsSslValidationRecord struct {
	Emails   *[]string `json:"emails"`
	HttpBody *string   `json:"httpBody"`
	HttpUrl  *string   `json:"httpUrl"`
	TxtName  *string   `json:"txtName"`
	TxtValue *string   `json:"txtValue"`
}

type statusPageServiceGroupRequest struct {
	Id                *string   `json:"id"`
	PublicDisplayName string    `json:"publicDisplayName"`
	PublicDescription *string   `json:"publicDescription"`
	ServiceIds        *[]string `json:"serviceIds"`
}

type statusPageCreateRequest struct {
	DisplayName                       string                           `json:"displayName"`
	PublicTitle                       string                           `json:"publicTitle"`
	PublicDescription                 *string                          `json:"publicDescription"`
	Slug                              *string                          `json:"slug"`
	ServiceIds                        *[]string                        `json:"serviceIds"`
	PublicCompanyUrl                  *string                          `json:"publicCompanyUrl"`
	PublicCompanyName                 *string                          `json:"publicCompanyName"`
	PublicSupportUrl                  *string                          `json:"publicSupportUrl"`
	PublicSupportEmail                *string                          `json:"publicSupportEmail"`
	HistoryInDays                     int64                            `json:"historyInDays"`
	TimeZoneId                        *string                          `json:"timeZoneId"`
	DisablePublicSubscription         bool                             `json:"disablePublicSubscription"`
	PublicSeverityMappingMinor        *string                          `json:"publicSeverityMappingMinor"`
	PublicSeverityMappingWarning      *string                          `json:"publicSeverityMappingWarning"`
	PublicSeverityMappingCritical     *string                          `json:"publicSeverityMappingCritical"`
	BannerBackgroundColor             *string                          `json:"bannerBackgroundColor"`
	BannerBackgroundColorDarkMode     *string                          `json:"bannerBackgroundColorDarkMode"`
	BannerTextColor                   *string                          `json:"bannerTextColor"`
	BannerTextColorDarkMode           *string                          `json:"bannerTextColorDarkMode"`
	CustomHostSettings                *customHostSettingsRequest       `json:"customHostSettings"`
	ServiceGroups                     *[]statusPageServiceGroupRequest `json:"serviceGroups"`
	DisablePublicPage                 *bool                            `json:"disablePublicPage"`
	DisablePublicJson                 *bool                            `json:"disablePublicJson"`
	PrivateIpFilter                   *string                          `json:"privateIpFilter"`
	PrivateUserAuthenticationRequired *bool                            `json:"privateUserAuthenticationRequired"`
	EnableSMSSubscription             *bool                            `json:"enableSMSSubscription"`
	BodyBackgroundColor               *string                          `json:"bodyBackgroundColor"`
	BodyBackgroundColorDarkMode       *string                          `json:"bodyBackgroundColorDarkMode"`
	SecondaryBackgroundColor          *string                          `json:"secondaryBackgroundColor"`
	SecondaryBackgroundColorDarkMode  *string                          `json:"secondaryBackgroundColorDarkMode"`
	PrimaryTextColor                  *string                          `json:"primaryTextColor"`
	PrimaryTextColorDarkMode          *string                          `json:"primaryTextColorDarkMode"`
	SecondaryTextColor                *string                          `json:"secondaryTextColor"`
	SecondaryTextColorDarkMode        *string                          `json:"secondaryTextColorDarkMode"`
	ButtonBackgroundColor             *string                          `json:"buttonBackgroundColor"`
	ButtonBackgroundColorDarkMode     *string                          `json:"buttonBackgroundColorDarkMode"`
	ButtonTextColor                   *string                          `json:"buttonTextColor"`
	ButtonTextColorDarkMode           *string                          `json:"buttonTextColorDarkMode"`
	DecimalPlaces                     *int64                           `json:"decimalPlaces"`
	PublicDisplayLiveStateOnly        bool                             `json:"publicDisplayLiveStateOnly"`
	PublicHideIncidentDetails         bool                             `json:"publicHideIncidentDetails"`
	PublicHideMaintenances            bool                             `json:"publicHideMaintenances"`
	PasswordProtectionPassword        *string                          `json:"passwordProtectionPassword,omitempty"`
}

type customHostSettingsRequest struct {
	Host string `json:"host"`
}

func mapStatusPageCreateRequest(plan *StatusPageModel) *statusPageCreateRequest {
	return &statusPageCreateRequest{
		DisplayName:                       plan.DisplayName.ValueString(),
		PublicTitle:                       plan.PublicTitle.ValueString(),
		PublicDescription:                 plan.PublicDescription.ValueStringPointer(),
		Slug:                              plan.Slug.ValueStringPointer(),
		ServiceIds:                        ListToStringArray(plan.Services),
		PublicCompanyUrl:                  plan.PublicCompanyUrl.ValueStringPointer(),
		PublicCompanyName:                 plan.PublicCompanyName.ValueStringPointer(),
		PublicSupportUrl:                  plan.PublicSupportUrl.ValueStringPointer(),
		PublicSupportEmail:                plan.PublicSupportEmail.ValueStringPointer(),
		HistoryInDays:                     plan.HistoryInDays.ValueInt64(),
		TimeZoneId:                        plan.TimeZoneId.ValueStringPointer(),
		DisablePublicSubscription:         plan.DisablePublicSubscription.ValueBool(),
		PublicSeverityMappingMinor:        plan.PublicSeverityMappingMinor.ValueStringPointer(),
		PublicSeverityMappingWarning:      plan.PublicSeverityMappingWarning.ValueStringPointer(),
		PublicSeverityMappingCritical:     plan.PublicSeverityMappingCritical.ValueStringPointer(),
		BannerBackgroundColor:             plan.BannerBackgroundColor.ValueStringPointer(),
		BannerBackgroundColorDarkMode:     plan.BannerBackgroundColorDarkMode.ValueStringPointer(),
		BannerTextColor:                   plan.BannerTextColor.ValueStringPointer(),
		BannerTextColorDarkMode:           plan.BannerTextColorDarkMode.ValueStringPointer(),
		CustomHostSettings:                mapCustomHostSettingsRequestToModel(plan.CustomHostSettings),
		ServiceGroups:                     mapStatusPageServiceGroupsRequestToModel(plan.ServiceGroups),
		DisablePublicPage:                 plan.DisablePublicPage.ValueBoolPointer(),
		DisablePublicJson:                 plan.DisablePublicJson.ValueBoolPointer(),
		PrivateIpFilter:                   plan.PrivateIpFilter.ValueStringPointer(),
		PrivateUserAuthenticationRequired: plan.PrivateUserAuthenticationRequired.ValueBoolPointer(),
		EnableSMSSubscription:             plan.EnableSMSSubscription.ValueBoolPointer(),
		BodyBackgroundColor:               plan.BodyBackgroundColor.ValueStringPointer(),
		BodyBackgroundColorDarkMode:       plan.BodyBackgroundColorDarkMode.ValueStringPointer(),
		SecondaryBackgroundColor:          plan.SecondaryBackgroundColor.ValueStringPointer(),
		SecondaryBackgroundColorDarkMode:  plan.SecondaryBackgroundColorDarkMode.ValueStringPointer(),
		PrimaryTextColor:                  plan.PrimaryTextColor.ValueStringPointer(),
		PrimaryTextColorDarkMode:          plan.PrimaryTextColorDarkMode.ValueStringPointer(),
		SecondaryTextColor:                plan.SecondaryTextColor.ValueStringPointer(),
		SecondaryTextColorDarkMode:        plan.SecondaryTextColorDarkMode.ValueStringPointer(),
		ButtonBackgroundColor:             plan.ButtonBackgroundColor.ValueStringPointer(),
		ButtonBackgroundColorDarkMode:     plan.ButtonBackgroundColorDarkMode.ValueStringPointer(),
		ButtonTextColor:                   plan.ButtonTextColor.ValueStringPointer(),
		ButtonTextColorDarkMode:           plan.ButtonTextColorDarkMode.ValueStringPointer(),
		DecimalPlaces:                     plan.DecimalPlaces.ValueInt64Pointer(),
		PublicDisplayLiveStateOnly:        plan.PublicDisplayLiveStateOnly.ValueBool(),
		PublicHideIncidentDetails:         plan.PublicHideIncidentDetails.ValueBool(),
		PublicHideMaintenances:            plan.PublicHideMaintenances.ValueBool(),
		PasswordProtectionPassword:        passwordProtectionPasswordForAPI(plan),
	}
}

func passwordProtectionPasswordForAPI(plan *StatusPageModel) *string {
	if plan.PasswordProtectionPassword.IsNull() || plan.PasswordProtectionPassword.IsUnknown() {
		return nil
	}
	s := plan.PasswordProtectionPassword.ValueString()
	return &s
}

func mapStatusPageServiceGroupsRequestToModel(plan *[]StatusPageServiceGroupModel) *[]statusPageServiceGroupRequest {

	if plan == nil {
		return nil
	}

	serviceGroups := make([]statusPageServiceGroupRequest, len(*plan))
	for i, serviceGroup := range *plan {
		// Only include ID if it's not empty and not unknown
		var id *string
		if !serviceGroup.Id.IsNull() && !serviceGroup.Id.IsUnknown() && serviceGroup.Id.ValueString() != "" {
			id = serviceGroup.Id.ValueStringPointer()
		}

		serviceGroups[i] = statusPageServiceGroupRequest{
			Id:                id,
			PublicDisplayName: serviceGroup.PublicDisplayName.ValueString(),
			PublicDescription: serviceGroup.PublicDescription.ValueStringPointer(),
			ServiceIds:        ListToStringArray(serviceGroup.Services),
		}
	}
	return &serviceGroups
}

func mapCustomHostSettingsRequestToModel(request *CustomHostSettings) *customHostSettingsRequest {
	if request == nil {
		return nil
	}

	return &customHostSettingsRequest{
		Host: request.Host.ValueString(),
	}
}

func (c *AllQuietAPIClient) CreateStatusPageResource(ctx context.Context, data *StatusPageModel) (*statusPageResponse, error) {
	reqBody := mapStatusPageCreateRequest(data)

	url := "/status-page"
	httpResp, err := c.post(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if err := ensureCreateSuccess(httpResp, nil); err != nil {
		return nil, err
	}

	var result statusPageResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) DeleteStatusPageResource(ctx context.Context, id string) error {
	url := fmt.Sprintf("/status-page/%s", url.PathEscape(id))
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

func (c *AllQuietAPIClient) UpdateStatusPageResource(ctx context.Context, id string, data *StatusPageModel) (*statusPageResponse, error) {
	reqBody := mapStatusPageCreateRequest(data)

	url := fmt.Sprintf("/status-page/%s", url.PathEscape(id))
	httpResp, err := c.put(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result statusPageResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) GetStatusPageResource(ctx context.Context, id string) (*statusPageResponse, error) {
	url := fmt.Sprintf("/status-page/%s", url.PathEscape(id))
	httpResp, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result statusPageResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}
