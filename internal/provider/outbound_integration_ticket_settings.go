// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var salesforceDeleteCaseActions = []string{"Discard", "Archive", "Resolve", "Nothing"}

type JiraSettings struct {
	CloudId                      types.String                      `tfsdk:"cloud_id"`
	ProjectId                    types.String                      `tfsdk:"project_id"`
	IssueCreateTypeId            types.String                      `tfsdk:"issue_create_type_id"`
	IssueCreateStatusId          types.String                      `tfsdk:"issue_create_status_id"`
	IssueUpdateResolvedStatusId  types.String                      `tfsdk:"issue_update_resolved_status_id"`
	IssueUpdateOpenStatusId      types.String                      `tfsdk:"issue_update_open_status_id"`
	ResolveStatusIds             types.List                        `tfsdk:"resolve_status_ids"`
	UnresolveStatusIds           types.List                        `tfsdk:"unresolve_status_ids"`
	CreateIssueEnabled           types.Bool                        `tfsdk:"create_issue_enabled"`
	CreateIssueOnUpdateEnabled   types.Bool                        `tfsdk:"create_issue_on_update_enabled"`
	CreateIssueStatusIds         types.List                        `tfsdk:"create_issue_status_ids"`
	CreateIssueStatusIdsResolved types.List                        `tfsdk:"create_issue_status_ids_resolved"`
	CreateIssueLabels            types.List                        `tfsdk:"create_issue_labels"`
	CreateIssueTypeIds           types.List                        `tfsdk:"create_issue_type_ids"`
	CreateIssuePriorityIds       types.List                        `tfsdk:"create_issue_priority_ids"`
	SeverityCriticalPriorityIds  types.List                        `tfsdk:"severity_critical_priority_ids"`
	SeverityWarningPriorityIds   types.List                        `tfsdk:"severity_warning_priority_ids"`
	SeverityMinorPriorityIds     types.List                        `tfsdk:"severity_minor_priority_ids"`
	IssuePriorityIdCritical      types.String                      `tfsdk:"issue_priority_id_critical"`
	IssuePriorityIdWarning       types.String                      `tfsdk:"issue_priority_id_warning"`
	IssuePriorityIdMinor         types.String                      `tfsdk:"issue_priority_id_minor"`
	SyncCustomFieldIds           types.List                        `tfsdk:"sync_custom_field_ids"`
	CreateIssueCustomFieldValues []JiraCreateIssueCustomFieldValue `tfsdk:"create_issue_custom_field_values"`
}

type JiraCreateIssueCustomFieldValue struct {
	FieldId types.String `tfsdk:"field_id"`
	Type    types.String `tfsdk:"type"`
	Value   types.String `tfsdk:"value"`
	Values  types.List   `tfsdk:"values"`
}

type jiraSettings struct {
	CloudId                      *string                            `json:"cloudId"`
	ProjectId                    *string                            `json:"projectId"`
	IssueCreateTypeId            *string                            `json:"issueCreateTypeId"`
	IssueCreateStatusId          *string                            `json:"issueCreateStatusId"`
	IssueUpdateResolvedStatusId  *string                            `json:"issueUpdateResolvedStatusId"`
	IssueUpdateOpenStatusId      *string                            `json:"issueUpdateOpenStatusId"`
	ResolveStatusIds             *[]string                          `json:"resolveStatusIds"`
	UnresolveStatusIds           *[]string                          `json:"unresolveStatusIds"`
	CreateIssueEnabled           *bool                              `json:"createIssueEnabled"`
	CreateIssueOnUpdateEnabled   *bool                              `json:"createIssueOnUpdateEnabled"`
	CreateIssueStatusIds         *[]string                          `json:"createIssueStatusIds"`
	CreateIssueStatusIdsResolved *[]string                          `json:"createIssueStatusIdsResolved"`
	CreateIssueLabels            *[]string                          `json:"createIssueLabels"`
	CreateIssueTypeIds           *[]string                          `json:"createIssueTypeIds"`
	CreateIssuePriorityIds       *[]string                          `json:"createIssuePriorityIds"`
	SeverityCriticalPriorityIds  *[]string                          `json:"severityCriticalPriorityIds"`
	SeverityWarningPriorityIds   *[]string                          `json:"severityWarningPriorityIds"`
	SeverityMinorPriorityIds     *[]string                          `json:"severityMinorPriorityIds"`
	IssuePriorityIdCritical      *string                            `json:"issuePriorityIdCritical"`
	IssuePriorityIdWarning       *string                            `json:"issuePriorityIdWarning"`
	IssuePriorityIdMinor         *string                            `json:"issuePriorityIdMinor"`
	SyncCustomFieldIds           *[]string                          `json:"syncCustomFieldIds"`
	CreateIssueCustomFieldValues *[]jiraCreateIssueCustomFieldValue `json:"createIssueCustomFieldValues"`
}

type jiraCreateIssueCustomFieldValue struct {
	FieldId *string   `json:"fieldId"`
	Type    *string   `json:"type"`
	Value   *string   `json:"value"`
	Values  *[]string `json:"values"`
}

type LinearSettings struct {
	TeamId                             types.String `tfsdk:"team_id"`
	ProjectId                          types.String `tfsdk:"project_id"`
	IssueCreateStateId                 types.String `tfsdk:"issue_create_state_id"`
	ResolveStateIds                    types.List   `tfsdk:"resolve_state_ids"`
	UnresolveStateIds                  types.List   `tfsdk:"unresolve_state_ids"`
	IssueUpdateResolvedStateId         types.String `tfsdk:"issue_update_resolved_state_id"`
	IssueUpdateOpenStateId             types.String `tfsdk:"issue_update_open_state_id"`
	IssueCreateLabelIds                types.List   `tfsdk:"issue_create_label_ids"`
	CreateIssueStateIdsResolved        types.List   `tfsdk:"create_issue_state_ids_resolved"`
	CreateIssueStateIds                types.List   `tfsdk:"create_issue_state_ids"`
	CreateIssueLabelIds                types.List   `tfsdk:"create_issue_label_ids"`
	CreateIssueEnabled                 types.Bool   `tfsdk:"create_issue_enabled"`
	CreateIssueOnUpdateEnabled         types.Bool   `tfsdk:"create_issue_on_update_enabled"`
	CreateIssuePriorities              types.List   `tfsdk:"create_issue_priorities"`
	PriorityForCritical                types.Int64  `tfsdk:"priority_for_critical"`
	PriorityForWarning                 types.Int64  `tfsdk:"priority_for_warning"`
	PriorityForMinor                   types.Int64  `tfsdk:"priority_for_minor"`
	IncidentSeverityCriticalPriorities types.List   `tfsdk:"incident_severity_critical_priorities"`
	IncidentSeverityWarningPriorities  types.List   `tfsdk:"incident_severity_warning_priorities"`
	IncidentSeverityMinorPriorities    types.List   `tfsdk:"incident_severity_minor_priorities"`
}

type linearSettings struct {
	TeamId                             *string   `json:"teamId"`
	ProjectId                          *string   `json:"projectId"`
	IssueCreateStateId                 *string   `json:"issueCreateStateId"`
	ResolveStateIds                    *[]string `json:"resolveStateIds"`
	UnresolveStateIds                  *[]string `json:"unresolveStateIds"`
	IssueUpdateResolvedStateId         *string   `json:"issueUpdateResolvedStateId"`
	IssueUpdateOpenStateId             *string   `json:"issueUpdateOpenStateId"`
	IssueCreateLabelIds                *[]string `json:"issueCreateLabelIds"`
	CreateIssueStateIdsResolved        *[]string `json:"createIssueStateIdsResolved"`
	CreateIssueStateIds                *[]string `json:"createIssueStateIds"`
	CreateIssueLabelIds                *[]string `json:"createIssueLabelIds"`
	CreateIssueEnabled                 *bool     `json:"createIssueEnabled"`
	CreateIssueOnUpdateEnabled         *bool     `json:"createIssueOnUpdateEnabled"`
	CreateIssuePriorities              *[]int64  `json:"createIssuePriorities"`
	PriorityForCritical                *int64    `json:"priorityForCritical"`
	PriorityForWarning                 *int64    `json:"priorityForWarning"`
	PriorityForMinor                   *int64    `json:"priorityForMinor"`
	IncidentSeverityCriticalPriorities *[]int64  `json:"incidentSeverityCriticalPriorities"`
	IncidentSeverityWarningPriorities  *[]int64  `json:"incidentSeverityWarningPriorities"`
	IncidentSeverityMinorPriorities    *[]int64  `json:"incidentSeverityMinorPriorities"`
}

type GitHubSettings struct {
	RepositoryFullName            types.String `tfsdk:"repository_full_name"`
	RepositoryId                  types.Int64  `tfsdk:"repository_id"`
	IssueCreateState              types.String `tfsdk:"issue_create_state"`
	IssueCreateLabelNames         types.List   `tfsdk:"issue_create_label_names"`
	IssueUpdateResolvedState      types.String `tfsdk:"issue_update_resolved_state"`
	IssueUpdateOpenState          types.String `tfsdk:"issue_update_open_state"`
	ResolveStateNames             types.List   `tfsdk:"resolve_state_names"`
	UnresolveStateNames           types.List   `tfsdk:"unresolve_state_names"`
	CreateIssueEnabled            types.Bool   `tfsdk:"create_issue_enabled"`
	CreateIssueOnUpdateEnabled    types.Bool   `tfsdk:"create_issue_on_update_enabled"`
	CreateIssueStateNames         types.List   `tfsdk:"create_issue_state_names"`
	CreateIssueStateNamesResolved types.List   `tfsdk:"create_issue_state_names_resolved"`
	CreateIssueLabelNames         types.List   `tfsdk:"create_issue_label_names"`
	SyncCommentsToGitHub          types.Bool   `tfsdk:"sync_comments_to_github"`
}

type gitHubSettings struct {
	RepositoryFullName            *string   `json:"repositoryFullName"`
	RepositoryId                  *int64    `json:"repositoryId"`
	IssueCreateState              *string   `json:"issueCreateState"`
	IssueCreateLabelNames         *[]string `json:"issueCreateLabelNames"`
	IssueUpdateResolvedState      *string   `json:"issueUpdateResolvedState"`
	IssueUpdateOpenState          *string   `json:"issueUpdateOpenState"`
	ResolveStateNames             *[]string `json:"resolveStateNames"`
	UnresolveStateNames           *[]string `json:"unresolveStateNames"`
	CreateIssueEnabled            *bool     `json:"createIssueEnabled"`
	CreateIssueOnUpdateEnabled    *bool     `json:"createIssueOnUpdateEnabled"`
	CreateIssueStateNames         *[]string `json:"createIssueStateNames"`
	CreateIssueStateNamesResolved *[]string `json:"createIssueStateNamesResolved"`
	CreateIssueLabelNames         *[]string `json:"createIssueLabelNames"`
	SyncCommentsToGitHub          *bool     `json:"syncCommentsToGitHub"`
}

type GitLabSettings struct {
	ProjectPath                   types.String `tfsdk:"project_path"`
	ProjectId                     types.Int64  `tfsdk:"project_id"`
	IssueType                     types.String `tfsdk:"issue_type"`
	IssueCreateState              types.String `tfsdk:"issue_create_state"`
	IssueCreateLabelNames         types.List   `tfsdk:"issue_create_label_names"`
	IssueUpdateResolvedState      types.String `tfsdk:"issue_update_resolved_state"`
	IssueUpdateOpenState          types.String `tfsdk:"issue_update_open_state"`
	ResolveStateNames             types.List   `tfsdk:"resolve_state_names"`
	UnresolveStateNames           types.List   `tfsdk:"unresolve_state_names"`
	CreateIssueEnabled            types.Bool   `tfsdk:"create_issue_enabled"`
	CreateIssueOnUpdateEnabled    types.Bool   `tfsdk:"create_issue_on_update_enabled"`
	CreateIssueTypeNames          types.List   `tfsdk:"create_issue_type_names"`
	CreateIssueStateNames         types.List   `tfsdk:"create_issue_state_names"`
	CreateIssueStateNamesResolved types.List   `tfsdk:"create_issue_state_names_resolved"`
	CreateIssueLabelNames         types.List   `tfsdk:"create_issue_label_names"`
	CreateIssuePriorities         types.List   `tfsdk:"create_issue_priorities"`
	SyncCommentsToGitLab          types.Bool   `tfsdk:"sync_comments_to_gitlab"`
}

type gitLabSettings struct {
	ProjectPath                   *string   `json:"projectPath"`
	ProjectId                     *int64    `json:"projectId"`
	IssueType                     *string   `json:"issueType"`
	IssueCreateState              *string   `json:"issueCreateState"`
	IssueCreateLabelNames         *[]string `json:"issueCreateLabelNames"`
	IssueUpdateResolvedState      *string   `json:"issueUpdateResolvedState"`
	IssueUpdateOpenState          *string   `json:"issueUpdateOpenState"`
	ResolveStateNames             *[]string `json:"resolveStateNames"`
	UnresolveStateNames           *[]string `json:"unresolveStateNames"`
	CreateIssueEnabled            *bool     `json:"createIssueEnabled"`
	CreateIssueOnUpdateEnabled    *bool     `json:"createIssueOnUpdateEnabled"`
	CreateIssueTypeNames          *[]string `json:"createIssueTypeNames"`
	CreateIssueStateNames         *[]string `json:"createIssueStateNames"`
	CreateIssueStateNamesResolved *[]string `json:"createIssueStateNamesResolved"`
	CreateIssueLabelNames         *[]string `json:"createIssueLabelNames"`
	CreateIssuePriorities         *[]int64  `json:"createIssuePriorities"`
	SyncCommentsToGitLab          *bool     `json:"syncCommentsToGitLab"`
}

type SalesforceSettings struct {
	RecordTypeId                  types.String `tfsdk:"record_type_id"`
	QueueId                       types.String `tfsdk:"queue_id"`
	CaseCreateStatus              types.String `tfsdk:"case_create_status"`
	CaseCreatePriority            types.String `tfsdk:"case_create_priority"`
	CaseCreateOrigin              types.String `tfsdk:"case_create_origin"`
	CasePriorityCritical          types.String `tfsdk:"case_priority_critical"`
	CasePriorityWarning           types.String `tfsdk:"case_priority_warning"`
	CasePriorityMinor             types.String `tfsdk:"case_priority_minor"`
	CaseUpdateResolvedStatus      types.String `tfsdk:"case_update_resolved_status"`
	CaseUpdateOpenStatus          types.String `tfsdk:"case_update_open_status"`
	ResolveStatusNames            types.List   `tfsdk:"resolve_status_names"`
	UnresolveStatusNames          types.List   `tfsdk:"unresolve_status_names"`
	SeverityCriticalPriorityNames types.List   `tfsdk:"severity_critical_priority_names"`
	SeverityWarningPriorityNames  types.List   `tfsdk:"severity_warning_priority_names"`
	SeverityMinorPriorityNames    types.List   `tfsdk:"severity_minor_priority_names"`
	HideInPreviewsFieldNames      types.List   `tfsdk:"hide_in_previews_field_names"`
	CreateCaseEnabled             types.Bool   `tfsdk:"create_case_enabled"`
	CreateCaseOnUpdateEnabled     types.Bool   `tfsdk:"create_case_on_update_enabled"`
	CreateCaseStatusNames         types.List   `tfsdk:"create_case_status_names"`
	CreateCaseStatusNamesResolved types.List   `tfsdk:"create_case_status_names_resolved"`
	CreateCasePriorityNames       types.List   `tfsdk:"create_case_priority_names"`
	CreateCaseRecordTypeIds       types.List   `tfsdk:"create_case_record_type_ids"`
	DeleteCaseAction              types.String `tfsdk:"delete_case_action"`
	LoginHost                     types.String `tfsdk:"login_host"`
}

type salesforceSettings struct {
	RecordTypeId                  *string   `json:"recordTypeId"`
	QueueId                       *string   `json:"queueId"`
	CaseCreateStatus              *string   `json:"caseCreateStatus"`
	CaseCreatePriority            *string   `json:"caseCreatePriority"`
	CaseCreateOrigin              *string   `json:"caseCreateOrigin"`
	CasePriorityCritical          *string   `json:"casePriorityCritical"`
	CasePriorityWarning           *string   `json:"casePriorityWarning"`
	CasePriorityMinor             *string   `json:"casePriorityMinor"`
	CaseUpdateResolvedStatus      *string   `json:"caseUpdateResolvedStatus"`
	CaseUpdateOpenStatus          *string   `json:"caseUpdateOpenStatus"`
	ResolveStatusNames            *[]string `json:"resolveStatusNames"`
	UnresolveStatusNames          *[]string `json:"unresolveStatusNames"`
	SeverityCriticalPriorityNames *[]string `json:"severityCriticalPriorityNames"`
	SeverityWarningPriorityNames  *[]string `json:"severityWarningPriorityNames"`
	SeverityMinorPriorityNames    *[]string `json:"severityMinorPriorityNames"`
	HideInPreviewsFieldNames      *[]string `json:"hideInPreviewsFieldNames"`
	CreateCaseEnabled             *bool     `json:"createCaseEnabled"`
	CreateCaseOnUpdateEnabled     *bool     `json:"createCaseOnUpdateEnabled"`
	CreateCaseStatusNames         *[]string `json:"createCaseStatusNames"`
	CreateCaseStatusNamesResolved *[]string `json:"createCaseStatusNamesResolved"`
	CreateCasePriorityNames       *[]string `json:"createCasePriorityNames"`
	CreateCaseRecordTypeIds       *[]string `json:"createCaseRecordTypeIds"`
	DeleteCaseAction              *string   `json:"deleteCaseAction"`
	LoginHost                     *string   `json:"loginHost"`
}

func ticketSettingsDescription(what string, integrationType string) string {
	return what + " Only applicable when type is '" + integrationType + "'. Without this block Terraform leaves the settings as they are in All Quiet; removing the block does not reset them. An attribute that is left out of the block is cleared. An import reads the settings into the state, so the first plan after it shows what your configuration changes or removes; without the block that plan removes them from the state only."
}

func ticketText(description string) schema.StringAttribute {
	return schema.StringAttribute{MarkdownDescription: description, Optional: true}
}

func ticketSwitch(description string) schema.BoolAttribute {
	return schema.BoolAttribute{MarkdownDescription: description, Optional: true}
}

func ticketTexts(description string) schema.ListAttribute {
	return schema.ListAttribute{MarkdownDescription: description, Optional: true, ElementType: types.StringType}
}

func ticketNumbers(description string) schema.ListAttribute {
	return schema.ListAttribute{MarkdownDescription: description, Optional: true, ElementType: types.Int64Type}
}

// All Quiet keeps the site and project of Jira, the repository of GitHub and the project of GitLab when a request
// leaves them out, and returns them.
func ticketTextAllQuietKeeps(description string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description + " All Quiet keeps the stored value when the attribute is removed.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
}

func ticketNumberAllQuietKeeps(description string) schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: description + " All Quiet keeps the stored value when the attribute is removed.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
	}
}

func jiraSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: ticketSettingsDescription("Project, field mapping and filters of a Jira integration. The ids come from the `allquiet_outbound_integration_jira_*` data sources, which need the integration to be connected to Jira in the All Quiet web app.", "Jira"),
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"cloud_id":                         ticketTextAllQuietKeeps("The cloud id of the Jira site (see the data source `allquiet_outbound_integration_jira_resources`). All Quiet accepts a site only when the Jira connection of the integration can reach it, so create the integration without it, connect it to Jira in the web app and set it afterwards; before that the apply fails with \"Connect the integration to Jira before choosing a site.\""),
			"project_id":                       ticketTextAllQuietKeeps("The numeric id of the Jira project issues are created in (see the data source `allquiet_outbound_integration_jira_projects`). It needs `cloud_id`, and All Quiet accepts only a project that the Jira connection of the integration can read on that site."),
			"issue_create_type_id":             ticketText("The issue type of an issue All Quiet creates."),
			"issue_create_status_id":           ticketText("The status of an issue All Quiet creates."),
			"issue_update_resolved_status_id":  ticketText("The status All Quiet moves the issue to when the incident is resolved."),
			"issue_update_open_status_id":      ticketText("The status All Quiet moves the issue to when the incident is open again."),
			"resolve_status_ids":               ticketTexts("Issue statuses that resolve the incident when the issue reaches one of them in Jira."),
			"unresolve_status_ids":             ticketTexts("Issue statuses that open the incident again when the issue reaches one of them in Jira."),
			"create_issue_enabled":             ticketSwitch("If true, an issue that is created in Jira creates an incident."),
			"create_issue_on_update_enabled":   ticketSwitch("If true, an issue that is updated in Jira and has no incident yet creates one."),
			"create_issue_status_ids":          ticketTexts("Only issues in one of these statuses create an open incident."),
			"create_issue_status_ids_resolved": ticketTexts("Issues in one of these statuses create a resolved incident."),
			"create_issue_labels":              ticketTexts("Only issues with one of these labels create an incident."),
			"create_issue_type_ids":            ticketTexts("Only issues of one of these issue types create an incident."),
			"create_issue_priority_ids":        ticketTexts("Only issues with one of these priorities create an incident."),
			"severity_critical_priority_ids":   ticketTexts("Jira priorities that make an incident created from an issue critical."),
			"severity_warning_priority_ids":    ticketTexts("Jira priorities that make an incident created from an issue a warning."),
			"severity_minor_priority_ids":      ticketTexts("Jira priorities that make an incident created from an issue minor."),
			"issue_priority_id_critical":       ticketText("The Jira priority of an issue All Quiet creates for a critical incident."),
			"issue_priority_id_warning":        ticketText("The Jira priority of an issue All Quiet creates for a warning."),
			"issue_priority_id_minor":          ticketText("The Jira priority of an issue All Quiet creates for a minor incident."),
			"sync_custom_field_ids":            ticketTexts("Jira fields that are synchronized to the incident as attributes. All Quiet checks them against Jira, so the integration must be connected first; before that the apply fails with \"No Jira access token found.\""),
			"create_issue_custom_field_values": schema.ListNestedAttribute{
				MarkdownDescription: "Values All Quiet fills custom fields with when it creates an issue. All Quiet checks the fields against Jira, so the integration must be connected first, and `cloud_id`, `project_id` and `issue_create_type_id` must be set. The fields of an issue type are in the data source `allquiet_outbound_integration_jira_create_meta`.",
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"field_id": schema.StringAttribute{MarkdownDescription: "The id of the Jira field, for example `customfield_10001`.", Required: true},
						"type":     ticketText("The kind of value the field takes, as `editor_type` of the data source `allquiet_outbound_integration_jira_create_meta` reports it: Text, Number, Date, DateTime, Option, OptionArray, StringArray or Labels."),
						"value":    ticketText("The value of a field that takes one value. For an option it is the id of the option."),
						"values":   ticketTexts("The values of a field that takes several."),
					},
				},
			},
		},
	}
}

// Without a Linear team All Quiet stores nothing that depends on the team.
func needsLinearTeam() path.Expression {
	return path.MatchRelative().AtParent().AtName("team_id")
}

func linearTeamText(description string) schema.StringAttribute {
	attribute := ticketText(description + " Needs `team_id`.")
	attribute.Validators = []validator.String{stringvalidator.AlsoRequires(needsLinearTeam())}
	return attribute
}

func linearTeamTexts(description string) schema.ListAttribute {
	attribute := ticketTexts(description + " Needs `team_id`.")
	attribute.Validators = []validator.List{listvalidator.AlsoRequires(needsLinearTeam())}
	return attribute
}

func linearTeamNumbers(description string) schema.ListAttribute {
	attribute := ticketNumbers(description + " Needs `team_id`.")
	attribute.Validators = []validator.List{listvalidator.AlsoRequires(needsLinearTeam())}
	return attribute
}

func linearTeamNumber(description string) schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: description + " Needs `team_id`.",
		Optional:            true,
		Validators:          []validator.Int64{int64validator.AlsoRequires(needsLinearTeam())},
	}
}

func linearSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: ticketSettingsDescription("Team, state mapping and filters of a Linear integration. The ids come from the `allquiet_outbound_integration_linear_*` data sources, which need the integration to be connected to Linear in the All Quiet web app. On a connected integration All Quiet drops states, labels, a project and priorities that the Linear team does not have, and Terraform then reports the difference.", "Linear"),
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"team_id": schema.StringAttribute{
				MarkdownDescription: "The id of the Linear team issues are created in.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"project_id":                            linearTeamText("The id of the Linear project issues are created in."),
			"issue_create_state_id":                 linearTeamText("The workflow state of an issue All Quiet creates."),
			"resolve_state_ids":                     linearTeamTexts("Workflow states that resolve the incident when the issue reaches one of them in Linear."),
			"unresolve_state_ids":                   linearTeamTexts("Workflow states that open the incident again when the issue reaches one of them in Linear."),
			"issue_update_resolved_state_id":        linearTeamText("The workflow state All Quiet moves the issue to when the incident is resolved."),
			"issue_update_open_state_id":            linearTeamText("The workflow state All Quiet moves the issue to when the incident is open again."),
			"issue_create_label_ids":                linearTeamTexts("Labels of an issue All Quiet creates."),
			"create_issue_state_ids_resolved":       linearTeamTexts("Issues in one of these workflow states create a resolved incident."),
			"create_issue_state_ids":                linearTeamTexts("Only issues in one of these workflow states create an open incident."),
			"create_issue_label_ids":                linearTeamTexts("Only issues with one of these labels create an incident."),
			"create_issue_enabled":                  ticketSwitch("If true, an issue that is created in Linear creates an incident."),
			"create_issue_on_update_enabled":        ticketSwitch("If true, an issue that is updated in Linear and has no incident yet creates one."),
			"create_issue_priorities":               ticketNumbers("Only issues with one of these Linear priorities create an incident."),
			"priority_for_critical":                 linearTeamNumber("The Linear priority of an issue All Quiet creates for a critical incident."),
			"priority_for_warning":                  linearTeamNumber("The Linear priority of an issue All Quiet creates for a warning."),
			"priority_for_minor":                    linearTeamNumber("The Linear priority of an issue All Quiet creates for a minor incident."),
			"incident_severity_critical_priorities": linearTeamNumbers("Linear priorities that make an incident created from an issue critical."),
			"incident_severity_warning_priorities":  linearTeamNumbers("Linear priorities that make an incident created from an issue a warning."),
			"incident_severity_minor_priorities":    linearTeamNumbers("Linear priorities that make an incident created from an issue minor."),
		},
	}
}

func gitHubSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: ticketSettingsDescription("Repository, state mapping and filters of a GitHub integration. Repositories and labels come from the `allquiet_outbound_integration_github_*` data sources, which need the GitHub App to be installed for the integration in the All Quiet web app.", "GitHub"),
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"repository_full_name":              ticketTextAllQuietKeeps("The repository issues are created in, as `owner/name`. It must be the name of the repository with `repository_id`; All Quiet stores it as GitHub spells it, and a configuration that differs only in upper and lower case plans no change."),
			"repository_id":                     ticketNumberAllQuietKeeps("The id of that repository on GitHub (see the data source `allquiet_outbound_integration_github_repositories`). All Quiet accepts a repository only when the GitHub App installation of the integration can access it, so create the integration without it, install the GitHub App for it in the web app and set it afterwards; before that the apply fails with \"Connect the integration to GitHub before choosing a repository.\""),
			"issue_create_state":                ticketText("The state of an issue All Quiet creates, for example `open`."),
			"issue_create_label_names":          ticketTexts("Labels of an issue All Quiet creates."),
			"issue_update_resolved_state":       ticketText("The state All Quiet sets on the issue when the incident is resolved, for example `closed`."),
			"issue_update_open_state":           ticketText("The state All Quiet sets on the issue when the incident is open again."),
			"resolve_state_names":               ticketTexts("Issue states that resolve the incident when the issue reaches one of them on GitHub."),
			"unresolve_state_names":             ticketTexts("Issue states that open the incident again when the issue reaches one of them on GitHub."),
			"create_issue_enabled":              ticketSwitch("If true, an issue that is created on GitHub creates an incident."),
			"create_issue_on_update_enabled":    ticketSwitch("If true, an issue that is updated on GitHub and has no incident yet creates one."),
			"create_issue_state_names":          ticketTexts("Only issues in one of these states create an open incident."),
			"create_issue_state_names_resolved": ticketTexts("Issues in one of these states create a resolved incident."),
			"create_issue_label_names":          ticketTexts("Only issues with one of these labels create an incident."),
			"sync_comments_to_github":           ticketSwitch("If true, comments on the incident are written to the issue."),
		},
	}
}

func gitLabSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: ticketSettingsDescription("Project, state mapping and filters of a GitLab integration. Projects and labels come from the `allquiet_outbound_integration_gitlab_*` data sources, which need the integration to be connected to GitLab in the All Quiet web app.", "GitLab"),
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"project_path":                      ticketTextAllQuietKeeps("The project issues are created in, as its path with the group."),
			"project_id":                        ticketNumberAllQuietKeeps("The id of that project on GitLab."),
			"issue_type":                        ticketText("The type of an issue All Quiet creates, for example `issue` or `incident`."),
			"issue_create_state":                ticketText("The state of an issue All Quiet creates."),
			"issue_create_label_names":          ticketTexts("Labels of an issue All Quiet creates."),
			"issue_update_resolved_state":       ticketText("The state All Quiet sets on the issue when the incident is resolved."),
			"issue_update_open_state":           ticketText("The state All Quiet sets on the issue when the incident is open again."),
			"resolve_state_names":               ticketTexts("Issue states that resolve the incident when the issue reaches one of them on GitLab."),
			"unresolve_state_names":             ticketTexts("Issue states that open the incident again when the issue reaches one of them on GitLab."),
			"create_issue_enabled":              ticketSwitch("If true, an issue that is created on GitLab creates an incident."),
			"create_issue_on_update_enabled":    ticketSwitch("If true, an issue that is updated on GitLab and has no incident yet creates one."),
			"create_issue_type_names":           ticketTexts("Only issues of one of these types create an incident."),
			"create_issue_state_names":          ticketTexts("Only issues in one of these states create an open incident."),
			"create_issue_state_names_resolved": ticketTexts("Issues in one of these states create a resolved incident."),
			"create_issue_label_names":          ticketTexts("Only issues with one of these labels create an incident."),
			"create_issue_priorities":           ticketNumbers("Only issues with one of these priorities create an incident."),
			"sync_comments_to_gitlab":           ticketSwitch("If true, comments on the incident are written to the issue."),
		},
	}
}

func salesforceSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: ticketSettingsDescription("Case mapping and filters of a Salesforce integration. Record types, queues and picklist values come from the `allquiet_outbound_integration_salesforce_*` data sources, which need the integration to be connected to Salesforce in the All Quiet web app.", "Salesforce"),
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"record_type_id":                    ticketText("The record type of a case All Quiet creates."),
			"queue_id":                          ticketText("The queue a case All Quiet creates is assigned to."),
			"case_create_status":                ticketText("The status of a case All Quiet creates."),
			"case_create_priority":              ticketText("The priority of a case All Quiet creates when no priority is mapped to the severity."),
			"case_create_origin":                ticketText("The origin of a case All Quiet creates."),
			"case_priority_critical":            ticketText("The priority of a case All Quiet creates for a critical incident."),
			"case_priority_warning":             ticketText("The priority of a case All Quiet creates for a warning."),
			"case_priority_minor":               ticketText("The priority of a case All Quiet creates for a minor incident."),
			"case_update_resolved_status":       ticketText("The status All Quiet sets on the case when the incident is resolved. It cannot be one of `unresolve_status_names`."),
			"case_update_open_status":           ticketText("The status All Quiet sets on the case when the incident is open again. It cannot be one of `resolve_status_names`."),
			"resolve_status_names":              ticketTexts("Case statuses that resolve the incident when the case reaches one of them in Salesforce."),
			"unresolve_status_names":            ticketTexts("Case statuses that open the incident again when the case reaches one of them in Salesforce."),
			"severity_critical_priority_names":  ticketTexts("Case priorities that make an incident created from a case critical. A priority can be mapped to one severity only."),
			"severity_warning_priority_names":   ticketTexts("Case priorities that make an incident created from a case a warning."),
			"severity_minor_priority_names":     ticketTexts("Case priorities that make an incident created from a case minor."),
			"hide_in_previews_field_names":      ticketTexts("API names of the case fields that are left out of previews of the incident, for example in a notification."),
			"create_case_enabled":               ticketSwitch("If true, a case that is created in Salesforce creates an incident."),
			"create_case_on_update_enabled":     ticketSwitch("If true, a case that is updated in Salesforce and has no incident yet creates one."),
			"create_case_status_names":          ticketTexts("Only cases in one of these statuses create an open incident."),
			"create_case_status_names_resolved": ticketTexts("Cases in one of these statuses create a resolved incident."),
			"create_case_priority_names":        ticketTexts("Only cases with one of these priorities create an incident."),
			"create_case_record_type_ids":       ticketTexts("Only cases of one of these record types create an incident."),
			"delete_case_action": schema.StringAttribute{
				MarkdownDescription: "What happens to the incident when its case is deleted in Salesforce. Possible values are: " + strings.Join(salesforceDeleteCaseActions, ", ") + ". Without it the incident is archived.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.OneOf(salesforceDeleteCaseActions...)},
			},
			"login_host": schema.StringAttribute{
				MarkdownDescription: "The host of Salesforce where the connection is authorized: `login.salesforce.com`, `test.salesforce.com` for a sandbox, or the My Domain host of the organization, such as `example.my.salesforce.com`. " +
					"Write the host name in lower case, without `https://` and without a path. A content host (`….file.force.com`) is refused in the plan, because All Quiet stores the My Domain host for it and the state would then differ from the configuration: write the My Domain host. Can be set before the integration is connected; the link that connects it leads to this host. " +
					"A `salesforce_settings` block without `login_host` resets the host to the default login host of Salesforce, also a host that was chosen in the web app. The plan shows the host going when the state holds the block, and warns with the stored host when the block is new to the configuration, because the state holds no Salesforce settings until then. Without a `salesforce_settings` block the stored host stays as it is.",
				Optional:   true,
				Validators: []validator.String{salesforceLoginHostValidator{}},
			},
		},
	}
}

const salesforceLoginHostResetSummary = "The Salesforce login host is reset"

const salesforceLoginHostMayBeResetMessage = "The salesforce_settings block of the configuration has no login_host. " +
	"If All Quiet stores a login host for this integration, also one that was chosen in the web app, applying resets it to the default login host of Salesforce. " +
	"The plan does not show that as a change, because the state held no salesforce_settings block, and All Quiet could not be asked for the stored host. " +
	"To keep a host, set login_host to it."

func salesforceLoginHostIsResetMessage(stored string) string {
	return "All Quiet stores the login host " + stored + " for this integration, and the salesforce_settings block of the configuration has no login_host. " +
		"Applying resets the host to the default login host of Salesforce, also when it was chosen in the web app. " +
		"The plan does not show that as a change, because the state held no salesforce_settings block. " +
		"To keep the host, set login_host to " + stored + "."
}

const salesforceContentHostSuffix = ".file.force.com"
const salesforceMyDomainHostSuffix = ".my.salesforce.com"

var salesforceLoginHostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// All Quiet reduces a URL to its host, writes the host in lower case and stores the My Domain host for a content
// host. The state would then differ from the configuration, so the plan accepts only what is stored as it is. Which
// hosts are hosts of Salesforce is left to All Quiet.
type salesforceLoginHostValidator struct{}

func (salesforceLoginHostValidator) Description(_ context.Context) string {
	return "must be a host name in lower case, without a scheme, a port or a path, and not a content host (" + salesforceContentHostSuffix + ")"
}

func (v salesforceLoginHostValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (salesforceLoginHostValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if reason := salesforceLoginHostRefusal(req.ConfigValue.ValueString()); reason != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Salesforce login host", reason)
	}
}

func salesforceLoginHostRefusal(host string) string {
	if len(host) > 253 || !salesforceLoginHostName.MatchString(host) {
		return "Write the host name in lower case, without https://, a port or a path, for example login.salesforce.com, test.salesforce.com or example.my.salesforce.com."
	}
	if organization, isContentHost := strings.CutSuffix(host, salesforceContentHostSuffix); isContentHost {
		myDomainHost := organization + salesforceMyDomainHostSuffix
		return "This is a content host of Salesforce. All Quiet stores the My Domain host for it: write " + myDomainHost + "."
	}
	return ""
}

// The plan lets through only a host that All Quiet stores as it is. Should it store another one all the same,
// Terraform would report the difference as a bug of the provider. The state gets what All Quiet stored first, so
// that the integration is not lost to Terraform.
func ensureSalesforceLoginHostWasStoredAsConfigured(plan *OutboundIntegrationModel, response *outboundIntegrationResponse) error {
	if plan.SalesforceSettings == nil {
		return nil
	}
	configured := plan.SalesforceSettings.LoginHost
	if configured.IsNull() || configured.IsUnknown() {
		return nil
	}
	var stored *string
	if response.SalesforceSettings != nil {
		stored = response.SalesforceSettings.LoginHost
	}
	if stored == nil {
		return fmt.Errorf("All Quiet stored no Salesforce login host instead of %s. The All Quiet API at this endpoint may be older than this version of the provider and not support salesforce_settings.login_host yet. Leave out login_host until it does", configured.ValueString())
	}
	if *stored != configured.ValueString() {
		return fmt.Errorf("All Quiet stored the Salesforce login host %s instead of %s. Write %s as salesforce_settings.login_host", *stored, configured.ValueString(), *stored)
	}
	return nil
}

func ticketInt64Pointer(value types.Int64) *int64 {
	if value.IsUnknown() {
		return nil
	}
	return value.ValueInt64Pointer()
}

func ticketStringsOfList(list types.List) *[]string {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}
	result := make([]string, 0, len(list.Elements()))
	for _, element := range list.Elements() {
		if text, ok := element.(types.String); ok && !text.IsNull() && !text.IsUnknown() {
			result = append(result, text.ValueString())
		}
	}
	return &result
}

func ticketNumbersOfList(list types.List) *[]int64 {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}
	result := make([]int64, 0, len(list.Elements()))
	for _, element := range list.Elements() {
		if number, ok := element.(types.Int64); ok && !number.IsNull() && !number.IsUnknown() {
			result = append(result, number.ValueInt64())
		}
	}
	return &result
}

// All Quiet returns no property for a list it stores as null, and an empty list for one it stores as empty. Both
// mean the same, so the state keeps how the configuration spells it.
func ticketListAsConfigured(elementType attr.Type, returned []attr.Value, isReturned bool, prior types.List) types.List {
	if len(returned) == 0 {
		if prior.IsNull() {
			return types.ListNull(elementType)
		}
		if !prior.IsUnknown() && len(prior.Elements()) == 0 {
			return types.ListValueMust(elementType, []attr.Value{})
		}
		if !isReturned {
			return types.ListNull(elementType)
		}
	}
	return types.ListValueMust(elementType, returned)
}

func ticketStringsAsConfigured(returned *[]string, prior types.List) types.List {
	values := []attr.Value{}
	if returned != nil {
		for _, text := range *returned {
			values = append(values, types.StringValue(text))
		}
	}
	return ticketListAsConfigured(types.StringType, values, returned != nil, prior)
}

func ticketNumbersAsConfigured(returned *[]int64, prior types.List) types.List {
	values := []attr.Value{}
	if returned != nil {
		for _, number := range *returned {
			values = append(values, types.Int64Value(number))
		}
	}
	return ticketListAsConfigured(types.Int64Type, values, returned != nil, prior)
}

func mapJiraSettingsToRequest(settings *JiraSettings) *jiraSettings {
	if settings == nil {
		return nil
	}
	request := &jiraSettings{
		CloudId:                      knownStringPointer(settings.CloudId),
		ProjectId:                    knownStringPointer(settings.ProjectId),
		IssueCreateTypeId:            knownStringPointer(settings.IssueCreateTypeId),
		IssueCreateStatusId:          knownStringPointer(settings.IssueCreateStatusId),
		IssueUpdateResolvedStatusId:  knownStringPointer(settings.IssueUpdateResolvedStatusId),
		IssueUpdateOpenStatusId:      knownStringPointer(settings.IssueUpdateOpenStatusId),
		ResolveStatusIds:             ticketStringsOfList(settings.ResolveStatusIds),
		UnresolveStatusIds:           ticketStringsOfList(settings.UnresolveStatusIds),
		CreateIssueEnabled:           knownBoolPointer(settings.CreateIssueEnabled),
		CreateIssueOnUpdateEnabled:   knownBoolPointer(settings.CreateIssueOnUpdateEnabled),
		CreateIssueStatusIds:         ticketStringsOfList(settings.CreateIssueStatusIds),
		CreateIssueStatusIdsResolved: ticketStringsOfList(settings.CreateIssueStatusIdsResolved),
		CreateIssueLabels:            ticketStringsOfList(settings.CreateIssueLabels),
		CreateIssueTypeIds:           ticketStringsOfList(settings.CreateIssueTypeIds),
		CreateIssuePriorityIds:       ticketStringsOfList(settings.CreateIssuePriorityIds),
		SeverityCriticalPriorityIds:  ticketStringsOfList(settings.SeverityCriticalPriorityIds),
		SeverityWarningPriorityIds:   ticketStringsOfList(settings.SeverityWarningPriorityIds),
		SeverityMinorPriorityIds:     ticketStringsOfList(settings.SeverityMinorPriorityIds),
		IssuePriorityIdCritical:      knownStringPointer(settings.IssuePriorityIdCritical),
		IssuePriorityIdWarning:       knownStringPointer(settings.IssuePriorityIdWarning),
		IssuePriorityIdMinor:         knownStringPointer(settings.IssuePriorityIdMinor),
		SyncCustomFieldIds:           ticketStringsOfList(settings.SyncCustomFieldIds),
	}
	if settings.CreateIssueCustomFieldValues != nil {
		values := make([]jiraCreateIssueCustomFieldValue, 0, len(settings.CreateIssueCustomFieldValues))
		for _, value := range settings.CreateIssueCustomFieldValues {
			values = append(values, jiraCreateIssueCustomFieldValue{
				FieldId: knownStringPointer(value.FieldId),
				Type:    knownStringPointer(value.Type),
				Value:   knownStringPointer(value.Value),
				Values:  ticketStringsOfList(value.Values),
			})
		}
		request.CreateIssueCustomFieldValues = &values
	}
	return request
}

// The state holds the block only while the configuration does: All Quiet returns the settings of every ticket
// integration, also of one whose configuration never set them.
func mapJiraSettingsResponseToModel(settings *jiraSettings, prior *JiraSettings) *JiraSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &JiraSettings{
		CloudId:                      types.StringPointerValue(settings.CloudId),
		ProjectId:                    types.StringPointerValue(settings.ProjectId),
		IssueCreateTypeId:            types.StringPointerValue(settings.IssueCreateTypeId),
		IssueCreateStatusId:          types.StringPointerValue(settings.IssueCreateStatusId),
		IssueUpdateResolvedStatusId:  types.StringPointerValue(settings.IssueUpdateResolvedStatusId),
		IssueUpdateOpenStatusId:      types.StringPointerValue(settings.IssueUpdateOpenStatusId),
		ResolveStatusIds:             ticketStringsAsConfigured(settings.ResolveStatusIds, prior.ResolveStatusIds),
		UnresolveStatusIds:           ticketStringsAsConfigured(settings.UnresolveStatusIds, prior.UnresolveStatusIds),
		CreateIssueEnabled:           types.BoolPointerValue(settings.CreateIssueEnabled),
		CreateIssueOnUpdateEnabled:   types.BoolPointerValue(settings.CreateIssueOnUpdateEnabled),
		CreateIssueStatusIds:         ticketStringsAsConfigured(settings.CreateIssueStatusIds, prior.CreateIssueStatusIds),
		CreateIssueStatusIdsResolved: ticketStringsAsConfigured(settings.CreateIssueStatusIdsResolved, prior.CreateIssueStatusIdsResolved),
		CreateIssueLabels:            ticketStringsAsConfigured(settings.CreateIssueLabels, prior.CreateIssueLabels),
		CreateIssueTypeIds:           ticketStringsAsConfigured(settings.CreateIssueTypeIds, prior.CreateIssueTypeIds),
		CreateIssuePriorityIds:       ticketStringsAsConfigured(settings.CreateIssuePriorityIds, prior.CreateIssuePriorityIds),
		SeverityCriticalPriorityIds:  ticketStringsAsConfigured(settings.SeverityCriticalPriorityIds, prior.SeverityCriticalPriorityIds),
		SeverityWarningPriorityIds:   ticketStringsAsConfigured(settings.SeverityWarningPriorityIds, prior.SeverityWarningPriorityIds),
		SeverityMinorPriorityIds:     ticketStringsAsConfigured(settings.SeverityMinorPriorityIds, prior.SeverityMinorPriorityIds),
		IssuePriorityIdCritical:      types.StringPointerValue(settings.IssuePriorityIdCritical),
		IssuePriorityIdWarning:       types.StringPointerValue(settings.IssuePriorityIdWarning),
		IssuePriorityIdMinor:         types.StringPointerValue(settings.IssuePriorityIdMinor),
		SyncCustomFieldIds:           ticketStringsAsConfigured(settings.SyncCustomFieldIds, prior.SyncCustomFieldIds),
		CreateIssueCustomFieldValues: jiraCustomFieldValuesAsConfigured(settings.CreateIssueCustomFieldValues, prior.CreateIssueCustomFieldValues),
	}
}

func jiraCustomFieldValuesAsConfigured(returned *[]jiraCreateIssueCustomFieldValue, prior []JiraCreateIssueCustomFieldValue) []JiraCreateIssueCustomFieldValue {
	if returned == nil || len(*returned) == 0 {
		if prior == nil || (returned == nil && len(prior) > 0) {
			return nil
		}
		return []JiraCreateIssueCustomFieldValue{}
	}
	values := make([]JiraCreateIssueCustomFieldValue, 0, len(*returned))
	for i, value := range *returned {
		priorValues := types.ListNull(types.StringType)
		if i < len(prior) {
			priorValues = prior[i].Values
		}
		values = append(values, JiraCreateIssueCustomFieldValue{
			FieldId: types.StringPointerValue(value.FieldId),
			Type:    types.StringPointerValue(value.Type),
			Value:   types.StringPointerValue(value.Value),
			Values:  ticketStringsAsConfigured(value.Values, priorValues),
		})
	}
	return values
}

func mapLinearSettingsToRequest(settings *LinearSettings) *linearSettings {
	if settings == nil {
		return nil
	}
	return &linearSettings{
		TeamId:                             knownStringPointer(settings.TeamId),
		ProjectId:                          knownStringPointer(settings.ProjectId),
		IssueCreateStateId:                 knownStringPointer(settings.IssueCreateStateId),
		ResolveStateIds:                    ticketStringsOfList(settings.ResolveStateIds),
		UnresolveStateIds:                  ticketStringsOfList(settings.UnresolveStateIds),
		IssueUpdateResolvedStateId:         knownStringPointer(settings.IssueUpdateResolvedStateId),
		IssueUpdateOpenStateId:             knownStringPointer(settings.IssueUpdateOpenStateId),
		IssueCreateLabelIds:                ticketStringsOfList(settings.IssueCreateLabelIds),
		CreateIssueStateIdsResolved:        ticketStringsOfList(settings.CreateIssueStateIdsResolved),
		CreateIssueStateIds:                ticketStringsOfList(settings.CreateIssueStateIds),
		CreateIssueLabelIds:                ticketStringsOfList(settings.CreateIssueLabelIds),
		CreateIssueEnabled:                 knownBoolPointer(settings.CreateIssueEnabled),
		CreateIssueOnUpdateEnabled:         knownBoolPointer(settings.CreateIssueOnUpdateEnabled),
		CreateIssuePriorities:              ticketNumbersOfList(settings.CreateIssuePriorities),
		PriorityForCritical:                ticketInt64Pointer(settings.PriorityForCritical),
		PriorityForWarning:                 ticketInt64Pointer(settings.PriorityForWarning),
		PriorityForMinor:                   ticketInt64Pointer(settings.PriorityForMinor),
		IncidentSeverityCriticalPriorities: ticketNumbersOfList(settings.IncidentSeverityCriticalPriorities),
		IncidentSeverityWarningPriorities:  ticketNumbersOfList(settings.IncidentSeverityWarningPriorities),
		IncidentSeverityMinorPriorities:    ticketNumbersOfList(settings.IncidentSeverityMinorPriorities),
	}
}

func mapLinearSettingsResponseToModel(settings *linearSettings, prior *LinearSettings) *LinearSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &LinearSettings{
		TeamId:                             types.StringPointerValue(settings.TeamId),
		ProjectId:                          types.StringPointerValue(settings.ProjectId),
		IssueCreateStateId:                 types.StringPointerValue(settings.IssueCreateStateId),
		ResolveStateIds:                    ticketStringsAsConfigured(settings.ResolveStateIds, prior.ResolveStateIds),
		UnresolveStateIds:                  ticketStringsAsConfigured(settings.UnresolveStateIds, prior.UnresolveStateIds),
		IssueUpdateResolvedStateId:         types.StringPointerValue(settings.IssueUpdateResolvedStateId),
		IssueUpdateOpenStateId:             types.StringPointerValue(settings.IssueUpdateOpenStateId),
		IssueCreateLabelIds:                ticketStringsAsConfigured(settings.IssueCreateLabelIds, prior.IssueCreateLabelIds),
		CreateIssueStateIdsResolved:        ticketStringsAsConfigured(settings.CreateIssueStateIdsResolved, prior.CreateIssueStateIdsResolved),
		CreateIssueStateIds:                ticketStringsAsConfigured(settings.CreateIssueStateIds, prior.CreateIssueStateIds),
		CreateIssueLabelIds:                ticketStringsAsConfigured(settings.CreateIssueLabelIds, prior.CreateIssueLabelIds),
		CreateIssueEnabled:                 types.BoolPointerValue(settings.CreateIssueEnabled),
		CreateIssueOnUpdateEnabled:         types.BoolPointerValue(settings.CreateIssueOnUpdateEnabled),
		CreateIssuePriorities:              ticketNumbersAsConfigured(settings.CreateIssuePriorities, prior.CreateIssuePriorities),
		PriorityForCritical:                types.Int64PointerValue(settings.PriorityForCritical),
		PriorityForWarning:                 types.Int64PointerValue(settings.PriorityForWarning),
		PriorityForMinor:                   types.Int64PointerValue(settings.PriorityForMinor),
		IncidentSeverityCriticalPriorities: ticketNumbersAsConfigured(settings.IncidentSeverityCriticalPriorities, prior.IncidentSeverityCriticalPriorities),
		IncidentSeverityWarningPriorities:  ticketNumbersAsConfigured(settings.IncidentSeverityWarningPriorities, prior.IncidentSeverityWarningPriorities),
		IncidentSeverityMinorPriorities:    ticketNumbersAsConfigured(settings.IncidentSeverityMinorPriorities, prior.IncidentSeverityMinorPriorities),
	}
}

func mapGitHubSettingsToRequest(settings *GitHubSettings) *gitHubSettings {
	if settings == nil {
		return nil
	}
	return &gitHubSettings{
		RepositoryFullName:            knownStringPointer(settings.RepositoryFullName),
		RepositoryId:                  ticketInt64Pointer(settings.RepositoryId),
		IssueCreateState:              knownStringPointer(settings.IssueCreateState),
		IssueCreateLabelNames:         ticketStringsOfList(settings.IssueCreateLabelNames),
		IssueUpdateResolvedState:      knownStringPointer(settings.IssueUpdateResolvedState),
		IssueUpdateOpenState:          knownStringPointer(settings.IssueUpdateOpenState),
		ResolveStateNames:             ticketStringsOfList(settings.ResolveStateNames),
		UnresolveStateNames:           ticketStringsOfList(settings.UnresolveStateNames),
		CreateIssueEnabled:            knownBoolPointer(settings.CreateIssueEnabled),
		CreateIssueOnUpdateEnabled:    knownBoolPointer(settings.CreateIssueOnUpdateEnabled),
		CreateIssueStateNames:         ticketStringsOfList(settings.CreateIssueStateNames),
		CreateIssueStateNamesResolved: ticketStringsOfList(settings.CreateIssueStateNamesResolved),
		CreateIssueLabelNames:         ticketStringsOfList(settings.CreateIssueLabelNames),
		SyncCommentsToGitHub:          knownBoolPointer(settings.SyncCommentsToGitHub),
	}
}

func mapGitHubSettingsResponseToModel(settings *gitHubSettings, prior *GitHubSettings) *GitHubSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &GitHubSettings{
		RepositoryFullName:            spellingAsConfigured(settings.RepositoryFullName, prior.RepositoryFullName),
		RepositoryId:                  types.Int64PointerValue(settings.RepositoryId),
		IssueCreateState:              types.StringPointerValue(settings.IssueCreateState),
		IssueCreateLabelNames:         ticketStringsAsConfigured(settings.IssueCreateLabelNames, prior.IssueCreateLabelNames),
		IssueUpdateResolvedState:      types.StringPointerValue(settings.IssueUpdateResolvedState),
		IssueUpdateOpenState:          types.StringPointerValue(settings.IssueUpdateOpenState),
		ResolveStateNames:             ticketStringsAsConfigured(settings.ResolveStateNames, prior.ResolveStateNames),
		UnresolveStateNames:           ticketStringsAsConfigured(settings.UnresolveStateNames, prior.UnresolveStateNames),
		CreateIssueEnabled:            types.BoolPointerValue(settings.CreateIssueEnabled),
		CreateIssueOnUpdateEnabled:    types.BoolPointerValue(settings.CreateIssueOnUpdateEnabled),
		CreateIssueStateNames:         ticketStringsAsConfigured(settings.CreateIssueStateNames, prior.CreateIssueStateNames),
		CreateIssueStateNamesResolved: ticketStringsAsConfigured(settings.CreateIssueStateNamesResolved, prior.CreateIssueStateNamesResolved),
		CreateIssueLabelNames:         ticketStringsAsConfigured(settings.CreateIssueLabelNames, prior.CreateIssueLabelNames),
		SyncCommentsToGitHub:          types.BoolPointerValue(settings.SyncCommentsToGitHub),
	}
}

func mapGitLabSettingsToRequest(settings *GitLabSettings) *gitLabSettings {
	if settings == nil {
		return nil
	}
	return &gitLabSettings{
		ProjectPath:                   knownStringPointer(settings.ProjectPath),
		ProjectId:                     ticketInt64Pointer(settings.ProjectId),
		IssueType:                     knownStringPointer(settings.IssueType),
		IssueCreateState:              knownStringPointer(settings.IssueCreateState),
		IssueCreateLabelNames:         ticketStringsOfList(settings.IssueCreateLabelNames),
		IssueUpdateResolvedState:      knownStringPointer(settings.IssueUpdateResolvedState),
		IssueUpdateOpenState:          knownStringPointer(settings.IssueUpdateOpenState),
		ResolveStateNames:             ticketStringsOfList(settings.ResolveStateNames),
		UnresolveStateNames:           ticketStringsOfList(settings.UnresolveStateNames),
		CreateIssueEnabled:            knownBoolPointer(settings.CreateIssueEnabled),
		CreateIssueOnUpdateEnabled:    knownBoolPointer(settings.CreateIssueOnUpdateEnabled),
		CreateIssueTypeNames:          ticketStringsOfList(settings.CreateIssueTypeNames),
		CreateIssueStateNames:         ticketStringsOfList(settings.CreateIssueStateNames),
		CreateIssueStateNamesResolved: ticketStringsOfList(settings.CreateIssueStateNamesResolved),
		CreateIssueLabelNames:         ticketStringsOfList(settings.CreateIssueLabelNames),
		CreateIssuePriorities:         ticketNumbersOfList(settings.CreateIssuePriorities),
		SyncCommentsToGitLab:          knownBoolPointer(settings.SyncCommentsToGitLab),
	}
}

func mapGitLabSettingsResponseToModel(settings *gitLabSettings, prior *GitLabSettings) *GitLabSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &GitLabSettings{
		ProjectPath:                   types.StringPointerValue(settings.ProjectPath),
		ProjectId:                     types.Int64PointerValue(settings.ProjectId),
		IssueType:                     types.StringPointerValue(settings.IssueType),
		IssueCreateState:              types.StringPointerValue(settings.IssueCreateState),
		IssueCreateLabelNames:         ticketStringsAsConfigured(settings.IssueCreateLabelNames, prior.IssueCreateLabelNames),
		IssueUpdateResolvedState:      types.StringPointerValue(settings.IssueUpdateResolvedState),
		IssueUpdateOpenState:          types.StringPointerValue(settings.IssueUpdateOpenState),
		ResolveStateNames:             ticketStringsAsConfigured(settings.ResolveStateNames, prior.ResolveStateNames),
		UnresolveStateNames:           ticketStringsAsConfigured(settings.UnresolveStateNames, prior.UnresolveStateNames),
		CreateIssueEnabled:            types.BoolPointerValue(settings.CreateIssueEnabled),
		CreateIssueOnUpdateEnabled:    types.BoolPointerValue(settings.CreateIssueOnUpdateEnabled),
		CreateIssueTypeNames:          ticketStringsAsConfigured(settings.CreateIssueTypeNames, prior.CreateIssueTypeNames),
		CreateIssueStateNames:         ticketStringsAsConfigured(settings.CreateIssueStateNames, prior.CreateIssueStateNames),
		CreateIssueStateNamesResolved: ticketStringsAsConfigured(settings.CreateIssueStateNamesResolved, prior.CreateIssueStateNamesResolved),
		CreateIssueLabelNames:         ticketStringsAsConfigured(settings.CreateIssueLabelNames, prior.CreateIssueLabelNames),
		CreateIssuePriorities:         ticketNumbersAsConfigured(settings.CreateIssuePriorities, prior.CreateIssuePriorities),
		SyncCommentsToGitLab:          types.BoolPointerValue(settings.SyncCommentsToGitLab),
	}
}

func mapSalesforceSettingsToRequest(settings *SalesforceSettings) *salesforceSettings {
	if settings == nil {
		return nil
	}
	return &salesforceSettings{
		RecordTypeId:                  knownStringPointer(settings.RecordTypeId),
		QueueId:                       knownStringPointer(settings.QueueId),
		CaseCreateStatus:              knownStringPointer(settings.CaseCreateStatus),
		CaseCreatePriority:            knownStringPointer(settings.CaseCreatePriority),
		CaseCreateOrigin:              knownStringPointer(settings.CaseCreateOrigin),
		CasePriorityCritical:          knownStringPointer(settings.CasePriorityCritical),
		CasePriorityWarning:           knownStringPointer(settings.CasePriorityWarning),
		CasePriorityMinor:             knownStringPointer(settings.CasePriorityMinor),
		CaseUpdateResolvedStatus:      knownStringPointer(settings.CaseUpdateResolvedStatus),
		CaseUpdateOpenStatus:          knownStringPointer(settings.CaseUpdateOpenStatus),
		ResolveStatusNames:            ticketStringsOfList(settings.ResolveStatusNames),
		UnresolveStatusNames:          ticketStringsOfList(settings.UnresolveStatusNames),
		SeverityCriticalPriorityNames: ticketStringsOfList(settings.SeverityCriticalPriorityNames),
		SeverityWarningPriorityNames:  ticketStringsOfList(settings.SeverityWarningPriorityNames),
		SeverityMinorPriorityNames:    ticketStringsOfList(settings.SeverityMinorPriorityNames),
		HideInPreviewsFieldNames:      ticketStringsOfList(settings.HideInPreviewsFieldNames),
		CreateCaseEnabled:             knownBoolPointer(settings.CreateCaseEnabled),
		CreateCaseOnUpdateEnabled:     knownBoolPointer(settings.CreateCaseOnUpdateEnabled),
		CreateCaseStatusNames:         ticketStringsOfList(settings.CreateCaseStatusNames),
		CreateCaseStatusNamesResolved: ticketStringsOfList(settings.CreateCaseStatusNamesResolved),
		CreateCasePriorityNames:       ticketStringsOfList(settings.CreateCasePriorityNames),
		CreateCaseRecordTypeIds:       ticketStringsOfList(settings.CreateCaseRecordTypeIds),
		DeleteCaseAction:              knownStringPointer(settings.DeleteCaseAction),
		LoginHost:                     knownStringPointer(settings.LoginHost),
	}
}

func mapSalesforceSettingsResponseToModel(settings *salesforceSettings, prior *SalesforceSettings) *SalesforceSettings {
	if prior == nil {
		return nil
	}
	if settings == nil {
		withoutLoginHost := *prior
		withoutLoginHost.LoginHost = types.StringNull()
		return &withoutLoginHost
	}
	return &SalesforceSettings{
		RecordTypeId:                  types.StringPointerValue(settings.RecordTypeId),
		QueueId:                       types.StringPointerValue(settings.QueueId),
		CaseCreateStatus:              types.StringPointerValue(settings.CaseCreateStatus),
		CaseCreatePriority:            types.StringPointerValue(settings.CaseCreatePriority),
		CaseCreateOrigin:              types.StringPointerValue(settings.CaseCreateOrigin),
		CasePriorityCritical:          salesforceTextAsConfigured(settings.CasePriorityCritical, prior.CasePriorityCritical),
		CasePriorityWarning:           salesforceTextAsConfigured(settings.CasePriorityWarning, prior.CasePriorityWarning),
		CasePriorityMinor:             salesforceTextAsConfigured(settings.CasePriorityMinor, prior.CasePriorityMinor),
		CaseUpdateResolvedStatus:      types.StringPointerValue(settings.CaseUpdateResolvedStatus),
		CaseUpdateOpenStatus:          types.StringPointerValue(settings.CaseUpdateOpenStatus),
		ResolveStatusNames:            ticketStringsAsConfigured(settings.ResolveStatusNames, prior.ResolveStatusNames),
		UnresolveStatusNames:          ticketStringsAsConfigured(settings.UnresolveStatusNames, prior.UnresolveStatusNames),
		SeverityCriticalPriorityNames: salesforceTextsAsConfigured(settings.SeverityCriticalPriorityNames, prior.SeverityCriticalPriorityNames),
		SeverityWarningPriorityNames:  salesforceTextsAsConfigured(settings.SeverityWarningPriorityNames, prior.SeverityWarningPriorityNames),
		SeverityMinorPriorityNames:    salesforceTextsAsConfigured(settings.SeverityMinorPriorityNames, prior.SeverityMinorPriorityNames),
		HideInPreviewsFieldNames:      salesforceTextsAsConfigured(settings.HideInPreviewsFieldNames, prior.HideInPreviewsFieldNames),
		CreateCaseEnabled:             types.BoolPointerValue(settings.CreateCaseEnabled),
		CreateCaseOnUpdateEnabled:     types.BoolPointerValue(settings.CreateCaseOnUpdateEnabled),
		CreateCaseStatusNames:         ticketStringsAsConfigured(settings.CreateCaseStatusNames, prior.CreateCaseStatusNames),
		CreateCaseStatusNamesResolved: ticketStringsAsConfigured(settings.CreateCaseStatusNamesResolved, prior.CreateCaseStatusNamesResolved),
		CreateCasePriorityNames:       ticketStringsAsConfigured(settings.CreateCasePriorityNames, prior.CreateCasePriorityNames),
		CreateCaseRecordTypeIds:       ticketStringsAsConfigured(settings.CreateCaseRecordTypeIds, prior.CreateCaseRecordTypeIds),
		DeleteCaseAction:              types.StringPointerValue(settings.DeleteCaseAction),
		LoginHost:                     types.StringPointerValue(settings.LoginHost),
	}
}

// All Quiet stores the priority of a severity without the spaces around it, and an empty one as none.
func salesforceTextAsConfigured(returned *string, prior types.String) types.String {
	if !prior.IsNull() && !prior.IsUnknown() {
		stored := strings.TrimSpace(prior.ValueString())
		if (returned == nil && stored == "") || (returned != nil && stored == *returned) {
			return prior
		}
	}
	return types.StringPointerValue(returned)
}

// All Quiet stores the priorities of a severity and the hidden fields without the spaces around a name, without
// empty names and without a name that differs from an earlier one only in case.
func salesforceTextsAsConfigured(returned *[]string, prior types.List) types.List {
	configured := ticketStringsOfList(prior)
	if configured != nil && returned != nil && slices.Equal(salesforceTextsAsStored(*configured), *returned) {
		return prior
	}
	return ticketStringsAsConfigured(returned, prior)
}

func salesforceTextsAsStored(configured []string) []string {
	stored := []string{}
	for _, text := range configured {
		trimmed := strings.TrimSpace(text)
		isRepeated := slices.ContainsFunc(stored, func(earlier string) bool { return strings.EqualFold(earlier, trimmed) })
		if trimmed != "" && !isRepeated {
			stored = append(stored, trimmed)
		}
	}
	return stored
}

func mapTicketSettingsResponseToModel(response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	data.JiraSettings = mapJiraSettingsResponseToModel(response.JiraSettings, data.JiraSettings)
	data.LinearSettings = mapLinearSettingsResponseToModel(response.LinearSettings, data.LinearSettings)
	data.GitHubSettings = mapGitHubSettingsResponseToModel(response.GitHubSettings, data.GitHubSettings)
	data.GitLabSettings = mapGitLabSettingsResponseToModel(response.GitLabSettings, data.GitLabSettings)
	data.SalesforceSettings = mapSalesforceSettingsResponseToModel(response.SalesforceSettings, data.SalesforceSettings)
}

// A data source has no configuration, so it shows the ticket settings All Quiet returns.
func showTicketSettingsInDataSource(response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	if response.JiraSettings != nil {
		data.JiraSettings = &JiraSettings{}
	}
	if response.LinearSettings != nil {
		data.LinearSettings = &LinearSettings{}
	}
	if response.GitHubSettings != nil {
		data.GitHubSettings = &GitHubSettings{}
	}
	if response.GitLabSettings != nil {
		data.GitLabSettings = &GitLabSettings{}
	}
	if response.SalesforceSettings != nil {
		data.SalesforceSettings = &SalesforceSettings{}
	}
}
