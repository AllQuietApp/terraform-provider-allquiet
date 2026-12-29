package provider

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"
)

type organizationResponse struct {
	Id                 string  `json:"id"`
	DisplayName        string  `json:"displayName"`
	RootOrganizationId *string `json:"rootOrganizationId"`
	IsRootOrganization bool    `json:"isRootOrganization"`
	RootOrganization   *struct {
		DisplayName *string `json:"displayName"`
	} `json:"rootOrganization"`
	BillableUserId *string `json:"billableUserId"`
	CreatedAt      *string `json:"createdAt"`
	UpdatedAt      *string `json:"updatedAt"`
}

type organizationRequest struct {
	DisplayName string `json:"displayName"`
}

// All Quiet's servers remember for five seconds which organizations an API key covers.
// Resources of a new organization are refused until then.
const organizationScopeCacheWindow = 6 * time.Second

func organizationPath(id string) string {
	return "/organizations/" + url.PathEscape(id)
}

func (c *AllQuietAPIClient) CreateOrganization(ctx context.Context, displayName string) (*organizationResponse, error) {
	return readJSON[organizationResponse](c.post(ctx, "/organizations", organizationRequest{DisplayName: displayName}))
}

func (c *AllQuietAPIClient) GetOrganization(ctx context.Context, id string) (*organizationResponse, error) {
	return getJSON[organizationResponse](ctx, c, organizationPath(id))
}

func (c *AllQuietAPIClient) UpdateOrganization(ctx context.Context, id string, displayName string) (*organizationResponse, error) {
	return readJSON[organizationResponse](c.put(ctx, organizationPath(id), organizationRequest{DisplayName: displayName}))
}

func (c *AllQuietAPIClient) DeleteOrganization(ctx context.Context, id string) error {
	resp, err := c.delete(ctx, organizationPath(id))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return ensureDeleteSuccess(resp)
}

func (c *AllQuietAPIClient) FindOrganizationByDisplayName(ctx context.Context, displayName string) (*organizationResponse, error) {
	return findOne(ctx, c,
		AddQueryParam("/organizations/search/list", "displayName", displayName), "organizations",
		fmt.Sprintf("organization with the display name %q", displayName),
		func(organization organizationResponse) bool { return organization.DisplayName == displayName })
}

func waitForOrganizationScope(ctx context.Context) error {
	select {
	case <-time.After(organizationScopeCacheWindow):
		return nil
	case <-ctx.Done():
		return errors.Join(errors.New("stopped while waiting for the new organization"), ctx.Err())
	}
}
