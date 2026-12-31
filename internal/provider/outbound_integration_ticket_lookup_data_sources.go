package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	ticketLookupPageSize     = 100
	ticketLookupMaximumPages = 10
	// All Quiet reads Linear in pages of 50 entries.
	linearLookupMaximumPages = 20
	jiraProjectLookupLimit   = 100

	ticketLookupCap = "1000"
)

// A ticketLookupPage gives the address of a page of a lookup, or false when there is no such page.
type ticketLookupPage func(lookupPath string, page int, cursor string) (string, bool)

func numberedTicketLookupPage(lookupPath string, page int, _ string) (string, bool) {
	return AddQueryParam(AddQueryParam(lookupPath, "page", strconv.Itoa(page)), "perPage", strconv.Itoa(ticketLookupPageSize)), true
}

func cursorTicketLookupPage(lookupPath string, page int, cursor string) (string, bool) {
	if cursor == "" {
		return lookupPath, page == 1
	}
	return AddQueryParam(lookupPath, "after", cursor), true
}

type ticketLookupPaging struct {
	HasMore    bool   `json:"hasMore"`
	NextCursor string `json:"nextCursor"`
}

// readTicketLookupPages reads the pages of a lookup until the tool has no more entries or maximumPages are read.
// The second result says whether the tool has more entries than were read. A page can be empty although there is
// more: All Quiet filters a page after it has read it.
func readTicketLookupPages[T any](ctx context.Context, client *AllQuietAPIClient, lookupPath string, itemsName string, pageOf ticketLookupPage, maximumPages int) ([]T, bool, error) {
	all := []T{}
	cursor := ""
	for page := 1; ; page++ {
		pagePath, isPage := pageOf(lookupPath, page, cursor)
		if !isPage {
			return all, true, nil
		}
		answer, err := getJSON[json.RawMessage](ctx, client, pagePath)
		if err != nil {
			return nil, false, err
		}

		var lists map[string]json.RawMessage
		var paging ticketLookupPaging
		var items []T
		if err := json.Unmarshal(*answer, &lists); err != nil {
			return nil, false, fmt.Errorf("unexpected answer of %s: %w", lookupPath, err)
		}
		if err := json.Unmarshal(*answer, &paging); err != nil {
			return nil, false, fmt.Errorf("unexpected answer of %s: %w", lookupPath, err)
		}
		if raw, ok := lists[itemsName]; ok {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, false, fmt.Errorf("unexpected answer of %s: %w", lookupPath, err)
			}
		}
		all = append(all, items...)

		if !paging.HasMore {
			return all, false, nil
		}
		if page == maximumPages {
			return all, true, nil
		}
		cursor = paging.NextCursor
	}
}

func ticketLookupPath(outboundIntegrationId types.String, lookup string) string {
	return "/outbound-integration/" + url.PathEscape(outboundIntegrationId.ValueString()) + "/" + lookup
}

func withTicketLookupParameter(lookupPath string, name string, value types.String) string {
	if value.IsNull() || value.IsUnknown() || value.ValueString() == "" {
		return lookupPath
	}
	return AddQueryParam(lookupPath, name, value.ValueString())
}

func ticketLookupDescription(what string, connection string) string {
	return what + " " + connection + " Until then All Quiet refuses the lookup and Terraform shows its reason. The API key needs the Administrator role in the team of the integration." + lookupRateLimit
}

const (
	connectedToJira       = "The integration must be connected to Jira in the All Quiet web app first."
	connectedToLinear     = "The integration must be connected to Linear in the All Quiet web app first."
	connectedToGitHub     = "The GitHub App must be installed for the integration in the All Quiet web app first."
	connectedToGitLab     = "The integration must be connected to GitLab in the All Quiet web app first."
	connectedToSalesforce = "The integration must be connected to Salesforce in the All Quiet web app first."
)

func ticketLookupAttributes(integrationType string, attributes map[string]schema.Attribute) map[string]schema.Attribute {
	attributes["outbound_integration_id"] = schema.StringAttribute{
		Required:            true,
		MarkdownDescription: "ID of the outbound integration of type `" + integrationType + "` to look up with",
		Validators:          []validator.String{GuidValidator("Not a valid GUID")},
	}
	return attributes
}

func ticketLookupParameter(description string) schema.StringAttribute {
	return schema.StringAttribute{Required: true, MarkdownDescription: description, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}}
}

func ticketLookupSearch(description string) schema.StringAttribute {
	return schema.StringAttribute{Optional: true, MarkdownDescription: description}
}

func ticketLookupHasMore(description string) schema.BoolAttribute {
	return schema.BoolAttribute{Computed: true, MarkdownDescription: description + " Narrow the list with `search`."}
}

func ticketReadOnlyBool(description string) schema.BoolAttribute {
	return schema.BoolAttribute{Computed: true, MarkdownDescription: description}
}

func ticketReadOnlyInt64(description string) schema.Int64Attribute {
	return schema.Int64Attribute{Computed: true, MarkdownDescription: description}
}

func ticketReadOnlyStrings(description string) schema.ListAttribute {
	return schema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: description}
}

type JiraResourceModel struct {
	Id     *string  `tfsdk:"id" json:"id"`
	Name   *string  `tfsdk:"name" json:"name"`
	Url    *string  `tfsdk:"url" json:"url"`
	Scopes []string `tfsdk:"scopes" json:"scopes"`
}

type JiraResourcesModel struct {
	OutboundIntegrationId types.String        `tfsdk:"outbound_integration_id" json:"-"`
	Resources             []JiraResourceModel `tfsdk:"resources" json:"resources"`
}

func NewOutboundIntegrationJiraResourcesDataSource() datasource.DataSource {
	return &lookupDataSource[JiraResourcesModel]{
		name: "outbound_integration_jira_resources",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The Jira sites a Jira integration can reach. The id of a site is the `cloud_id` of `jira_settings` and of the other Jira data sources.", connectedToJira),
			Attributes: ticketLookupAttributes("Jira", map[string]schema.Attribute{
				"resources": readOnlyList("List of Jira sites", map[string]schema.Attribute{
					"id":     readOnlyString("The cloud id of the site"),
					"name":   readOnlyString("Name of the site"),
					"url":    readOnlyString("Address of the site"),
					"scopes": ticketReadOnlyStrings("What the connected Atlassian account allowed All Quiet to do on the site"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *JiraResourcesModel) error {
			response, err := getJSON[JiraResourcesModel](ctx, client, ticketLookupPath(data.OutboundIntegrationId, "jira/resources"))
			if err != nil {
				return err
			}
			data.Resources = response.Resources
			return nil
		},
	}
}

type JiraProjectModel struct {
	Id    *string `tfsdk:"id" json:"id"`
	Key   *string `tfsdk:"key" json:"key"`
	Name  *string `tfsdk:"name" json:"name"`
	Style *string `tfsdk:"style" json:"style"`
}

type JiraProjectsModel struct {
	OutboundIntegrationId types.String       `tfsdk:"outbound_integration_id" json:"-"`
	CloudId               types.String       `tfsdk:"cloud_id" json:"-"`
	Search                types.String       `tfsdk:"search" json:"-"`
	Projects              []JiraProjectModel `tfsdk:"projects" json:"projects"`
	HasMore               types.Bool         `tfsdk:"has_more" json:"-"`
}

type jiraProjectsResponse struct {
	Projects []JiraProjectModel `json:"projects"`
	HasMore  bool               `json:"hasMore"`
}

func NewOutboundIntegrationJiraProjectsDataSource() datasource.DataSource {
	return &lookupDataSource[JiraProjectsModel]{
		name: "outbound_integration_jira_projects",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The projects of a Jira site a Jira integration can create issues in. Reads at most 100 projects.", connectedToJira),
			Attributes: ticketLookupAttributes("Jira", map[string]schema.Attribute{
				"cloud_id": ticketLookupParameter("The cloud id of the Jira site, from `allquiet_outbound_integration_jira_resources`"),
				"search":   ticketLookupSearch("Only projects that match this text"),
				"has_more": ticketLookupHasMore("Whether the site has more projects than the 100 that were read."),
				"projects": readOnlyList("List of projects", map[string]schema.Attribute{
					"id":    readOnlyString("The value for `project_id` of `jira_settings`"),
					"key":   readOnlyString("Key of the project, the prefix of its issue keys"),
					"name":  readOnlyString("Name of the project"),
					"style": readOnlyString("How the project is managed in Jira, for example `classic` or `next-gen`"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *JiraProjectsModel) error {
			lookupPath := AddQueryParam(ticketLookupPath(data.OutboundIntegrationId, "jira/projects"), "cloudId", data.CloudId.ValueString())
			lookupPath = withTicketLookupParameter(lookupPath, "search", data.Search)
			response, err := getJSON[jiraProjectsResponse](ctx, client, AddQueryParam(lookupPath, "limit", strconv.Itoa(jiraProjectLookupLimit)))
			if err != nil {
				return err
			}
			data.Projects = response.Projects
			data.HasMore = types.BoolValue(response.HasMore)
			return nil
		},
	}
}

type JiraLabelsModel struct {
	OutboundIntegrationId types.String `tfsdk:"outbound_integration_id" json:"-"`
	CloudId               types.String `tfsdk:"cloud_id" json:"-"`
	Search                types.String `tfsdk:"search" json:"-"`
	Labels                []string     `tfsdk:"labels" json:"labels"`
}

func NewOutboundIntegrationJiraLabelsDataSource() datasource.DataSource {
	return &lookupDataSource[JiraLabelsModel]{
		name: "outbound_integration_jira_labels",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The labels of a Jira site. Jira returns its first page of labels only; with `search` it returns the labels it suggests for that text.", connectedToJira),
			Attributes: ticketLookupAttributes("Jira", map[string]schema.Attribute{
				"cloud_id": ticketLookupParameter("The cloud id of the Jira site, from `allquiet_outbound_integration_jira_resources`"),
				"search":   ticketLookupSearch("Only labels Jira suggests for this text"),
				"labels":   ticketReadOnlyStrings("List of labels, as `create_issue_labels` of `jira_settings` takes them"),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *JiraLabelsModel) error {
			lookupPath := AddQueryParam(ticketLookupPath(data.OutboundIntegrationId, "jira/labels"), "cloudId", data.CloudId.ValueString())
			response, err := getJSON[JiraLabelsModel](ctx, client, withTicketLookupParameter(lookupPath, "search", data.Search))
			if err != nil {
				return err
			}
			data.Labels = response.Labels
			return nil
		},
	}
}

type JiraCreateMetaOptionModel struct {
	Id    string `tfsdk:"id" json:"id"`
	Label string `tfsdk:"label" json:"label"`
}

type JiraCreateMetaFieldModel struct {
	FieldId    string                      `tfsdk:"field_id" json:"fieldId"`
	Name       string                      `tfsdk:"name" json:"name"`
	Required   bool                        `tfsdk:"required" json:"required"`
	EditorType string                      `tfsdk:"editor_type" json:"editorType"`
	Options    []JiraCreateMetaOptionModel `tfsdk:"options" json:"options"`
}

type JiraCreateMetaModel struct {
	OutboundIntegrationId types.String               `tfsdk:"outbound_integration_id" json:"-"`
	CloudId               types.String               `tfsdk:"cloud_id" json:"-"`
	ProjectId             types.String               `tfsdk:"project_id" json:"-"`
	IssueTypeId           types.String               `tfsdk:"issue_type_id" json:"-"`
	Fields                []JiraCreateMetaFieldModel `tfsdk:"fields" json:"fields"`
}

func NewOutboundIntegrationJiraCreateMetaDataSource() datasource.DataSource {
	return &lookupDataSource[JiraCreateMetaModel]{
		name: "outbound_integration_jira_create_meta",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The labels field and the custom fields an issue of a Jira project and issue type can be created with, for `create_issue_custom_field_values` of `jira_settings`.", connectedToJira),
			Attributes: ticketLookupAttributes("Jira", map[string]schema.Attribute{
				"cloud_id":      ticketLookupParameter("The cloud id of the Jira site, from `allquiet_outbound_integration_jira_resources`"),
				"project_id":    ticketLookupParameter("The id of the Jira project, from `allquiet_outbound_integration_jira_projects`"),
				"issue_type_id": ticketLookupParameter("The id of the issue type, from `allquiet_outbound_integration_jira_options`"),
				"fields": readOnlyList("List of fields", map[string]schema.Attribute{
					"field_id":    readOnlyString("The value for `field_id` of a custom field value"),
					"name":        readOnlyString("Name of the field"),
					"required":    ticketReadOnlyBool("Whether Jira needs a value for the field to create an issue"),
					"editor_type": readOnlyString("The kind of value the field takes, and the value for `type` of a custom field value: Text, Number, Date, DateTime, Option, OptionArray, StringArray or Labels"),
					"options": readOnlyList("The values a selection field accepts. Not set for every other kind of field.", map[string]schema.Attribute{
						"id":    readOnlyString("The value to set"),
						"label": readOnlyString("How Jira shows the value"),
					}),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *JiraCreateMetaModel) error {
			lookupPath := AddQueryParam(ticketLookupPath(data.OutboundIntegrationId, "jira/create-meta"), "cloudId", data.CloudId.ValueString())
			lookupPath = AddQueryParam(lookupPath, "projectId", data.ProjectId.ValueString())
			response, err := getJSON[JiraCreateMetaModel](ctx, client, AddQueryParam(lookupPath, "issueTypeId", data.IssueTypeId.ValueString()))
			if err != nil {
				return err
			}
			data.Fields = response.Fields
			return nil
		},
	}
}

type JiraIssueTypeModel struct {
	Id          *string `tfsdk:"id" json:"id"`
	Name        *string `tfsdk:"name" json:"name"`
	Description *string `tfsdk:"description" json:"description"`
}

type JiraStatusCategoryModel struct {
	Key  *string `tfsdk:"key" json:"key"`
	Name *string `tfsdk:"name" json:"name"`
}

type JiraStatusModel struct {
	Id             *string                  `tfsdk:"id" json:"id"`
	Name           *string                  `tfsdk:"name" json:"name"`
	Description    *string                  `tfsdk:"description" json:"description"`
	StatusCategory *JiraStatusCategoryModel `tfsdk:"status_category" json:"statusCategory"`
}

type JiraIssueTypeStatusesModel struct {
	Id       *string           `tfsdk:"id" json:"id"`
	Name     *string           `tfsdk:"name" json:"name"`
	Statuses []JiraStatusModel `tfsdk:"statuses" json:"statuses"`
}

type JiraIssuePriorityModel struct {
	Id   *string `tfsdk:"id" json:"id"`
	Name *string `tfsdk:"name" json:"name"`
}

type JiraFieldSchemaModel struct {
	Type   *string `tfsdk:"type" json:"type"`
	Items  *string `tfsdk:"items" json:"items"`
	Custom *string `tfsdk:"custom" json:"custom"`
}

type JiraFieldModel struct {
	Id     *string               `tfsdk:"id" json:"id"`
	Name   *string               `tfsdk:"name" json:"name"`
	Custom bool                  `tfsdk:"custom" json:"custom"`
	Schema *JiraFieldSchemaModel `tfsdk:"schema" json:"schema"`
}

type JiraOptionsModel struct {
	OutboundIntegrationId types.String                 `tfsdk:"outbound_integration_id"`
	CloudId               types.String                 `tfsdk:"cloud_id"`
	ProjectId             types.String                 `tfsdk:"project_id"`
	IssueTypes            []JiraIssueTypeModel         `tfsdk:"issue_types"`
	IssueTypeStatuses     []JiraIssueTypeStatusesModel `tfsdk:"issue_type_statuses"`
	IssuePriorities       []JiraIssuePriorityModel     `tfsdk:"issue_priorities"`
	CustomFields          []JiraFieldModel             `tfsdk:"custom_fields"`
}

type jiraOptionsResponse struct {
	IssueTypes []JiraIssueTypeModel `json:"issueTypes"`
	Statuses   *struct {
		IssueTypes []JiraIssueTypeStatusesModel `json:"issueTypes"`
	} `json:"statuses"`
	IssuePriorities []JiraIssuePriorityModel `json:"issuePriorities"`
	CustomFields    []JiraFieldModel         `json:"customFields"`
}

func mapJiraOptionsResponseToModel(response *jiraOptionsResponse, data *JiraOptionsModel) {
	data.IssueTypes = response.IssueTypes
	data.IssueTypeStatuses = nil
	if response.Statuses != nil {
		data.IssueTypeStatuses = response.Statuses.IssueTypes
	}
	data.IssuePriorities = response.IssuePriorities
	data.CustomFields = response.CustomFields
}

func NewOutboundIntegrationJiraOptionsDataSource() datasource.DataSource {
	return &lookupDataSource[JiraOptionsModel]{
		name: "outbound_integration_jira_options",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("What `jira_settings` can refer to in a Jira project: the issue types, the statuses per issue type, the priorities of the site and the fields that can be synchronized. Sub-task types are left out.", connectedToJira),
			Attributes: ticketLookupAttributes("Jira", map[string]schema.Attribute{
				"cloud_id":   ticketLookupParameter("The cloud id of the Jira site, from `allquiet_outbound_integration_jira_resources`"),
				"project_id": ticketLookupParameter("The id of the Jira project, from `allquiet_outbound_integration_jira_projects`"),
				"issue_types": readOnlyList("List of issue types", map[string]schema.Attribute{
					"id":          readOnlyString("The value for `issue_create_type_id` and `create_issue_type_ids` of `jira_settings`"),
					"name":        readOnlyString("Name of the issue type"),
					"description": readOnlyString("Description of the issue type"),
				}),
				"issue_type_statuses": readOnlyList("The statuses of the project, per issue type", map[string]schema.Attribute{
					"id":   readOnlyString("ID of the issue type"),
					"name": readOnlyString("Name of the issue type"),
					"statuses": readOnlyList("List of statuses of the issue type", map[string]schema.Attribute{
						"id":          readOnlyString("The value for the status attributes of `jira_settings`"),
						"name":        readOnlyString("Name of the status"),
						"description": readOnlyString("Description of the status"),
						"status_category": schema.SingleNestedAttribute{
							Computed:            true,
							MarkdownDescription: "The category Jira puts the status in",
							Attributes: map[string]schema.Attribute{
								"key":  readOnlyString("Key of the category, for example `new`, `indeterminate` or `done`"),
								"name": readOnlyString("Name of the category"),
							},
						},
					}),
				}),
				"issue_priorities": readOnlyList("List of priorities of the site", map[string]schema.Attribute{
					"id":   readOnlyString("The value for the priority attributes of `jira_settings`"),
					"name": readOnlyString("Name of the priority"),
				}),
				"custom_fields": readOnlyList("The labels field and the custom fields that can be synchronized to an incident", map[string]schema.Attribute{
					"id":     readOnlyString("The value for `sync_custom_field_ids` of `jira_settings`"),
					"name":   readOnlyString("Name of the field"),
					"custom": ticketReadOnlyBool("Whether it is a custom field"),
					"schema": schema.SingleNestedAttribute{
						Computed:            true,
						MarkdownDescription: "The kind of value Jira stores in the field",
						Attributes: map[string]schema.Attribute{
							"type":   readOnlyString("Type of the value, for example `string` or `array`"),
							"items":  readOnlyString("Type of the entries of an array"),
							"custom": readOnlyString("The custom field type in Jira"),
						},
					},
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *JiraOptionsModel) error {
			lookupPath := AddQueryParam(ticketLookupPath(data.OutboundIntegrationId, "jira/options"), "cloudId", data.CloudId.ValueString())
			response, err := getJSON[jiraOptionsResponse](ctx, client, AddQueryParam(lookupPath, "projectId", data.ProjectId.ValueString()))
			if err != nil {
				return err
			}
			mapJiraOptionsResponseToModel(response, data)
			return nil
		},
	}
}

type LinearPriorityModel struct {
	Priority int64   `tfsdk:"priority" json:"priority"`
	Label    *string `tfsdk:"label" json:"label"`
}

type LinearOptionsModel struct {
	OutboundIntegrationId types.String          `tfsdk:"outbound_integration_id" json:"-"`
	Priorities            []LinearPriorityModel `tfsdk:"priorities" json:"priorities"`
}

func NewOutboundIntegrationLinearOptionsDataSource() datasource.DataSource {
	return &lookupDataSource[LinearOptionsModel]{
		name: "outbound_integration_linear_options",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The issue priorities of the Linear workspace a Linear integration is connected to.", connectedToLinear),
			Attributes: ticketLookupAttributes("Linear", map[string]schema.Attribute{
				"priorities": readOnlyList("List of priorities", map[string]schema.Attribute{
					"priority": ticketReadOnlyInt64("The value for the priority attributes of `linear_settings`"),
					"label":    readOnlyString("How Linear shows the priority"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *LinearOptionsModel) error {
			response, err := getJSON[LinearOptionsModel](ctx, client, ticketLookupPath(data.OutboundIntegrationId, "linear/options"))
			if err != nil {
				return err
			}
			data.Priorities = response.Priorities
			return nil
		},
	}
}

type LinearStateModel struct {
	Id    *string `tfsdk:"id" json:"id"`
	Name  *string `tfsdk:"name" json:"name"`
	Type  *string `tfsdk:"type" json:"type"`
	Color *string `tfsdk:"color" json:"color"`
}

type LinearTeamModel struct {
	Id     string             `tfsdk:"id" json:"id"`
	Name   *string            `tfsdk:"name" json:"name"`
	States []LinearStateModel `tfsdk:"states" json:"states"`
}

type LinearTeamsModel struct {
	OutboundIntegrationId types.String      `tfsdk:"outbound_integration_id"`
	Search                types.String      `tfsdk:"search"`
	Teams                 []LinearTeamModel `tfsdk:"teams"`
	HasMore               types.Bool        `tfsdk:"has_more"`
}

func NewOutboundIntegrationLinearTeamsDataSource() datasource.DataSource {
	return &lookupDataSource[LinearTeamsModel]{
		name: "outbound_integration_linear_teams",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The Linear teams a Linear integration can create issues in, each with its workflow states. Reads at most "+ticketLookupCap+" teams.", connectedToLinear),
			Attributes: ticketLookupAttributes("Linear", map[string]schema.Attribute{
				"search":   ticketLookupSearch("Only teams whose name matches this text"),
				"has_more": ticketLookupHasMore("Whether the workspace has more teams than the " + ticketLookupCap + " that were read."),
				"teams": readOnlyList("List of teams", map[string]schema.Attribute{
					"id":   readOnlyString("The value for `team_id` of `linear_settings`"),
					"name": readOnlyString("Name of the team"),
					"states": readOnlyList("The workflow states of the team", map[string]schema.Attribute{
						"id":    readOnlyString("The value for the state attributes of `linear_settings`"),
						"name":  readOnlyString("Name of the state"),
						"type":  readOnlyString("Kind of the state in Linear, for example `started` or `completed`"),
						"color": readOnlyString("Colour of the state"),
					}),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *LinearTeamsModel) error {
			lookupPath := withTicketLookupParameter(ticketLookupPath(data.OutboundIntegrationId, "linear/teams"), "search", data.Search)
			teams, hasMore, err := readTicketLookupPages[LinearTeamModel](ctx, client, lookupPath, "teams", cursorTicketLookupPage, linearLookupMaximumPages)
			if err != nil {
				return err
			}
			data.Teams = teams
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type LinearProjectModel struct {
	Id   string  `tfsdk:"id" json:"id"`
	Name *string `tfsdk:"name" json:"name"`
}

type LinearProjectsModel struct {
	OutboundIntegrationId types.String         `tfsdk:"outbound_integration_id"`
	TeamId                types.String         `tfsdk:"team_id"`
	Search                types.String         `tfsdk:"search"`
	Projects              []LinearProjectModel `tfsdk:"projects"`
	HasMore               types.Bool           `tfsdk:"has_more"`
}

func NewOutboundIntegrationLinearProjectsDataSource() datasource.DataSource {
	return &lookupDataSource[LinearProjectsModel]{
		name: "outbound_integration_linear_projects",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The projects of a Linear team a Linear integration can create issues in. Reads at most "+ticketLookupCap+" projects.", connectedToLinear),
			Attributes: ticketLookupAttributes("Linear", map[string]schema.Attribute{
				"team_id":  ticketLookupParameter("The id of the Linear team, from `allquiet_outbound_integration_linear_teams`"),
				"search":   ticketLookupSearch("Only projects whose name matches this text"),
				"has_more": ticketLookupHasMore("Whether the team has more projects than the " + ticketLookupCap + " that were read."),
				"projects": readOnlyList("List of projects", map[string]schema.Attribute{
					"id":   readOnlyString("The value for `project_id` of `linear_settings`"),
					"name": readOnlyString("Name of the project"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *LinearProjectsModel) error {
			lookupPath := AddQueryParam(ticketLookupPath(data.OutboundIntegrationId, "linear/projects"), "teamId", data.TeamId.ValueString())
			lookupPath = withTicketLookupParameter(lookupPath, "search", data.Search)
			projects, hasMore, err := readTicketLookupPages[LinearProjectModel](ctx, client, lookupPath, "projects", cursorTicketLookupPage, linearLookupMaximumPages)
			if err != nil {
				return err
			}
			data.Projects = projects
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type LinearLabelModel struct {
	Id    *string `tfsdk:"id" json:"id"`
	Name  *string `tfsdk:"name" json:"name"`
	Color *string `tfsdk:"color" json:"color"`
}

type LinearLabelsModel struct {
	OutboundIntegrationId types.String       `tfsdk:"outbound_integration_id"`
	TeamId                types.String       `tfsdk:"team_id"`
	Search                types.String       `tfsdk:"search"`
	Labels                []LinearLabelModel `tfsdk:"labels"`
	HasMore               types.Bool         `tfsdk:"has_more"`
}

func NewOutboundIntegrationLinearLabelsDataSource() datasource.DataSource {
	return &lookupDataSource[LinearLabelsModel]{
		name: "outbound_integration_linear_labels",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The issue labels of a Linear team together with the labels of the workspace. Reads at most "+ticketLookupCap+" labels.", connectedToLinear),
			Attributes: ticketLookupAttributes("Linear", map[string]schema.Attribute{
				"team_id":  ticketLookupParameter("The id of the Linear team, from `allquiet_outbound_integration_linear_teams`"),
				"search":   ticketLookupSearch("Only labels whose name matches this text"),
				"has_more": ticketLookupHasMore("Whether there are more labels than the " + ticketLookupCap + " that were read."),
				"labels": readOnlyList("List of labels", map[string]schema.Attribute{
					"id":    readOnlyString("The value for the label attributes of `linear_settings`"),
					"name":  readOnlyString("Name of the label"),
					"color": readOnlyString("Colour of the label"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *LinearLabelsModel) error {
			lookupPath := AddQueryParam(ticketLookupPath(data.OutboundIntegrationId, "linear/labels"), "teamId", data.TeamId.ValueString())
			lookupPath = withTicketLookupParameter(lookupPath, "search", data.Search)
			labels, hasMore, err := readTicketLookupPages[LinearLabelModel](ctx, client, lookupPath, "labels", cursorTicketLookupPage, linearLookupMaximumPages)
			if err != nil {
				return err
			}
			data.Labels = labels
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type GitHubRepositoryModel struct {
	Id       int64   `tfsdk:"id" json:"id"`
	FullName *string `tfsdk:"full_name" json:"fullName"`
	HtmlUrl  *string `tfsdk:"html_url" json:"htmlUrl"`
}

type GitHubRepositoriesModel struct {
	OutboundIntegrationId types.String            `tfsdk:"outbound_integration_id"`
	Search                types.String            `tfsdk:"search"`
	Repositories          []GitHubRepositoryModel `tfsdk:"repositories"`
	HasMore               types.Bool              `tfsdk:"has_more"`
}

func NewOutboundIntegrationGitHubRepositoriesDataSource() datasource.DataSource {
	return &lookupDataSource[GitHubRepositoriesModel]{
		name: "outbound_integration_github_repositories",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The GitHub repositories a GitHub integration can create issues in. Reads at most "+ticketLookupCap+" repositories.", connectedToGitHub),
			Attributes: ticketLookupAttributes("GitHub", map[string]schema.Attribute{
				"search":   ticketLookupSearch("Only repositories whose name matches this text"),
				"has_more": ticketLookupHasMore("Whether the installation has more repositories than the " + ticketLookupCap + " that were read."),
				"repositories": readOnlyList("List of repositories", map[string]schema.Attribute{
					"id":        ticketReadOnlyInt64("The value for `repository_id` of `github_settings`"),
					"full_name": readOnlyString("The repository as `owner/name`, the value for `repository_full_name` of `github_settings`"),
					"html_url":  readOnlyString("The page of the repository on GitHub"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *GitHubRepositoriesModel) error {
			lookupPath := withTicketLookupParameter(ticketLookupPath(data.OutboundIntegrationId, "github/repositories"), "search", data.Search)
			repositories, hasMore, err := readTicketLookupPages[GitHubRepositoryModel](ctx, client, lookupPath, "repositories", numberedTicketLookupPage, ticketLookupMaximumPages)
			if err != nil {
				return err
			}
			data.Repositories = repositories
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type TicketLabelModel struct {
	Name  string  `tfsdk:"name" json:"name"`
	Color *string `tfsdk:"color" json:"color"`
}

type GitHubLabelsModel struct {
	OutboundIntegrationId types.String       `tfsdk:"outbound_integration_id"`
	RepositoryFullName    types.String       `tfsdk:"repository_full_name"`
	Search                types.String       `tfsdk:"search"`
	Labels                []TicketLabelModel `tfsdk:"labels"`
	HasMore               types.Bool         `tfsdk:"has_more"`
}

func NewOutboundIntegrationGitHubLabelsDataSource() datasource.DataSource {
	return &lookupDataSource[GitHubLabelsModel]{
		name: "outbound_integration_github_labels",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The labels of a GitHub repository a GitHub integration can put on issues. Reads at most "+ticketLookupCap+" labels.", connectedToGitHub),
			Attributes: ticketLookupAttributes("GitHub", map[string]schema.Attribute{
				"repository_full_name": ticketLookupParameter("The repository as `owner/name`, from `allquiet_outbound_integration_github_repositories`"),
				"search":               ticketLookupSearch("Only labels whose name matches this text"),
				"has_more":             ticketLookupHasMore("Whether the repository has more labels than the " + ticketLookupCap + " that were read."),
				"labels": readOnlyList("List of labels", map[string]schema.Attribute{
					"name":  readOnlyString("The value for the label attributes of `github_settings`"),
					"color": readOnlyString("Colour of the label as six hexadecimal digits"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *GitHubLabelsModel) error {
			lookupPath := AddQueryParam(ticketLookupPath(data.OutboundIntegrationId, "github/labels"), "repositoryFullName", data.RepositoryFullName.ValueString())
			lookupPath = withTicketLookupParameter(lookupPath, "search", data.Search)
			labels, hasMore, err := readTicketLookupPages[TicketLabelModel](ctx, client, lookupPath, "labels", numberedTicketLookupPage, ticketLookupMaximumPages)
			if err != nil {
				return err
			}
			data.Labels = labels
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type GitLabProjectModel struct {
	Id                int64   `tfsdk:"id" json:"id"`
	PathWithNamespace *string `tfsdk:"path_with_namespace" json:"pathWithNamespace"`
	WebUrl            *string `tfsdk:"web_url" json:"webUrl"`
}

type GitLabProjectsModel struct {
	OutboundIntegrationId types.String         `tfsdk:"outbound_integration_id"`
	Search                types.String         `tfsdk:"search"`
	Projects              []GitLabProjectModel `tfsdk:"projects"`
	HasMore               types.Bool           `tfsdk:"has_more"`
}

func NewOutboundIntegrationGitLabProjectsDataSource() datasource.DataSource {
	return &lookupDataSource[GitLabProjectsModel]{
		name: "outbound_integration_gitlab_projects",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The GitLab projects a GitLab integration can create issues in: those the connected GitLab account is a member of. Reads at most "+ticketLookupCap+" projects.", connectedToGitLab),
			Attributes: ticketLookupAttributes("GitLab", map[string]schema.Attribute{
				"search":   ticketLookupSearch("Only projects whose name matches this text"),
				"has_more": ticketLookupHasMore("Whether the account has more projects than the " + ticketLookupCap + " that were read."),
				"projects": readOnlyList("List of projects", map[string]schema.Attribute{
					"id":                  ticketReadOnlyInt64("The value for `project_id` of `gitlab_settings`"),
					"path_with_namespace": readOnlyString("The path of the project with its group, the value for `project_path` of `gitlab_settings`"),
					"web_url":             readOnlyString("The page of the project on GitLab"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *GitLabProjectsModel) error {
			lookupPath := withTicketLookupParameter(ticketLookupPath(data.OutboundIntegrationId, "gitlab/projects"), "search", data.Search)
			projects, hasMore, err := readTicketLookupPages[GitLabProjectModel](ctx, client, lookupPath, "projects", numberedTicketLookupPage, ticketLookupMaximumPages)
			if err != nil {
				return err
			}
			data.Projects = projects
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type GitLabLabelsModel struct {
	OutboundIntegrationId types.String       `tfsdk:"outbound_integration_id"`
	ProjectId             types.Int64        `tfsdk:"project_id"`
	Search                types.String       `tfsdk:"search"`
	Labels                []TicketLabelModel `tfsdk:"labels"`
	HasMore               types.Bool         `tfsdk:"has_more"`
}

func NewOutboundIntegrationGitLabLabelsDataSource() datasource.DataSource {
	return &lookupDataSource[GitLabLabelsModel]{
		name: "outbound_integration_gitlab_labels",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The labels of a GitLab project. Reads at most "+ticketLookupCap+" labels.", connectedToGitLab),
			Attributes: ticketLookupAttributes("GitLab", map[string]schema.Attribute{
				"project_id": schema.Int64Attribute{
					Required:            true,
					MarkdownDescription: "The id of the GitLab project, from `allquiet_outbound_integration_gitlab_projects`",
					Validators:          []validator.Int64{int64validator.AtLeast(1)},
				},
				"search":   ticketLookupSearch("Only labels whose name matches this text"),
				"has_more": ticketLookupHasMore("Whether the project has more labels than the " + ticketLookupCap + " that were read."),
				"labels": readOnlyList("List of labels", map[string]schema.Attribute{
					"name":  readOnlyString("The value for the label attributes of `gitlab_settings`"),
					"color": readOnlyString("Colour of the label"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *GitLabLabelsModel) error {
			lookupPath := AddQueryParam(ticketLookupPath(data.OutboundIntegrationId, "gitlab/labels"), "projectId", strconv.FormatInt(data.ProjectId.ValueInt64(), 10))
			lookupPath = withTicketLookupParameter(lookupPath, "search", data.Search)
			labels, hasMore, err := readTicketLookupPages[TicketLabelModel](ctx, client, lookupPath, "labels", numberedTicketLookupPage, ticketLookupMaximumPages)
			if err != nil {
				return err
			}
			data.Labels = labels
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type SalesforceRecordTypeModel struct {
	Id            *string `tfsdk:"id" json:"id"`
	Name          *string `tfsdk:"name" json:"name"`
	DeveloperName *string `tfsdk:"developer_name" json:"developerName"`
}

type SalesforceRecordTypesModel struct {
	OutboundIntegrationId types.String                `tfsdk:"outbound_integration_id"`
	Search                types.String                `tfsdk:"search"`
	RecordTypes           []SalesforceRecordTypeModel `tfsdk:"record_types"`
	HasMore               types.Bool                  `tfsdk:"has_more"`
}

func NewOutboundIntegrationSalesforceRecordTypesDataSource() datasource.DataSource {
	return &lookupDataSource[SalesforceRecordTypesModel]{
		name: "outbound_integration_salesforce_record_types",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The active record types of the Case object a Salesforce integration can create cases with, sorted by name. Reads at most "+ticketLookupCap+" record types.", connectedToSalesforce),
			Attributes: ticketLookupAttributes("Salesforce", map[string]schema.Attribute{
				"search":   ticketLookupSearch("Only record types whose name contains this text"),
				"has_more": ticketLookupHasMore("Whether the organization has more record types than the " + ticketLookupCap + " that were read."),
				"record_types": readOnlyList("List of record types", map[string]schema.Attribute{
					"id":             readOnlyString("The value for `record_type_id` and `create_case_record_type_ids` of `salesforce_settings`"),
					"name":           readOnlyString("Name of the record type"),
					"developer_name": readOnlyString("API name of the record type"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *SalesforceRecordTypesModel) error {
			lookupPath := withTicketLookupParameter(ticketLookupPath(data.OutboundIntegrationId, "salesforce/record-types"), "search", data.Search)
			recordTypes, hasMore, err := readTicketLookupPages[SalesforceRecordTypeModel](ctx, client, lookupPath, "recordTypes", numberedTicketLookupPage, ticketLookupMaximumPages)
			if err != nil {
				return err
			}
			data.RecordTypes = recordTypes
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type SalesforceQueueModel struct {
	Id   *string `tfsdk:"id" json:"id"`
	Name *string `tfsdk:"name" json:"name"`
}

type SalesforceQueuesModel struct {
	OutboundIntegrationId types.String           `tfsdk:"outbound_integration_id"`
	Search                types.String           `tfsdk:"search"`
	Queues                []SalesforceQueueModel `tfsdk:"queues"`
	HasMore               types.Bool             `tfsdk:"has_more"`
}

func NewOutboundIntegrationSalesforceQueuesDataSource() datasource.DataSource {
	return &lookupDataSource[SalesforceQueuesModel]{
		name: "outbound_integration_salesforce_queues",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("The queues a Salesforce integration can assign cases to, sorted by name. Reads at most "+ticketLookupCap+" queues.", connectedToSalesforce),
			Attributes: ticketLookupAttributes("Salesforce", map[string]schema.Attribute{
				"search":   ticketLookupSearch("Only queues whose name contains this text"),
				"has_more": ticketLookupHasMore("Whether the organization has more queues than the " + ticketLookupCap + " that were read."),
				"queues": readOnlyList("List of queues", map[string]schema.Attribute{
					"id":   readOnlyString("The value for `queue_id` of `salesforce_settings`"),
					"name": readOnlyString("Name of the queue"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *SalesforceQueuesModel) error {
			lookupPath := withTicketLookupParameter(ticketLookupPath(data.OutboundIntegrationId, "salesforce/queues"), "search", data.Search)
			queues, hasMore, err := readTicketLookupPages[SalesforceQueueModel](ctx, client, lookupPath, "queues", numberedTicketLookupPage, ticketLookupMaximumPages)
			if err != nil {
				return err
			}
			data.Queues = queues
			data.HasMore = types.BoolValue(hasMore)
			return nil
		},
	}
}

type SalesforcePicklistValueModel struct {
	Value  *string `tfsdk:"value" json:"value"`
	Label  *string `tfsdk:"label" json:"label"`
	Active bool    `tfsdk:"active" json:"active"`
}

type SalesforceCaseFieldModel struct {
	ApiName string `tfsdk:"api_name" json:"apiName"`
	Label   string `tfsdk:"label" json:"label"`
}

type SalesforceOptionsModel struct {
	OutboundIntegrationId types.String                   `tfsdk:"outbound_integration_id" json:"-"`
	Statuses              []SalesforcePicklistValueModel `tfsdk:"statuses" json:"statuses"`
	Priorities            []SalesforcePicklistValueModel `tfsdk:"priorities" json:"priorities"`
	Origins               []SalesforcePicklistValueModel `tfsdk:"origins" json:"origins"`
	Fields                []SalesforceCaseFieldModel     `tfsdk:"fields" json:"fields"`
}

func salesforcePicklistValues(description string) schema.ListNestedAttribute {
	return readOnlyList(description, map[string]schema.Attribute{
		"value":  readOnlyString("The value to use in `salesforce_settings`"),
		"label":  readOnlyString("How Salesforce shows the value"),
		"active": ticketReadOnlyBool("Whether the value is active in Salesforce"),
	})
}

func NewOutboundIntegrationSalesforceOptionsDataSource() datasource.DataSource {
	return &lookupDataSource[SalesforceOptionsModel]{
		name: "outbound_integration_salesforce_options",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("What `salesforce_settings` can refer to: the active values of the Status, Priority and Origin picklists of the Case object, and the case fields that can be synced to an incident.", connectedToSalesforce),
			Attributes: ticketLookupAttributes("Salesforce", map[string]schema.Attribute{
				"statuses":   salesforcePicklistValues("List of case statuses"),
				"priorities": salesforcePicklistValues("List of case priorities"),
				"origins":    salesforcePicklistValues("List of case origins"),
				"fields": readOnlyList("The case fields that can be synced to an incident as attributes", map[string]schema.Attribute{
					"api_name": readOnlyString("API name of the field, as `hide_in_previews_field_names` of `salesforce_settings` takes it"),
					"label":    readOnlyString("How Salesforce shows the field"),
				}),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *SalesforceOptionsModel) error {
			response, err := getJSON[SalesforceOptionsModel](ctx, client, ticketLookupPath(data.OutboundIntegrationId, "salesforce/options"))
			if err != nil {
				return err
			}
			data.Statuses = response.Statuses
			data.Priorities = response.Priorities
			data.Origins = response.Origins
			data.Fields = response.Fields
			return nil
		},
	}
}

type SalesforcePackageStatusModel struct {
	OutboundIntegrationId        types.String `tfsdk:"outbound_integration_id" json:"-"`
	Installed                    types.Bool   `tfsdk:"installed"`
	Provisioned                  types.Bool   `tfsdk:"provisioned"`
	Error                        types.String `tfsdk:"error"`
	WrongPackage                 types.Bool   `tfsdk:"wrong_package"`
	UpdateAvailable              types.Bool   `tfsdk:"update_available"`
	InstalledPackageName         types.String `tfsdk:"installed_package_name"`
	InstalledPackageVersionLabel types.String `tfsdk:"installed_package_version_label"`
	ExpectedPackageName          types.String `tfsdk:"expected_package_name"`
	PackageInstallUrl            types.String `tfsdk:"package_install_url"`
}

type salesforcePackageStatusResponse struct {
	Installed                    bool    `json:"installed"`
	Provisioned                  bool    `json:"provisioned"`
	Error                        *string `json:"error"`
	WrongPackage                 bool    `json:"wrongPackage"`
	UpdateAvailable              bool    `json:"updateAvailable"`
	InstalledPackageName         *string `json:"installedPackageName"`
	InstalledPackageVersionLabel *string `json:"installedPackageVersionLabel"`
	ExpectedPackageName          *string `json:"expectedPackageName"`
	PackageInstallUrl            *string `json:"packageInstallUrl"`
}

func NewOutboundIntegrationSalesforcePackageStatusDataSource() datasource.DataSource {
	return &lookupDataSource[SalesforcePackageStatusModel]{
		name: "outbound_integration_salesforce_package_status",
		schema: schema.Schema{
			MarkdownDescription: ticketLookupDescription("Whether the All Quiet package is installed in the Salesforce organization of a Salesforce integration, whether it is the expected package and version, and whether its webhook to All Quiet is set up. All Quiet asks Salesforce on every read and changes nothing.", connectedToSalesforce),
			Attributes: ticketLookupAttributes("Salesforce", map[string]schema.Attribute{
				"installed":                       ticketReadOnlyBool("Whether a package is installed in the Salesforce organization"),
				"provisioned":                     ticketReadOnlyBool("Whether the webhook of the package to All Quiet is set up. An administrator sets it up again in the All Quiet web app when it is not."),
				"error":                           readOnlyString("Why the package is not ready, when Salesforce or All Quiet gave a reason"),
				"wrong_package":                   ticketReadOnlyBool("True when a package is installed that is not the one All Quiet expects"),
				"update_available":                ticketReadOnlyBool("Whether a newer version of the package can be installed"),
				"installed_package_name":          readOnlyString("Name of the installed package"),
				"installed_package_version_label": readOnlyString("Version of the installed package, as Salesforce shows it"),
				"expected_package_name":           readOnlyString("Name of the package All Quiet expects"),
				"package_install_url":             readOnlyString("Where an administrator of the Salesforce organization installs the package"),
			}),
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *SalesforcePackageStatusModel) error {
			response, err := getJSON[salesforcePackageStatusResponse](ctx, client, ticketLookupPath(data.OutboundIntegrationId, "salesforce/package-status"))
			if err != nil {
				return err
			}
			data.Installed = types.BoolValue(response.Installed)
			data.Provisioned = types.BoolValue(response.Provisioned)
			data.Error = types.StringPointerValue(response.Error)
			data.WrongPackage = types.BoolValue(response.WrongPackage)
			data.UpdateAvailable = types.BoolValue(response.UpdateAvailable)
			data.InstalledPackageName = types.StringPointerValue(response.InstalledPackageName)
			data.InstalledPackageVersionLabel = types.StringPointerValue(response.InstalledPackageVersionLabel)
			data.ExpectedPackageName = types.StringPointerValue(response.ExpectedPackageName)
			data.PackageInstallUrl = types.StringPointerValue(response.PackageInstallUrl)
			return nil
		},
	}
}
