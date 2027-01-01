package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	engineeringGroup = "11111111-1111-1111-1111-111111111111"
	operationsGroup  = "22222222-2222-2222-2222-222222222222"
	firstTeam        = "33333333-3333-3333-3333-333333333333"
)

func mappedGroup(groupId string, teamIds types.Set, teamRole types.String, organizationRole types.String) attr.Value {
	return types.ObjectValueMust(scimGroupMappingEntryAttributes, map[string]attr.Value{
		"group_id": types.StringValue(groupId), "team_ids": teamIds, "team_role": teamRole, "organization_role": organizationRole,
	})
}

func mappedGroups(entries ...attr.Value) types.Set {
	return types.SetValueMust(types.ObjectType{AttrTypes: scimGroupMappingEntryAttributes}, entries)
}

func automaticMapping(filter types.String, teamRole types.String, organizationRole types.String) types.Object {
	return types.ObjectValueMust(scimAutomaticMappingAttributes, map[string]attr.Value{
		"filter": filter, "default_team_role": teamRole, "default_organization_role": organizationRole,
	})
}

func noAutomaticMapping() types.Object { return types.ObjectNull(scimAutomaticMappingAttributes) }

func noMappedGroups() types.Set {
	return types.SetNull(types.ObjectType{AttrTypes: scimGroupMappingEntryAttributes})
}

func TestScimGroupMapping_WhatAllQuietRefusesIsRefusedInThePlan(t *testing.T) {
	noTeams := types.SetNull(types.StringType)
	for name, testCase := range map[string]struct {
		model    OrganizationScimGroupMappingModel
		expected string
	}{
		"a group with a team and its role": {
			OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: mappedGroups(
				mappedGroup(engineeringGroup, stringSet(firstTeam), types.StringValue("Member"), types.StringNull()))}, "",
		},
		"only an organization role": {
			OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: mappedGroups(
				mappedGroup(engineeringGroup, noTeams, types.StringNull(), types.StringValue("Member")))}, "",
		},
		"automatic mapping": {
			OrganizationScimGroupMappingModel{Automatic: automaticMapping(types.StringNull(), types.StringValue("Member"), types.StringNull()), GroupMappings: noMappedGroups()}, "",
		},
		"nothing mapped": {OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: noMappedGroups()}, ""},
		"automatic mapping together with groups": {
			OrganizationScimGroupMappingModel{Automatic: automaticMapping(types.StringNull(), types.StringValue("Member"), types.StringNull()), GroupMappings: mappedGroups(
				mappedGroup(engineeringGroup, noTeams, types.StringNull(), types.StringValue("Member")))}, "Automatic mapping cannot be combined with group mappings",
		},
		"a group twice": {
			OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: mappedGroups(
				mappedGroup(engineeringGroup, noTeams, types.StringNull(), types.StringValue("Member")),
				mappedGroup(strings.ToUpper(engineeringGroup), noTeams, types.StringNull(), types.StringValue("Owner")))}, "A SCIM group can appear only once",
		},
		"teams without a team role": {
			OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: mappedGroups(
				mappedGroup(engineeringGroup, stringSet(firstTeam), types.StringNull(), types.StringNull()))}, "Team role is required for a group that maps to teams",
		},
		"a team role without teams": {
			OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: mappedGroups(
				mappedGroup(engineeringGroup, noTeams, types.StringValue("Member"), types.StringNull()))}, "A group that maps to no team cannot have a team role",
		},
		"values that are not known yet": {
			OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: mappedGroups(
				mappedGroup(engineeringGroup, types.SetUnknown(types.StringType), types.StringValue("Member"), types.StringNull()),
				mappedGroup(operationsGroup, stringSet(firstTeam), types.StringUnknown(), types.StringNull()))}, "",
		},
	} {
		diagnostics := scimGroupMappingProblems(context.Background(), testCase.model)
		if testCase.expected == "" {
			if diagnostics.HasError() {
				t.Errorf("%s: refused: %v", name, diagnostics)
			}
			continue
		}
		if !diagnostics.HasError() || !strings.Contains(diagnostics[0].Summary()+diagnostics[0].Detail(), testCase.expected) {
			t.Errorf("%s: expected %q, got %v", name, testCase.expected, diagnostics)
		}
	}
}

func TestScimGroupMapping_TheRequestReplacesTheWholeMapping(t *testing.T) {
	manual := OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: mappedGroups(
		mappedGroup(engineeringGroup, stringSet(firstTeam), types.StringValue("Administrator"), types.StringValue("Member")))}
	body, diagnostics := scimGroupMappingRequestOf(context.Background(), manual)
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	sent, _ := json.Marshal(body)
	expected := `{"autoMappingEnabled":false,"autoMappingFilter":null,"defaultTeamRole":null,"defaultOrganizationRole":null,"groupMappings":[{"groupId":"` + engineeringGroup + `","teamIds":["` + firstTeam + `"],"teamRole":"Administrator","organizationRole":"Member"}]}`
	if string(sent) != expected {
		t.Errorf("manual mapping sent as %s", sent)
	}

	automatic := OrganizationScimGroupMappingModel{Automatic: automaticMapping(types.StringValue("Team "), types.StringValue("Member"), types.StringNull()), GroupMappings: noMappedGroups()}
	body, _ = scimGroupMappingRequestOf(context.Background(), automatic)
	sent, _ = json.Marshal(body)
	expected = `{"autoMappingEnabled":true,"autoMappingFilter":"Team ","defaultTeamRole":"Member","defaultOrganizationRole":null,"groupMappings":[]}`
	if string(sent) != expected {
		t.Errorf("automatic mapping sent as %s", sent)
	}
}

func TestScimGroupMapping_TheStateHoldsWhatAllQuietStoresWithoutEmptyValues(t *testing.T) {
	automatic, groups := scimGroupMappingStateOf(&scimGroupMappingResponse{
		GroupMappings: []scimGroupMappingEntry{
			{GroupId: engineeringGroup, TeamIds: []string{firstTeam}, TeamRole: pointerTo("Member")},
			{GroupId: operationsGroup, TeamIds: []string{}, TeamRole: pointerTo(""), OrganizationRole: pointerTo("Owner")},
		},
		DefaultTeamRole: pointerTo(""),
	})
	if !automatic.IsNull() {
		t.Errorf("manual mapping must have no automatic block: %s", automatic)
	}
	expected := mappedGroups(
		mappedGroup(engineeringGroup, stringSet(firstTeam), types.StringValue("Member"), types.StringNull()),
		mappedGroup(operationsGroup, types.SetNull(types.StringType), types.StringNull(), types.StringValue("Owner")),
	)
	if !groups.Equal(expected) {
		t.Errorf("groups: %s", groups)
	}

	automatic, groups = scimGroupMappingStateOf(&scimGroupMappingResponse{
		AutoMappingEnabled: true, AutoMappingFilter: pointerTo(""), DefaultTeamRole: pointerTo("Member"), GroupMappings: []scimGroupMappingEntry{},
	})
	if !groups.IsNull() {
		t.Errorf("no groups must be null: %s", groups)
	}
	if !automatic.Equal(automaticMapping(types.StringNull(), types.StringValue("Member"), types.StringNull())) {
		t.Errorf("automatic: %s", automatic)
	}
}

func TestScimGroups_AllPagesAreReadAndTheDisplayNameSelects(t *testing.T) {
	requested := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = append(requested, r.URL.RequestURI())
		if r.URL.Query().Get("offset") == "0" {
			fmt.Fprint(w, `{"groups":[{"id":"1","displayName":"Engineering","externalId":"e"},{"id":"2","displayName":"Operations"}],"hasMore":true}`)
			return
		}
		fmt.Fprint(w, `{"groups":[{"id":"3","displayName":"Engineering"}],"hasMore":false}`)
	}))
	defer server.Close()

	groups, err := testAccClient("EXAMPLE_SECRET_key", server.URL).ListScimGroups(context.Background(), "organization")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 3 || len(requested) != 2 || !strings.Contains(requested[1], "offset=2") {
		t.Fatalf("groups %v, requests %v", groups, requested)
	}
	if selected := scimGroupsNamed(groups, types.StringValue("Engineering")); len(selected) != 2 || selected[0].Id != "1" || selected[1].Id != "3" {
		t.Errorf("selected %v", selected)
	}
	if selected := scimGroupsNamed(groups, types.StringNull()); len(selected) != 3 {
		t.Errorf("without a name every group is listed: %v", selected)
	}
}

func TestScimGroups_TheOrganizationIdMustBeAGuid(t *testing.T) {
	var schemaResponse datasource.SchemaResponse
	NewOrganizationScimGroupsDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &schemaResponse)
	refused := func(value string) bool {
		response := validator.StringResponse{}
		for _, stringValidator := range schemaResponse.Schema.Attributes["organization_id"].(datasourceschema.StringAttribute).Validators {
			stringValidator.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, &response)
		}
		return response.Diagnostics.HasError()
	}
	if refused(engineeringGroup) || !refused("not-an-id") {
		t.Error("only a GUID is accepted")
	}
}
