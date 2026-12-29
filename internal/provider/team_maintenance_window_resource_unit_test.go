package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestTeamMaintenanceWindowRequest_SendsEveryAttributeBecauseAPutReplaces(t *testing.T) {
	cases := map[string]struct {
		tier   types.Int64
		wanted string
	}{
		"a tier":           {types.Int64Value(1), `"escalationTier":1`},
		"the first tier":   {types.Int64Value(0), `"escalationTier":0`},
		"the whole team":   {types.Int64Null(), `"escalationTier":null`},
		"a tier not known": {types.Int64Unknown(), `"escalationTier":null`},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := requestJSON(t, mapTeamMaintenanceWindowRequest(&TeamMaintenanceWindowModel{
				Id:             types.StringValue("9"),
				TeamId:         types.StringValue("1"),
				Type:           types.StringValue("muted"),
				Start:          types.StringValue("2035-01-13T22:00:00Z"),
				End:            types.StringValue("2035-01-14T02:00:00Z"),
				EscalationTier: tc.tier,
			}))
			assertRequest(t, body, []string{`"teamId":"1"`, `"type":"muted"`, `"start":"2035-01-13T22:00:00Z"`, `"end":"2035-01-14T02:00:00Z"`, tc.wanted}, []string{`"id"`})
		})
	}
}

func TestTeamMaintenanceWindowResponse_IsReadIntoTheModel(t *testing.T) {
	cases := map[string]struct {
		response string
		tier     types.Int64
	}{
		"a tier":         {`{"id":"9","teamId":"1","type":"maintenance","start":"2035-01-13T22:00:00Z","end":"2035-01-14T02:00:00Z","escalationTier":0,"isProvisioned":false}`, types.Int64Value(0)},
		"the whole team": {`{"id":"9","teamId":"1","type":"maintenance","start":"2035-01-13T22:00:00Z","end":"2035-01-14T02:00:00Z","isProvisioned":false}`, types.Int64Null()},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var response teamMaintenanceWindowResponse
			if err := json.Unmarshal([]byte(tc.response), &response); err != nil {
				t.Fatal(err)
			}
			model := TeamMaintenanceWindowModel{EscalationTier: types.Int64Value(99)}

			mapTeamMaintenanceWindowResponseToModel(&response, &model)

			expected := TeamMaintenanceWindowModel{
				Id:             types.StringValue("9"),
				TeamId:         types.StringValue("1"),
				Type:           types.StringValue("maintenance"),
				Start:          types.StringValue("2035-01-13T22:00:00Z"),
				End:            types.StringValue("2035-01-14T02:00:00Z"),
				EscalationTier: tc.tier,
			}
			if model != expected {
				t.Errorf("expected %+v, got %+v", expected, model)
			}
		})
	}
}

func TestTeamMaintenanceWindow_OnlyAnotherTeamReplacesTheWindow(t *testing.T) {
	var response resource.SchemaResponse
	NewTeamMaintenanceWindow().Schema(context.Background(), resource.SchemaRequest{}, &response)

	replaces := func(name string) bool {
		attribute, ok := response.Schema.Attributes[name].(resourceschema.StringAttribute)
		if !ok {
			t.Fatalf("%s is a %T", name, response.Schema.Attributes[name])
		}
		for _, modifier := range attribute.PlanModifiers {
			if strings.Contains(modifier.Description(context.Background()), "destroy and recreate") {
				return true
			}
		}
		return false
	}

	if !replaces("team_id") {
		t.Error("expected another team_id to replace the window, because All Quiet refuses to change the team")
	}
	for _, name := range []string{"type", "start", "end"} {
		if replaces(name) {
			t.Errorf("expected a change of %s to update the window in place", name)
		}
		if !response.Schema.Attributes[name].IsRequired() {
			t.Errorf("expected %s to be required", name)
		}
	}
	tier := response.Schema.Attributes["escalation_tier"]
	if !tier.IsOptional() || tier.IsComputed() {
		t.Errorf("expected escalation_tier to be optional and not computed, because leaving it out means the whole team")
	}
}

func TestTeamMaintenanceWindow_RefusesWhatAllQuietRefuses(t *testing.T) {
	typeAttribute := timeAttribute(t, NewTeamMaintenanceWindow(), []string{"type"})
	for value, refused := range map[string]bool{"maintenance": false, "muted": false, "online": true, "offline": true, "": true} {
		if isRefusedByTheSchema(typeAttribute, value) != refused {
			t.Errorf("type %q: expected refused %t", value, refused)
		}
	}
	start := timeAttribute(t, NewTeamMaintenanceWindow(), []string{"start"})
	for value, refused := range map[string]bool{"2035-01-13T22:00:00Z": false, "2035-01-13 22:00": true, "2035-01-13T22:00:00+01:00": true} {
		if isRefusedByTheSchema(start, value) != refused {
			t.Errorf("start %q: expected refused %t", value, refused)
		}
	}
}
