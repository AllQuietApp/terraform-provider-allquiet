package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type teamMembershipResponse struct {
	Id     string  `json:"id"`
	UserId *string `json:"userId"`
	Email  *string `json:"email"`
	Role   string  `json:"role"`
	TeamId string  `json:"teamId"`
}

type teamMembershipCreateRequest struct {
	UserId *string `json:"userId,omitempty"`
	Email  *string `json:"email,omitempty"`
	Role   string  `json:"role"`
	TeamId string  `json:"teamId"`
}

func mapTeamMembershipCreateRequest(plan *TeamMembershipModel) *teamMembershipCreateRequest {
	var req teamMembershipCreateRequest

	req.Role = plan.Role.ValueString()
	req.TeamId = plan.TeamId.ValueString()
	req.UserId, req.Email = createMember(plan.UserId, plan.Email)

	return &req
}

func (c *AllQuietAPIClient) CreateTeamMembershipResource(ctx context.Context, data *TeamMembershipModel) (*teamMembershipResponse, error) {
	reqBody := mapTeamMembershipCreateRequest(data)

	url := "/team-membership"
	httpResp, err := c.post(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if err := ensureCreateSuccess(httpResp, nil); err != nil {
		return nil, err
	}

	var result teamMembershipResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) DeleteTeamMembershipResource(ctx context.Context, id string) error {
	url := fmt.Sprintf("/team-membership/%s", url.PathEscape(id))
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

func (c *AllQuietAPIClient) UpdateTeamMembershipResource(ctx context.Context, id string, data *TeamMembershipModel) (*teamMembershipResponse, error) {
	reqBody := mapTeamMembershipCreateRequest(data)
	reqBody.UserId, reqBody.Email = data.UserId.ValueStringPointer(), nil

	url := fmt.Sprintf("/team-membership/%s", url.PathEscape(id))
	httpResp, err := c.put(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result teamMembershipResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) GetTeamMembershipResource(ctx context.Context, id string) (*teamMembershipResponse, error) {
	url := fmt.Sprintf("/team-membership/%s", url.PathEscape(id))
	httpResp, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result teamMembershipResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}
