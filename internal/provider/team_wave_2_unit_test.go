package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestTeamResponse_ReadsTheOrganization(t *testing.T) {
	cases := map[string]struct {
		response string
		expected types.String
	}{
		"an organization": {`{"id":"1","organizationId":"2","displayName":"Team","timeZoneId":"UTC"}`, types.StringValue("2")},
		"no organization": {`{"id":"1","displayName":"Team","timeZoneId":"UTC"}`, types.StringNull()},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var response teamResponse
			if err := json.Unmarshal([]byte(tc.response), &response); err != nil {
				t.Fatal(err)
			}

			managed := TeamModel{OrganizationId: types.StringValue("stale")}
			mapTeamResponseToModel(context.Background(), &response, &managed)
			if !managed.OrganizationId.Equal(tc.expected) {
				t.Errorf("resource: expected %s, got %s", tc.expected, managed.OrganizationId)
			}

			var read TeamDataSourceModel
			mapTeamResponseToDataSourceModel(context.Background(), &response, &read)
			if !read.OrganizationId.Equal(tc.expected) {
				t.Errorf("data source: expected %s, got %s", tc.expected, read.OrganizationId)
			}
		})
	}
}

func TestTeam_TheOrganizationIsReadOnlyAndNeverSent(t *testing.T) {
	var response resource.SchemaResponse
	NewTeam().Schema(context.Background(), resource.SchemaRequest{}, &response)
	attribute, ok := response.Schema.Attributes["organization_id"].(resourceschema.StringAttribute)
	if !ok {
		t.Fatalf("organization_id is a %T", response.Schema.Attributes["organization_id"])
	}
	if !attribute.Computed || attribute.Optional || attribute.Required {
		t.Errorf("expected organization_id to be computed only, got computed %t, optional %t, required %t", attribute.Computed, attribute.Optional, attribute.Required)
	}
	if len(attribute.PlanModifiers) != 1 {
		t.Errorf("expected organization_id to keep its value in a plan, got %d plan modifiers", len(attribute.PlanModifiers))
	}

	var diagnostics = response.Diagnostics
	body := requestJSON(t, mapTeamCreateRequest(context.Background(), &TeamModel{
		DisplayName:                types.StringValue("Team"),
		OrganizationId:             types.StringValue("2"),
		Labels:                     types.ListNull(types.StringType),
		CalendarPublishingSettings: types.ObjectNull(calendarPublishingSettingsAttributeTypes),
	}, &diagnostics))
	assertRequest(t, body, []string{`"displayName":"Team"`}, []string{"organizationId", "organization_id"})
}

func TestTeamsDataSource_SendsTheFiltersThatAreConfigured(t *testing.T) {
	cases := map[string]struct {
		model  TeamsDataSourceModel
		wanted string
	}{
		"no filter": {
			TeamsDataSourceModel{OrganizationIds: types.ListNull(types.StringType), Labels: types.ListNull(types.StringType)},
			"/team/search/list",
		},
		"a display name": {
			TeamsDataSourceModel{DisplayName: types.StringValue("My Team"), OrganizationIds: types.ListNull(types.StringType), Labels: types.ListNull(types.StringType)},
			"/team/search/list?displayName=My+Team",
		},
		"organizations": {
			TeamsDataSourceModel{OrganizationIds: stringList("11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"), Labels: types.ListNull(types.StringType)},
			"/team/search/list?organizationIds=11111111-1111-1111-1111-111111111111&organizationIds=22222222-2222-2222-2222-222222222222",
		},
		"labels are escaped": {
			TeamsDataSourceModel{OrganizationIds: types.ListNull(types.StringType), Labels: stringList("a&b", "c d")},
			"/team/search/list?labels=a%26b&labels=c+d",
		},
		"a role": {
			TeamsDataSourceModel{OrganizationIds: types.ListNull(types.StringType), Labels: types.ListNull(types.StringType), Role: types.StringValue("Administrator")},
			"/team/search/list?role=Administrator",
		},
		"every filter": {
			TeamsDataSourceModel{DisplayName: types.StringValue("T"), OrganizationIds: stringList("1"), Labels: stringList("x"), Role: types.StringValue("Member")},
			"/team/search/list?displayName=T&organizationIds=1&labels=x&role=Member",
		},
		"empty lists filter nothing": {
			TeamsDataSourceModel{OrganizationIds: stringList(), Labels: stringList()},
			"/team/search/list",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := getTeamsUrl(&tc.model); got != tc.wanted {
				t.Errorf("expected %s, got %s", tc.wanted, got)
			}
		})
	}
}

func TestOnCallOverridesDataSource_SendsTheUserOrTheTeamWithItsTimes(t *testing.T) {
	cases := map[string]struct {
		model  OnCallOverridesDataSourceModel
		wanted string
	}{
		"a user": {
			OnCallOverridesDataSourceModel{UserId: types.StringValue("1")},
			"/on-call-override/search/list?userId=1",
		},
		"a team": {
			OnCallOverridesDataSourceModel{TeamId: types.StringValue("2")},
			"/on-call-override/search/list?teamId=2",
		},
		"a team with both times": {
			OnCallOverridesDataSourceModel{TeamId: types.StringValue("2"), NotEndedBefore: types.StringValue("2035-01-13T22:00:00Z"), StartsBefore: types.StringValue("2035-02-13T22:00:00Z")},
			"/on-call-override/search/list?teamId=2&notEndedBefore=2035-01-13T22%3A00%3A00Z&startsBefore=2035-02-13T22%3A00%3A00Z",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := getOnCallOverridesUrl(&tc.model); got != tc.wanted {
				t.Errorf("expected %s, got %s", tc.wanted, got)
			}
		})
	}
}

func TestOnCallOverridesDataSource_NeedsExactlyOneOfUserAndTeam(t *testing.T) {
	source, ok := NewOnCallOverridesDataSource().(datasource.DataSourceWithConfigValidators)
	if !ok {
		t.Fatal("the data source has no configuration validators")
	}
	validators := source.ConfigValidators(context.Background())
	if len(validators) != 1 {
		t.Fatalf("expected one validator, got %d", len(validators))
	}
	description := validators[0].Description(context.Background())
	for _, said := range []string{"user_id", "team_id"} {
		if !strings.Contains(description, said) {
			t.Errorf("the validator does not name %s: %s", said, description)
		}
	}
}

func TestOnCallOverridesDataSource_ReadsTheTeamAndTheTierOfAnOverride(t *testing.T) {
	var response onCallOverridesDataSourceResponse
	answer := `{"onCallOverrides":[
		{"id":"1","userId":"2","teamId":"3","escalationTier":1,"type":"online","start":"2035-01-13T22:00:00Z","end":"2035-01-14T02:00:00Z","replacementUserIds":["4"]},
		{"id":"5","userId":"2","type":"offline","start":"2035-01-13T22:00:00Z","end":"2035-01-14T02:00:00Z"}
	],"hasMore":false}`
	if err := json.Unmarshal([]byte(answer), &response); err != nil {
		t.Fatal(err)
	}
	var data OnCallOverridesDataSourceModel

	mapOnCallOverridesResponseToDataSourceModel(context.Background(), response.OnCallOverrides, &data)

	if len(data.OnCallOverrides) != 2 {
		t.Fatalf("expected 2 overrides, got %d", len(data.OnCallOverrides))
	}
	ofTeam, ofEveryTeam := data.OnCallOverrides[0], data.OnCallOverrides[1]
	if !ofTeam.TeamId.Equal(types.StringValue("3")) || !ofTeam.EscalationTier.Equal(types.Int64Value(1)) {
		t.Errorf("override of a team: got team_id %s and escalation_tier %s", ofTeam.TeamId, ofTeam.EscalationTier)
	}
	if !ofEveryTeam.TeamId.IsNull() || !ofEveryTeam.EscalationTier.IsNull() {
		t.Errorf("override of every team: got team_id %s and escalation_tier %s, want null", ofEveryTeam.TeamId, ofEveryTeam.EscalationTier)
	}
}
