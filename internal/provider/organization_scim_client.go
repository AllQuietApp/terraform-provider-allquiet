package provider

import (
	"context"
	"errors"
	"fmt"
	"net/url"
)

type scimSetupBody struct {
	AllowPhoneNumberChangeEvenWhenProvisioned bool `json:"allowPhoneNumberChangeEvenWhenProvisioned"`
	RequirePhoneNumberConfirmation            bool `json:"requirePhoneNumberConfirmation"`
}

type scimSetupResponse struct {
	Enabled                                   bool    `json:"enabled"`
	BaseUrl                                   *string `json:"baseUrl"`
	AllowPhoneNumberChangeEvenWhenProvisioned bool    `json:"allowPhoneNumberChangeEvenWhenProvisioned"`
	RequirePhoneNumberConfirmation            bool    `json:"requirePhoneNumberConfirmation"`
}

type scimGroupMappingBody struct {
	AutoMappingEnabled      bool                    `json:"autoMappingEnabled"`
	AutoMappingFilter       *string                 `json:"autoMappingFilter"`
	DefaultTeamRole         *string                 `json:"defaultTeamRole"`
	DefaultOrganizationRole *string                 `json:"defaultOrganizationRole"`
	GroupMappings           []scimGroupMappingEntry `json:"groupMappings"`
}

type scimGroupMappingEntry struct {
	GroupId          string   `json:"groupId"`
	TeamIds          []string `json:"teamIds"`
	TeamRole         *string  `json:"teamRole"`
	OrganizationRole *string  `json:"organizationRole"`
}

type scimGroupMappingResponse struct {
	AutoMappingEnabled      bool                     `json:"autoMappingEnabled"`
	AutoMappingFilter       *string                  `json:"autoMappingFilter"`
	DefaultTeamRole         *string                  `json:"defaultTeamRole"`
	DefaultOrganizationRole *string                  `json:"defaultOrganizationRole"`
	GroupMappings           []scimGroupMappingEntry  `json:"groupMappings"`
	Changes                 *scimGroupMappingChanges `json:"changes"`
}

type scimGroupMappingChanges struct {
	TeamMembershipsAdded               int64 `json:"teamMembershipsAdded"`
	TeamMembershipsRemoved             int64 `json:"teamMembershipsRemoved"`
	OrganizationMembershipsAdded       int64 `json:"organizationMembershipsAdded"`
	OrganizationMembershipsRemoved     int64 `json:"organizationMembershipsRemoved"`
	TeamMembershipRolesChanged         int64 `json:"teamMembershipRolesChanged"`
	OrganizationMembershipRolesChanged int64 `json:"organizationMembershipRolesChanged"`
	TeamsCreated                       int64 `json:"teamsCreated"`
}

type scimGroupResponse struct {
	Id          string  `json:"id"`
	DisplayName *string `json:"displayName"`
	ExternalId  *string `json:"externalId"`
}

type scimGroupListResponse struct {
	Groups  []scimGroupResponse `json:"groups"`
	HasMore bool                `json:"hasMore"`
}

const scimGroupsPageSize = 100

func scimPath(organizationId string) string {
	return "/organizations/" + url.PathEscape(organizationId) + "/scim"
}

func (c *AllQuietAPIClient) ReadScimSetup(ctx context.Context, organizationId string) (*scimSetupResponse, error) {
	return setupJSON[scimSetupResponse](c.get(ctx, scimPath(organizationId)))
}

func (c *AllQuietAPIClient) SaveScimSetup(ctx context.Context, organizationId string, body *scimSetupBody) (*scimSetupResponse, error) {
	return setupJSON[scimSetupResponse](c.put(ctx, scimPath(organizationId), body))
}

func (c *AllQuietAPIClient) ReadScimGroupMapping(ctx context.Context, organizationId string) (*scimGroupMappingResponse, error) {
	return setupJSON[scimGroupMappingResponse](c.get(ctx, scimPath(organizationId)+"/group-mapping"))
}

var errScimGroupMappingMayBeStored = errors.New("the SCIM group mapping may be stored")

type scimGroupMappingMayBeStoredError struct{ failure error }

func (e scimGroupMappingMayBeStoredError) Error() string { return e.failure.Error() }
func (e scimGroupMappingMayBeStoredError) Is(target error) bool {
	return target == errScimGroupMappingMayBeStored
}

// All Quiet stores a mapping before it applies it to the memberships. Only an answer that refuses the request says
// that nothing was stored.
func (c *AllQuietAPIClient) SaveScimGroupMapping(ctx context.Context, organizationId string, body *scimGroupMappingBody) (*scimGroupMappingResponse, error) {
	resp, err := c.put(ctx, scimPath(organizationId)+"/group-mapping", body)
	isRefused := err == nil && resp.StatusCode >= 400 && resp.StatusCode < 500
	saved, err := setupJSON[scimGroupMappingResponse](resp, err)
	if err != nil && !isRefused {
		return nil, scimGroupMappingMayBeStoredError{failure: err}
	}
	return saved, err
}

func (c *AllQuietAPIClient) ListScimGroups(ctx context.Context, organizationId string) ([]scimGroupResponse, error) {
	groups := []scimGroupResponse{}
	for {
		path := fmt.Sprintf("%s/groups?offset=%d&limit=%d", scimPath(organizationId), len(groups), scimGroupsPageSize)
		page, err := setupJSON[scimGroupListResponse](c.get(ctx, path))
		if err != nil {
			return nil, err
		}
		groups = append(groups, page.Groups...)
		if !page.HasMore || len(page.Groups) == 0 {
			return groups, nil
		}
	}
}
