package provider

import (
	"context"
	"net/http"
	"net/url"
)

const serviceMaintenancePath = "/service-maintenance"

type serviceMaintenanceResponse struct {
	Id                string    `json:"id"`
	DisplayName       string    `json:"displayName"`
	ServiceIds        *[]string `json:"serviceIds"`
	TimeZoneId        *string   `json:"timeZoneId"`
	Start             *string   `json:"start"`
	End               *string   `json:"end"`
	PublicDescription *string   `json:"publicDescription"`
}

type serviceMaintenanceRequest struct {
	DisplayName       string    `json:"displayName"`
	ServiceIds        *[]string `json:"serviceIds"`
	TimeZoneId        *string   `json:"timeZoneId"`
	Start             *string   `json:"start"`
	End               *string   `json:"end"`
	PublicDescription *string   `json:"publicDescription"`
}

func mapServiceMaintenanceRequest(plan *ServiceMaintenanceModel) *serviceMaintenanceRequest {
	return &serviceMaintenanceRequest{
		DisplayName:       plan.DisplayName.ValueString(),
		ServiceIds:        ListToStringArray(plan.ServiceIds),
		TimeZoneId:        knownStringPointer(plan.TimeZoneId),
		Start:             plan.Start.ValueStringPointer(),
		End:               plan.End.ValueStringPointer(),
		PublicDescription: plan.PublicDescription.ValueStringPointer(),
	}
}

func serviceMaintenanceItemPath(id string) string {
	return serviceMaintenancePath + "/" + url.PathEscape(id)
}

func (c *AllQuietAPIClient) CreateServiceMaintenance(ctx context.Context, plan *ServiceMaintenanceModel) (*serviceMaintenanceResponse, error) {
	return readJSON[serviceMaintenanceResponse](c.post(ctx, serviceMaintenancePath, mapServiceMaintenanceRequest(plan)))
}

func (c *AllQuietAPIClient) GetServiceMaintenance(ctx context.Context, id string) (*serviceMaintenanceResponse, error) {
	return getJSON[serviceMaintenanceResponse](ctx, c, serviceMaintenanceItemPath(id))
}

func (c *AllQuietAPIClient) UpdateServiceMaintenance(ctx context.Context, id string, plan *ServiceMaintenanceModel) (*serviceMaintenanceResponse, error) {
	return readJSON[serviceMaintenanceResponse](c.put(ctx, serviceMaintenanceItemPath(id), mapServiceMaintenanceRequest(plan)))
}

func (c *AllQuietAPIClient) DeleteServiceMaintenance(ctx context.Context, id string) error {
	resp, err := c.delete(ctx, serviceMaintenanceItemPath(id))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return ensureDeleteSuccess(resp)
}
