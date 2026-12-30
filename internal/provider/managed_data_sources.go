package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func NewIntegrationDataSource() datasource.DataSource {
	return managedDataSource[IntegrationDataSourceModel, integrationResponse]{
		resource:  NewIntegration(),
		name:      "integration",
		noun:      "inbound integration",
		itemsName: "inboundIntegrations",
		listPath:  "/inbound-integration/search/list",
		filters:   map[string]string{"team_id": "teamId", "type": "type"},
		filtered: func(data *IntegrationDataSourceModel) map[string]types.String {
			return map[string]types.String{"team_id": data.TeamId, "type": data.Type}
		},
		lookup: func(data *IntegrationDataSourceModel) (types.String, types.String) { return data.Id, data.DisplayName },
		get:    (*AllQuietAPIClient).GetIntegrationResource,
		named:  func(response integrationResponse) (string, string) { return response.Id, response.DisplayName },
		write:  mapIntegrationResponseToDataSourceModel,
		more:   integrationDataSourceSchemaAttributes(),
	}.create()
}

func NewOutboundIntegrationDataSource() datasource.DataSource {
	return managedDataSource[OutboundIntegrationModel, outboundIntegrationResponse]{
		resource:  NewOutboundIntegration(),
		name:      "outbound_integration",
		noun:      "outbound integration",
		itemsName: "outboundIntegrations",
		listPath:  "/outbound-integration/search/list",
		filters:   map[string]string{"team_id": "teamId", "type": "type"},
		filtered: func(data *OutboundIntegrationModel) map[string]types.String {
			return map[string]types.String{"team_id": data.TeamId, "type": data.Type}
		},
		lookup: func(data *OutboundIntegrationModel) (types.String, types.String) { return data.Id, data.DisplayName },
		get:    (*AllQuietAPIClient).GetOutboundIntegrationResource,
		named:  func(response outboundIntegrationResponse) (string, string) { return response.Id, response.DisplayName },
		write:  mapOutboundIntegrationResponseWithReturnedSettings,
	}.create()
}

func NewRoutingDataSource() datasource.DataSource {
	return managedDataSource[RoutingModel, routingResponse]{
		resource:  NewRouting(),
		name:      "routing",
		noun:      "routing",
		itemsName: "routings",
		listPath:  "/routing/search/list",
		filters:   map[string]string{"team_id": "teamId"},
		filtered: func(data *RoutingModel) map[string]types.String {
			return map[string]types.String{"team_id": data.TeamId}
		},
		lookup: func(data *RoutingModel) (types.String, types.String) { return data.Id, data.DisplayName },
		get:    (*AllQuietAPIClient).GetRoutingResource,
		named:  func(response routingResponse) (string, string) { return response.Id, response.DisplayName },
		write:  mapRoutingResponseToModel,
	}.create()
}

func NewServiceDataSource() datasource.DataSource {
	return managedDataSource[ServiceModel, serviceResponse]{
		resource:  NewService(),
		name:      "service",
		noun:      "service",
		itemsName: "services",
		listPath:  "/service/search/list",
		lookup:    func(data *ServiceModel) (types.String, types.String) { return data.Id, data.DisplayName },
		get:       (*AllQuietAPIClient).GetServiceResource,
		named:     func(response serviceResponse) (string, string) { return response.Id, response.DisplayName },
		write:     mapServiceResponseToModel,
	}.create()
}

func NewStatusPageDataSource() datasource.DataSource {
	return managedDataSource[StatusPageModel, statusPageResponse]{
		resource:  NewStatusPage(),
		name:      "status_page",
		noun:      "status page",
		itemsName: "statusPages",
		listPath:  "/status-page/search/list",
		lookup:    func(data *StatusPageModel) (types.String, types.String) { return data.Id, data.DisplayName },
		get:       (*AllQuietAPIClient).GetStatusPageResource,
		named:     func(response statusPageResponse) (string, string) { return response.Id, response.DisplayName },
		write:     mapStatusPageResponseToDataSourceModel,
		more: map[string]schema.Attribute{
			"logo":           statusPageImageDataSourceAttribute("The logo."),
			"logo_dark_mode": statusPageImageDataSourceAttribute("The logo for dark mode."),
			"favicon":        statusPageImageDataSourceAttribute("The favicon."),
		},
	}.create()
}

func NewTeamEscalationsDataSource() datasource.DataSource {
	attributes := attributesOfResource(NewTeamEscalations())
	attributes["team_id"] = schema.StringAttribute{
		MarkdownDescription: "ID of the team whose escalations to look up",
		Required:            true,
	}
	return &lookupDataSource[TeamEscalationsModel]{
		name: "team_escalations",
		schema: schema.Schema{
			MarkdownDescription: "Reads the escalations of a team",
			Attributes:          attributes,
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *TeamEscalationsModel) error {
			response, err := getJSON[teamEscalationsResponse](ctx, client,
				AddQueryParam("/team-escalations/search", "teamId", data.TeamId.ValueString()))
			if err != nil {
				return err
			}
			mapTeamEscalationsResponseToModel(ctx, response, data)
			return nil
		},
	}
}
