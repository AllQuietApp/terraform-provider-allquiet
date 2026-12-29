package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// IntegrationDataSourceModel adds what changes without a change of the configuration. The resource leaves it out,
// because a value that moves with every update or with the time of day would show in the plans of the resource.
type IntegrationDataSourceModel struct {
	IntegrationModel
	CreatedAt          types.String                       `tfsdk:"created_at"`
	UpdatedAt          types.String                       `tfsdk:"updated_at"`
	IsPaused           types.Bool                         `tfsdk:"is_paused"`
	IsCurrentlySnoozed types.Bool                         `tfsdk:"is_currently_snoozed"`
	MaintenanceStatus  *IntegrationMaintenanceStatusModel `tfsdk:"maintenance_status"`
}

type IntegrationMaintenanceStatusModel struct {
	IsInMaintenance             types.Bool `tfsdk:"is_in_maintenance"`
	IsMuted                     types.Bool `tfsdk:"is_muted"`
	CurrentMaintenanceWindowIds types.List `tfsdk:"current_maintenance_window_ids"`
}

func integrationDataSourceSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"created_at": readOnlyString("When the integration was created (RFC3339 format)"),
		"updated_at": readOnlyString("When the integration was last changed (RFC3339 format). Not set for an integration that was never changed."),
		"is_paused": schema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "`true` while an HTTP or ping monitor is paused",
		},
		"is_currently_snoozed": schema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether the snooze settings of the integration apply at the time of the read, in the time zone of its team",
		},
		"maintenance_status": schema.SingleNestedAttribute{
			Computed:            true,
			MarkdownDescription: "Whether the integration is in maintenance or muted at the time of the read, by its own switches or by a maintenance window that is running",
			Attributes: map[string]schema.Attribute{
				"is_in_maintenance": schema.BoolAttribute{
					Computed:            true,
					MarkdownDescription: "`true` while the integration is in maintenance",
				},
				"is_muted": schema.BoolAttribute{
					Computed:            true,
					MarkdownDescription: "`true` while the integration is muted",
				},
				"current_maintenance_window_ids": schema.ListAttribute{
					Computed:            true,
					ElementType:         types.StringType,
					MarkdownDescription: "Ids of the maintenance windows (`allquiet_integration_maintenance_window`) that are running",
				},
			},
		},
	}
}

func mapIntegrationResponseToDataSourceModel(ctx context.Context, response *integrationResponse, data *IntegrationDataSourceModel) {
	mapIntegrationResponseToModel(ctx, response, &data.IntegrationModel, nil)
	data.IntegrationSettings = withReturnedTypeSettings(data.IntegrationSettings, response.IntegrationSettings)

	data.CreatedAt = types.StringPointerValue(response.CreatedAt)
	data.UpdatedAt = types.StringPointerValue(response.UpdatedAt)
	data.IsPaused = types.BoolPointerValue(response.IsPaused)
	data.IsCurrentlySnoozed = types.BoolPointerValue(response.IsCurrentlySnoozed)
	data.MaintenanceStatus = nil
	if status := response.MaintenanceStatus; status != nil {
		windows := []string{}
		if status.CurrentMaintenanceWindowIds != nil {
			windows = *status.CurrentMaintenanceWindowIds
		}
		data.MaintenanceStatus = &IntegrationMaintenanceStatusModel{
			IsInMaintenance:             types.BoolPointerValue(status.IsInMaintenance),
			IsMuted:                     types.BoolPointerValue(status.IsMuted),
			CurrentMaintenanceWindowIds: MapNullableList(ctx, &windows),
		}
	}
}
