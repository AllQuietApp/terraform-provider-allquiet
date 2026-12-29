package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type teamMaintenanceWindowResponse struct {
	Id             string  `json:"id"`
	TeamId         string  `json:"teamId"`
	Type           *string `json:"type"`
	Start          *string `json:"start"`
	End            *string `json:"end"`
	EscalationTier *int64  `json:"escalationTier"`
}

// A PUT replaces the window, so a tier that is left out is sent as null and the window then applies to the whole team.
type teamMaintenanceWindowRequest struct {
	TeamId         string `json:"teamId"`
	Type           string `json:"type"`
	Start          string `json:"start"`
	End            string `json:"end"`
	EscalationTier *int64 `json:"escalationTier"`
}

func mapTeamMaintenanceWindowRequest(plan *TeamMaintenanceWindowModel) *teamMaintenanceWindowRequest {
	return &teamMaintenanceWindowRequest{
		TeamId:         plan.TeamId.ValueString(),
		Type:           plan.Type.ValueString(),
		Start:          plan.Start.ValueString(),
		End:            plan.End.ValueString(),
		EscalationTier: knownInt64Pointer(plan.EscalationTier),
	}
}

const teamMaintenanceWindowPath = "/team-maintenance-window"

func (c *AllQuietAPIClient) CreateTeamMaintenanceWindowResource(ctx context.Context, data *TeamMaintenanceWindowModel) (*teamMaintenanceWindowResponse, error) {
	httpResp, err := c.post(ctx, teamMaintenanceWindowPath, mapTeamMaintenanceWindowRequest(data))
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if err := ensureCreateSuccess(httpResp, nil); err != nil {
		return nil, err
	}

	var result teamMaintenanceWindowResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *AllQuietAPIClient) UpdateTeamMaintenanceWindowResource(ctx context.Context, id string, data *TeamMaintenanceWindowModel) (*teamMaintenanceWindowResponse, error) {
	httpResp, err := c.put(ctx, fmt.Sprintf("%s/%s", teamMaintenanceWindowPath, url.PathEscape(id)), mapTeamMaintenanceWindowRequest(data))
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result teamMaintenanceWindowResponse
	if err := json.NewDecoder(httpResp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *AllQuietAPIClient) GetTeamMaintenanceWindowResource(ctx context.Context, id string) (*teamMaintenanceWindowResponse, error) {
	return getJSON[teamMaintenanceWindowResponse](ctx, c, fmt.Sprintf("%s/%s", teamMaintenanceWindowPath, url.PathEscape(id)))
}

func (c *AllQuietAPIClient) DeleteTeamMaintenanceWindowResource(ctx context.Context, id string) error {
	httpResp, err := c.delete(ctx, fmt.Sprintf("%s/%s", teamMaintenanceWindowPath, url.PathEscape(id)))
	if err != nil {
		return err
	}
	defer httpResp.Body.Close()

	return ensureDeleteSuccess(httpResp)
}
