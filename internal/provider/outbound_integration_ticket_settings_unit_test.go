// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func ticketTestStrings(values ...string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}

func ticketTestNumbers(values ...int64) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.Int64Value(value))
	}
	return types.ListValueMust(types.Int64Type, elements)
}

func nullTicketSettings() *OutboundIntegrationModel {
	return &OutboundIntegrationModel{
		JiraSettings: &JiraSettings{
			ResolveStatusIds: types.ListNull(types.StringType), UnresolveStatusIds: types.ListNull(types.StringType),
			CreateIssueStatusIds: types.ListNull(types.StringType), CreateIssueStatusIdsResolved: types.ListNull(types.StringType),
			CreateIssueLabels: types.ListNull(types.StringType), CreateIssueTypeIds: types.ListNull(types.StringType),
			CreateIssuePriorityIds: types.ListNull(types.StringType), SeverityCriticalPriorityIds: types.ListNull(types.StringType),
			SeverityWarningPriorityIds: types.ListNull(types.StringType), SeverityMinorPriorityIds: types.ListNull(types.StringType),
			SyncCustomFieldIds: types.ListNull(types.StringType),
		},
		LinearSettings: &LinearSettings{
			ResolveStateIds: types.ListNull(types.StringType), UnresolveStateIds: types.ListNull(types.StringType),
			IssueCreateLabelIds: types.ListNull(types.StringType), CreateIssueStateIdsResolved: types.ListNull(types.StringType),
			CreateIssueStateIds: types.ListNull(types.StringType), CreateIssueLabelIds: types.ListNull(types.StringType),
			CreateIssuePriorities: types.ListNull(types.Int64Type), IncidentSeverityCriticalPriorities: types.ListNull(types.Int64Type),
			IncidentSeverityWarningPriorities: types.ListNull(types.Int64Type), IncidentSeverityMinorPriorities: types.ListNull(types.Int64Type),
		},
		GitHubSettings: &GitHubSettings{
			IssueCreateLabelNames: types.ListNull(types.StringType), ResolveStateNames: types.ListNull(types.StringType),
			UnresolveStateNames: types.ListNull(types.StringType), CreateIssueStateNames: types.ListNull(types.StringType),
			CreateIssueStateNamesResolved: types.ListNull(types.StringType), CreateIssueLabelNames: types.ListNull(types.StringType),
		},
		GitLabSettings: &GitLabSettings{
			IssueCreateLabelNames: types.ListNull(types.StringType), ResolveStateNames: types.ListNull(types.StringType),
			UnresolveStateNames: types.ListNull(types.StringType), CreateIssueTypeNames: types.ListNull(types.StringType),
			CreateIssueStateNames: types.ListNull(types.StringType), CreateIssueStateNamesResolved: types.ListNull(types.StringType),
			CreateIssueLabelNames: types.ListNull(types.StringType), CreateIssuePriorities: types.ListNull(types.Int64Type),
		},
		SalesforceSettings: &SalesforceSettings{
			ResolveStatusNames: types.ListNull(types.StringType), UnresolveStatusNames: types.ListNull(types.StringType),
			SeverityCriticalPriorityNames: types.ListNull(types.StringType), SeverityWarningPriorityNames: types.ListNull(types.StringType),
			SeverityMinorPriorityNames: types.ListNull(types.StringType), HideInPreviewsFieldNames: types.ListNull(types.StringType),
			CreateCaseStatusNames: types.ListNull(types.StringType), CreateCaseStatusNamesResolved: types.ListNull(types.StringType),
			CreateCasePriorityNames: types.ListNull(types.StringType), CreateCaseRecordTypeIds: types.ListNull(types.StringType),
		},
	}
}

const ticketSettingsAnswer = `{
  "jiraSettings": {
    "cloudId": "cloud-1", "projectId": "10000", "issueCreateTypeId": "10001", "createIssueEnabled": true,
    "resolveStatusIds": ["3"], "createIssueLabels": [],
    "createIssueCustomFieldValues": [
      { "fieldId": "customfield_10001", "type": "Text", "value": "from All Quiet" },
      { "fieldId": "customfield_10002", "type": "OptionArray", "values": ["10", "11"] }
    ]
  },
  "linearSettings": { "teamId": "team-1", "issueCreateStateId": "state-1", "priorityForCritical": 1, "createIssuePriorities": [1, 2], "createIssueEnabled": true },
  "gitHubSettings": { "repositoryFullName": "example/repository", "repositoryId": 42, "issueCreateState": "open", "issueCreateLabelNames": ["incident"], "syncCommentsToGitHub": true },
  "gitLabSettings": { "projectPath": "example/project", "projectId": 42, "issueType": "incident", "createIssuePriorities": [3], "createIssueEnabled": false },
  "salesforceSettings": { "caseCreateStatus": "New", "casePriorityCritical": "High", "resolveStatusNames": ["Closed"], "severityCriticalPriorityNames": ["High"], "deleteCaseAction": "Resolve" }
}`

func TestTicketSettingsRequest_SendsEveryConfiguredValue(t *testing.T) {
	plan := nullTicketSettings()
	plan.JiraSettings.CloudId = types.StringValue("cloud-1")
	plan.JiraSettings.CreateIssueEnabled = types.BoolValue(true)
	plan.JiraSettings.ResolveStatusIds = ticketTestStrings("3")
	plan.JiraSettings.CreateIssueLabels = ticketTestStrings()
	plan.JiraSettings.CreateIssueCustomFieldValues = []JiraCreateIssueCustomFieldValue{
		{FieldId: types.StringValue("customfield_10001"), Type: types.StringValue("Text"), Value: types.StringValue("from All Quiet"), Values: types.ListNull(types.StringType)},
		{FieldId: types.StringValue("customfield_10002"), Type: types.StringValue("OptionArray"), Values: ticketTestStrings("10", "11")},
	}
	plan.LinearSettings.TeamId = types.StringValue("team-1")
	plan.LinearSettings.PriorityForCritical = types.Int64Value(1)
	plan.LinearSettings.CreateIssuePriorities = ticketTestNumbers(1, 2)
	plan.GitHubSettings.RepositoryFullName = types.StringUnknown()
	plan.GitHubSettings.RepositoryId = types.Int64Unknown()
	plan.GitHubSettings.SyncCommentsToGitHub = types.BoolValue(false)
	plan.GitLabSettings.ProjectPath = types.StringValue("example/project")
	plan.GitLabSettings.ProjectId = types.Int64Value(42)
	plan.GitLabSettings.CreateIssuePriorities = ticketTestNumbers(3)
	plan.SalesforceSettings.CaseCreateStatus = types.StringValue("New")
	plan.SalesforceSettings.SeverityCriticalPriorityNames = ticketTestStrings("High")
	plan.SalesforceSettings.DeleteCaseAction = types.StringValue("Resolve")

	body := requestJSON(t, mapOutboundIntegrationCreateRequest(plan))

	for _, want := range []string{
		`"jiraSettings":{"cloudId":"cloud-1","projectId":null,`,
		`"resolveStatusIds":["3"]`,
		`"createIssueEnabled":true`,
		`"createIssueLabels":[]`,
		`"syncCustomFieldIds":null`,
		`"createIssueCustomFieldValues":[{"fieldId":"customfield_10001","type":"Text","value":"from All Quiet","values":null},{"fieldId":"customfield_10002","type":"OptionArray","value":null,"values":["10","11"]}]`,
		`"linearSettings":{"teamId":"team-1",`,
		`"createIssuePriorities":[1,2],"priorityForCritical":1,"priorityForWarning":null`,
		`"gitHubSettings":{"repositoryFullName":null,"repositoryId":null,`,
		`"syncCommentsToGitHub":false`,
		`"gitLabSettings":{"projectPath":"example/project","projectId":42,`,
		`"createIssuePriorities":[3]`,
		`"salesforceSettings":{"recordTypeId":null,"queueId":null,"caseCreateStatus":"New",`,
		`"severityCriticalPriorityNames":["High"]`,
		`"deleteCaseAction":"Resolve"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("request does not contain %s\n%s", want, body)
		}
	}
}

func TestTicketSettingsRequest_LeavesOutABlockTheConfigurationDoesNotHave(t *testing.T) {
	body := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{}))

	for _, notWanted := range []string{"jiraSettings", "linearSettings", "gitHubSettings", "gitLabSettings", "salesforceSettings"} {
		if strings.Contains(body, notWanted) {
			t.Errorf("request contains %s", notWanted)
		}
	}
}

func TestTicketSettingsRead_TheStateHoldsABlockOnlyWhileTheConfigurationDoes(t *testing.T) {
	unmanaged := readOutboundSettings(t, ticketSettingsAnswer, &OutboundIntegrationModel{})
	if unmanaged.JiraSettings != nil || unmanaged.LinearSettings != nil || unmanaged.GitHubSettings != nil || unmanaged.GitLabSettings != nil || unmanaged.SalesforceSettings != nil {
		t.Fatal("expected no settings in the state of a configuration without the blocks")
	}

	managed := readOutboundSettings(t, ticketSettingsAnswer, nullTicketSettings())

	jira := managed.JiraSettings
	if jira.CloudId.ValueString() != "cloud-1" || !jira.CreateIssueEnabled.ValueBool() || !jira.ResolveStatusIds.Equal(ticketTestStrings("3")) {
		t.Error("expected the returned Jira settings")
	}
	if !jira.IssueCreateStatusId.IsNull() || !jira.CreateIssueOnUpdateEnabled.IsNull() || !jira.UnresolveStatusIds.IsNull() {
		t.Error("expected null for what All Quiet does not return")
	}
	if len(jira.CreateIssueCustomFieldValues) != 2 || jira.CreateIssueCustomFieldValues[0].Value.ValueString() != "from All Quiet" || !jira.CreateIssueCustomFieldValues[0].Values.IsNull() || !jira.CreateIssueCustomFieldValues[1].Values.Equal(ticketTestStrings("10", "11")) {
		t.Errorf("unexpected custom field values %v", jira.CreateIssueCustomFieldValues)
	}

	linear := managed.LinearSettings
	if linear.TeamId.ValueString() != "team-1" || linear.PriorityForCritical.ValueInt64() != 1 || !linear.PriorityForWarning.IsNull() || !linear.CreateIssuePriorities.Equal(ticketTestNumbers(1, 2)) {
		t.Error("expected the returned Linear settings")
	}

	gitHub := managed.GitHubSettings
	if gitHub.RepositoryFullName.ValueString() != "example/repository" || gitHub.RepositoryId.ValueInt64() != 42 || !gitHub.SyncCommentsToGitHub.ValueBool() || !gitHub.IssueCreateLabelNames.Equal(ticketTestStrings("incident")) {
		t.Error("expected the returned GitHub settings")
	}

	gitLab := managed.GitLabSettings
	if gitLab.ProjectPath.ValueString() != "example/project" || gitLab.ProjectId.ValueInt64() != 42 || gitLab.CreateIssueEnabled.ValueBool() || gitLab.CreateIssueEnabled.IsNull() || !gitLab.CreateIssuePriorities.Equal(ticketTestNumbers(3)) {
		t.Error("expected the returned GitLab settings")
	}

	salesforce := managed.SalesforceSettings
	if salesforce.CaseCreateStatus.ValueString() != "New" || salesforce.DeleteCaseAction.ValueString() != "Resolve" || !salesforce.ResolveStatusNames.Equal(ticketTestStrings("Closed")) {
		t.Error("expected the returned Salesforce settings")
	}
}

func TestTicketSettingsRead_KeepsTheBlockWhenAllQuietReturnsNoSettings(t *testing.T) {
	state := readOutboundSettings(t, `{}`, nullTicketSettings())

	if state.JiraSettings == nil || state.LinearSettings == nil || state.GitHubSettings == nil || state.GitLabSettings == nil || state.SalesforceSettings == nil {
		t.Fatal("expected the configured blocks to stay in the state")
	}
}

func TestTicketListAsConfigured_AnEmptyAndAMissingListAreTheSame(t *testing.T) {
	empty := []string{}
	returned := []string{"a"}
	cases := map[string]struct {
		returned *[]string
		prior    types.List
		want     types.List
	}{
		"missing, configured as null":       {nil, types.ListNull(types.StringType), types.ListNull(types.StringType)},
		"missing, configured as empty":      {nil, ticketTestStrings(), ticketTestStrings()},
		"missing, configured with values":   {nil, ticketTestStrings("a"), types.ListNull(types.StringType)},
		"empty, configured as null":         {&empty, types.ListNull(types.StringType), types.ListNull(types.StringType)},
		"empty, configured as empty":        {&empty, ticketTestStrings(), ticketTestStrings()},
		"empty, configured with values":     {&empty, ticketTestStrings("a"), ticketTestStrings()},
		"values, configured as null":        {&returned, types.ListNull(types.StringType), ticketTestStrings("a")},
		"values, no configuration to go by": {&returned, types.List{}, ticketTestStrings("a")},
		"missing, no configuration":         {nil, types.List{}, types.ListNull(types.StringType)},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := ticketStringsAsConfigured(tc.returned, tc.prior); !got.Equal(tc.want) {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}

	noNumbers := []int64{}
	if got := ticketNumbersAsConfigured(&noNumbers, ticketTestNumbers()); !got.Equal(ticketTestNumbers()) {
		t.Errorf("got %s for an empty list of numbers that is configured as empty", got)
	}
	if got := ticketNumbersAsConfigured(nil, types.List{}); !got.Equal(types.ListNull(types.Int64Type)) {
		t.Errorf("got %s for a missing list of numbers", got)
	}
}

func TestJiraCustomFieldValuesAsConfigured_AnEmptyAndAMissingListAreTheSame(t *testing.T) {
	none := []jiraCreateIssueCustomFieldValue{}

	if got := jiraCustomFieldValuesAsConfigured(nil, nil); got != nil {
		t.Error("expected null for a missing list that is configured as null")
	}
	if got := jiraCustomFieldValuesAsConfigured(&none, nil); got != nil {
		t.Error("expected null for an empty list that is configured as null")
	}
	if got := jiraCustomFieldValuesAsConfigured(nil, []JiraCreateIssueCustomFieldValue{}); got == nil || len(got) != 0 {
		t.Error("expected an empty list for a missing list that is configured as empty")
	}
	if got := jiraCustomFieldValuesAsConfigured(nil, []JiraCreateIssueCustomFieldValue{{FieldId: types.StringValue("customfield_10001")}}); got != nil {
		t.Error("expected null for a missing list that is configured with values")
	}
}

func TestSalesforceSettingsRead_ValuesAllQuietTidiesStayAsConfigured(t *testing.T) {
	prior := nullTicketSettings()
	prior.SalesforceSettings.CasePriorityCritical = types.StringValue(" High ")
	prior.SalesforceSettings.CasePriorityWarning = types.StringValue("")
	prior.SalesforceSettings.CasePriorityMinor = types.StringValue("Low")
	prior.SalesforceSettings.SeverityCriticalPriorityNames = ticketTestStrings(" High", "high", "")
	prior.SalesforceSettings.HideInPreviewsFieldNames = ticketTestStrings("Description")

	state := readOutboundSettings(t, `{"salesforceSettings":{"casePriorityCritical":"High","casePriorityMinor":"Medium","severityCriticalPriorityNames":["High"],"hideInPreviewsFieldNames":["Subject"]}}`, prior).SalesforceSettings

	if state.CasePriorityCritical.ValueString() != " High " || state.CasePriorityWarning.ValueString() != "" || state.CasePriorityWarning.IsNull() {
		t.Error("expected the priorities as the configuration spells them")
	}
	if !state.SeverityCriticalPriorityNames.Equal(ticketTestStrings(" High", "high", "")) {
		t.Errorf("expected the priority names as the configuration spells them, got %s", state.SeverityCriticalPriorityNames)
	}
	if state.CasePriorityMinor.ValueString() != "Medium" || !state.HideInPreviewsFieldNames.Equal(ticketTestStrings("Subject")) {
		t.Error("expected a value that was changed elsewhere to show")
	}
}

func TestGitHubSettingsRead_TheRepositoryNameStaysAsTheConfigurationSpellsIt(t *testing.T) {
	cases := map[string]struct {
		configured types.String
		returned   string
		want       string
	}{
		"another case":       {types.StringValue("example/shop"), "Example/Shop", "example/shop"},
		"the same spelling":  {types.StringValue("Example/Shop"), "Example/Shop", "Example/Shop"},
		"another repository": {types.StringValue("example/shop"), "Example/Shop-Api", "Example/Shop-Api"},
		"left out":           {types.StringUnknown(), "Example/Shop", "Example/Shop"},
		"after an import":    {types.StringNull(), "Example/Shop", "Example/Shop"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			prior := nullTicketSettings().GitHubSettings
			prior.RepositoryFullName = tc.configured
			state := mapGitHubSettingsResponseToModel(&gitHubSettings{RepositoryFullName: &tc.returned}, prior)
			if got := state.RepositoryFullName.ValueString(); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestOutboundDataSource_ShowsTheReturnedTicketSettings(t *testing.T) {
	var response outboundIntegrationResponse
	if err := json.Unmarshal([]byte(ticketSettingsAnswer), &response); err != nil {
		t.Fatal(err)
	}
	data := &OutboundIntegrationModel{}

	mapOutboundIntegrationResponseWithReturnedSettings(context.Background(), &response, data)

	if data.JiraSettings == nil || data.JiraSettings.ProjectId.ValueString() != "10000" || len(data.JiraSettings.CreateIssueCustomFieldValues) != 2 {
		t.Fatal("expected the returned Jira settings")
	}
	if data.LinearSettings == nil || data.LinearSettings.IssueCreateStateId.ValueString() != "state-1" {
		t.Fatal("expected the returned Linear settings")
	}
	if data.GitHubSettings == nil || data.GitHubSettings.RepositoryId.ValueInt64() != 42 {
		t.Fatal("expected the returned GitHub settings")
	}
	if data.GitLabSettings == nil || data.GitLabSettings.IssueType.ValueString() != "incident" {
		t.Fatal("expected the returned GitLab settings")
	}
	if data.SalesforceSettings == nil || data.SalesforceSettings.CasePriorityCritical.ValueString() != "High" {
		t.Fatal("expected the returned Salesforce settings")
	}

	var dataSourceSchema datasourceSchemaOf
	dataSourceSchema.read(t, NewOutboundIntegrationDataSource())
	state := tfsdk.State{Schema: dataSourceSchema.schema}
	if diagnostics := state.Set(context.Background(), data); diagnostics.HasError() {
		t.Fatalf("the model of the data source does not fit its schema: %v", diagnostics)
	}
}

func TestOutboundIntegrationResource_TheTicketSettingsFitTheSchema(t *testing.T) {
	var schema resource.SchemaResponse
	NewOutboundIntegration().Schema(context.Background(), resource.SchemaRequest{}, &schema)
	if diagnostics := schema.Schema.ValidateImplementation(context.Background()); diagnostics.HasError() {
		t.Fatalf("the schema is not valid: %v", diagnostics)
	}

	for name, body := range map[string]string{"with every block": ticketSettingsAnswer, "with empty blocks": `{"jiraSettings":{},"linearSettings":{},"gitHubSettings":{},"gitLabSettings":{},"salesforceSettings":{}}`} {
		t.Run(name, func(t *testing.T) {
			data := readOutboundSettings(t, body, nullTicketSettings())
			state := tfsdk.State{Schema: schema.Schema}
			if diagnostics := state.Set(context.Background(), data); diagnostics.HasError() {
				t.Fatalf("the model does not fit the schema: %v", diagnostics)
			}

			var readBack OutboundIntegrationModel
			if diagnostics := state.Get(context.Background(), &readBack); diagnostics.HasError() {
				t.Fatalf("the state does not fit the model: %v", diagnostics)
			}
			if body := requestJSON(t, mapOutboundIntegrationCreateRequest(&readBack)); !strings.Contains(body, `"salesforceSettings":{`) {
				t.Errorf("expected the settings of the state in a request, got %s", body)
			}
		})
	}
}

// All Quiet keeps a Jira site and project, a GitHub repository and a GitLab project that a request leaves out, and
// returns them. An attribute that only the configuration decides would plan null and get the stored value back.
func TestTicketSettingsPlan_WhatAllQuietKeepsIsPlannedAsItIsStored(t *testing.T) {
	ctx := context.Background()
	var response resource.SchemaResponse
	NewOutboundIntegration().Schema(ctx, resource.SchemaRequest{}, &response)

	kept := map[string][]string{
		"jira_settings":   {"cloud_id", "project_id"},
		"github_settings": {"repository_full_name"},
		"gitlab_settings": {"project_path"},
	}
	for block, names := range kept {
		settings, ok := response.Schema.Attributes[block].(resourceschema.SingleNestedAttribute)
		if !ok {
			t.Fatalf("%s is a %T", block, response.Schema.Attributes[block])
		}
		for _, name := range names {
			t.Run(block+"."+name, func(t *testing.T) {
				attribute, ok := settings.Attributes[name].(resourceschema.StringAttribute)
				if !ok {
					t.Fatalf("the attribute is a %T", settings.Attributes[name])
				}
				if !attribute.Optional || !attribute.Computed {
					t.Errorf("expected an attribute that the configuration can set and All Quiet can name, got optional %t, computed %t", attribute.Optional, attribute.Computed)
				}

				request := planmodifier.StringRequest{ConfigValue: types.StringNull(), StateValue: types.StringValue("stored"), PlanValue: types.StringUnknown()}
				planned := planmodifier.StringResponse{PlanValue: request.PlanValue}
				for _, modifier := range attribute.PlanModifiers {
					modifier.PlanModifyString(ctx, request, &planned)
				}
				if planned.PlanValue.ValueString() != "stored" {
					t.Errorf("expected the stored value in the plan of a block that leaves the attribute out, got %s", planned.PlanValue)
				}
			})
		}
	}
}

func TestJiraSettings_ABlockWithoutSiteAndProjectReadsBackWhatItPlanned(t *testing.T) {
	planned := nullTicketSettings().JiraSettings
	planned.CloudId = types.StringValue("cloud-1")
	planned.ProjectId = types.StringValue("10000")
	planned.CreateIssueEnabled = types.BoolValue(true)

	body := requestJSON(t, mapJiraSettingsToRequest(planned))
	assertRequest(t, body, []string{`"cloudId":"cloud-1"`, `"projectId":"10000"`}, nil)

	notYetKnown := nullTicketSettings().JiraSettings
	notYetKnown.CloudId = types.StringUnknown()
	notYetKnown.ProjectId = types.StringUnknown()
	assertRequest(t, requestJSON(t, mapJiraSettingsToRequest(notYetKnown)), []string{`"cloudId":null`, `"projectId":null`}, nil)

	read := mapJiraSettingsResponseToModel(&jiraSettings{CloudId: planned.CloudId.ValueStringPointer(), ProjectId: planned.ProjectId.ValueStringPointer(), CreateIssueEnabled: planned.CreateIssueEnabled.ValueBoolPointer()}, planned)
	if !read.CloudId.Equal(planned.CloudId) || !read.ProjectId.Equal(planned.ProjectId) {
		t.Errorf("expected the read after the write to match the plan, got site %s and project %s", read.CloudId, read.ProjectId)
	}
}
