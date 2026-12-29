package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

type userDataSourceResponse struct {
	Id             string  `json:"id"`
	DisplayName    string  `json:"displayName"`
	Email          string  `json:"email"`
	ScimExternalId string  `json:"scimExternalId"`
	PhoneNumber    *string `json:"phoneNumber"`
	TimeZoneId     *string `json:"timeZoneId"`
	// ALL-3246 begin
	EmailConfirmed     *bool   `json:"emailConfirmed"`
	IsProvisioned      *bool   `json:"isProvisioned"`
	ProvisioningSource *string `json:"provisioningSource"`
	// ALL-3246 end

	NotificationSettings *userOnCallRemindersResponse `json:"notificationSettings"`
}

func (c *AllQuietAPIClient) GetUserDataSource(ctx context.Context, userDataSource *UserDataSourceModel, diagnostics *diag.Diagnostics) (*userDataSourceResponse, error) {

	if userIsLookedUpByDisplayName(userDataSource) {
		return c.findUserByDisplayName(ctx, userDataSource.DisplayName.ValueString())
	}

	url := getUserUrl(userDataSource, diagnostics)
	if url == nil {
		return nil, nil
	}

	httpResp, err := c.get(ctx, *url)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode == http.StatusNotFound {
		return nil, nil
	}

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result userDataSourceResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func userIsLookedUpByDisplayName(userDataSource *UserDataSourceModel) bool {
	return userDataSource.Id.IsNull() && userDataSource.Email.IsNull() && !userDataSource.DisplayName.IsNull()
}

// The search for one user takes an email or a SCIM external id, no display name. The list takes a display name and
// returns every user whose name contains it, so the user with exactly this name is picked here.
func (c *AllQuietAPIClient) findUserByDisplayName(ctx context.Context, displayName string) (*userDataSourceResponse, error) {
	return findOne(ctx, c,
		AddQueryParam("/user/search/list", "displayName", displayName), "users",
		fmt.Sprintf("user with the display name %q", displayName),
		func(user userDataSourceResponse) bool { return user.DisplayName == displayName })
}

func getUserUrl(userDataSource *UserDataSourceModel, diagnostics *diag.Diagnostics) *string {

	if userDataSource.Id.ValueStringPointer() != nil {
		url := fmt.Sprintf("/user/%s", url.PathEscape(userDataSource.Id.ValueString()))
		return &url
	}

	if userDataSource.Email.ValueStringPointer() != nil {
		url := fmt.Sprintf("/user/search?email=%s", url.QueryEscape(userDataSource.Email.ValueString()))
		return &url
	}

	if userDataSource.ScimExternalId.ValueStringPointer() != nil {
		url := fmt.Sprintf("/user/search?scimExternalId=%s", url.QueryEscape(userDataSource.ScimExternalId.ValueString()))
		return &url
	}

	diagnostics.AddError("Client Error", "You need to provide either an id, email, or display name to look up a user")
	return nil
}
