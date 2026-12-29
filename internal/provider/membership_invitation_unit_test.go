package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	invitationId     = "33333333-3333-3333-3333-333333333333"
	invitationTeamId = "44444444-4444-4444-4444-444444444444"
)

func planInvitation(t *testing.T, change func(planned *TeamMembershipModel)) (resource.ModifyPlanResponse, types.String) {
	t.Helper()
	ctx := context.Background()

	var schemaResponse resource.SchemaResponse
	NewTeamMembership().Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
	stored := TeamMembershipModel{
		Id:     types.StringValue(invitationId),
		TeamId: types.StringValue(invitationTeamId),
		UserId: types.StringNull(),
		Email:  types.StringValue("invited@example.com"),
		Role:   types.StringValue("Member"),
	}
	planned := stored
	planned.UserId = types.StringUnknown()
	change(&planned)

	state := tfsdk.State{Schema: schemaResponse.Schema}
	if diagnostics := state.Set(ctx, &stored); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	plan := tfsdk.Plan{Schema: schemaResponse.Schema}
	if diagnostics := plan.Set(ctx, &planned); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}

	response := resource.ModifyPlanResponse{Plan: plan}
	(&TeamMembership{}).ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: plan}, &response)
	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", response.Diagnostics)
	}

	var plannedUserId types.String
	if diagnostics := response.Plan.GetAttribute(ctx, path.Root("user_id"), &plannedUserId); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	return response, plannedUserId
}

func TestPlanMember_ChangesTheRoleOfAnInvitationThatIsNotAcceptedInPlace(t *testing.T) {
	response, plannedUserId := planInvitation(t, func(planned *TeamMembershipModel) {
		planned.Role = types.StringValue("Administrator")
	})

	if len(response.RequiresReplace) != 0 {
		t.Errorf("expected no replacement, got %v", response.RequiresReplace)
	}
	if !plannedUserId.IsNull() {
		t.Errorf("planned user_id: got %s, want null, because the invitation has no user yet", plannedUserId)
	}
}

func TestPlanMember_ReplacesAnInvitationThatGoesToAnotherAddress(t *testing.T) {
	response, plannedUserId := planInvitation(t, func(planned *TeamMembershipModel) {
		planned.Email = types.StringValue("other@example.com")
	})

	if len(response.RequiresReplace) != 1 || !response.RequiresReplace[0].Equal(path.Root("user_id")) {
		t.Errorf("expected a replacement because of user_id, got %v", response.RequiresReplace)
	}
	if !plannedUserId.IsUnknown() {
		t.Errorf("planned user_id: got %s, want unknown", plannedUserId)
	}
}

func TestPlanMember_ReplacesAnInvitationThatMovesToAnotherTeam(t *testing.T) {
	response, _ := planInvitation(t, func(planned *TeamMembershipModel) {
		planned.TeamId = types.StringValue("55555555-5555-5555-5555-555555555555")
	})

	if len(response.RequiresReplace) != 1 || !response.RequiresReplace[0].Equal(path.Root("team_id")) {
		t.Errorf("expected a replacement because of team_id, got %v", response.RequiresReplace)
	}
}

func sentMembershipUpdate(t *testing.T, update func(client *AllQuietAPIClient) error) string {
	t.Helper()
	var sent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected a PUT, got %s", r.Method)
		}
		body, _ := io.ReadAll(r.Body)
		sent = string(body)
		_, _ = w.Write([]byte(`{"id":"` + invitationId + `","teamId":"` + invitationTeamId + `","organizationId":"1","email":"invited@example.com","role":"Administrator"}`))
	}))
	defer server.Close()

	if err := update(NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")); err != nil {
		t.Fatal(err)
	}
	return sent
}

func TestMembershipUpdate_SendsTheAddressOfAnInvitationAndTheUserOfAMember(t *testing.T) {
	cases := map[string]struct {
		userId    types.String
		email     types.String
		wanted    []string
		notWanted []string
	}{
		"an invitation that is not accepted yet": {types.StringNull(), types.StringValue("invited@example.com"), []string{`"email":"invited@example.com"`, `"role":"Administrator"`}, []string{"userId"}},
		"a member given by address":              {types.StringValue(memberUserId), types.StringValue("member@example.com"), []string{`"userId":"` + memberUserId + `"`}, []string{"email"}},
		"a member given by id":                   {types.StringValue(memberUserId), types.StringNull(), []string{`"userId":"` + memberUserId + `"`}, []string{"email"}},
	}

	for name, tc := range cases {
		t.Run(name+" of a team", func(t *testing.T) {
			body := sentMembershipUpdate(t, func(client *AllQuietAPIClient) error {
				_, err := client.UpdateTeamMembershipResource(context.Background(), invitationId, &TeamMembershipModel{
					TeamId: types.StringValue(invitationTeamId), UserId: tc.userId, Email: tc.email, Role: types.StringValue("Administrator"),
				})
				return err
			})
			assertRequest(t, body, append(tc.wanted, `"teamId":"`+invitationTeamId+`"`), tc.notWanted)
		})
		t.Run(name+" of an organization", func(t *testing.T) {
			body := sentMembershipUpdate(t, func(client *AllQuietAPIClient) error {
				_, err := client.UpdateOrganizationMembershipResource(context.Background(), invitationId, &OrganizationMembershipModel{
					UserId: tc.userId, Email: tc.email, Role: types.StringValue("Administrator"),
				})
				return err
			})
			assertRequest(t, body, tc.wanted, tc.notWanted)
		})
	}
}

const teamMembershipListWithAnInvitation = `{"teamMemberships":[
	{"id":"1","teamId":"` + invitationTeamId + `","userId":"` + memberUserId + `","role":"Member","activatedAt":"2026-01-02T03:04:05Z","isProvisioned":false},
	{"id":"2","teamId":"` + invitationTeamId + `","email":"invited@example.com","role":"Administrator","isProvisioned":false}
],"hasMore":false}`

func TestTeamMembershipsDataSource_ReadsAnInvitationWithoutAUser(t *testing.T) {
	var response teamMembershipsDataSourceResponse
	if err := json.Unmarshal([]byte(teamMembershipListWithAnInvitation), &response); err != nil {
		t.Fatal(err)
	}
	var data TeamMembershipsDataSourceModel

	mapTeamMembershipsResponseToDataSourceModel(&response, &data)

	if len(data.TeamMemberships) != 2 {
		t.Fatalf("expected 2 memberships, got %d", len(data.TeamMemberships))
	}
	member, invitation := data.TeamMemberships[0], data.TeamMemberships[1]
	if !member.UserId.Equal(types.StringValue(memberUserId)) || !member.ActivatedAt.Equal(types.StringValue("2026-01-02T03:04:05Z")) {
		t.Errorf("member: got user_id %s and activated_at %s", member.UserId, member.ActivatedAt)
	}
	if !invitation.UserId.IsNull() {
		t.Errorf("invitation: got user_id %s, want null", invitation.UserId)
	}
	if !invitation.Role.Equal(types.StringValue("Administrator")) {
		t.Errorf("invitation: got role %s", invitation.Role)
	}
}

func TestTeamMembershipsDataSource_ReadsTheAddressOfAnInvitation(t *testing.T) {
	var response teamMembershipsDataSourceResponse
	if err := json.Unmarshal([]byte(teamMembershipListWithAnInvitation), &response); err != nil {
		t.Fatal(err)
	}
	var data TeamMembershipsDataSourceModel

	mapTeamMembershipsResponseToDataSourceModel(&response, &data)

	if !data.TeamMemberships[0].Email.IsNull() {
		t.Errorf("member: got email %s, want null", data.TeamMemberships[0].Email)
	}
	if !data.TeamMemberships[1].Email.Equal(types.StringValue("invited@example.com")) {
		t.Errorf("invitation: got email %s", data.TeamMemberships[1].Email)
	}
	if !data.TeamMemberships[1].ActivatedAt.Equal(types.StringValue("")) {
		t.Errorf("invitation: got activated_at %s, want the empty text the data source has always held for a membership that is not accepted", data.TeamMemberships[1].ActivatedAt)
	}
}

func TestOrganizationMembership_ReadsAnInvitationWithoutAUserAndWhenItWasAccepted(t *testing.T) {
	cases := map[string]struct {
		response    string
		userId      types.String
		email       types.String
		activatedAt types.String
	}{
		"an invitation that is not accepted yet": {`{"id":"1","organizationId":"2","email":"invited@example.com","role":"Member"}`, types.StringNull(), types.StringValue("invited@example.com"), types.StringNull()},
		"a member":                               {`{"id":"1","organizationId":"2","userId":"` + memberUserId + `","role":"Member","activatedAt":"2026-01-02T03:04:05Z"}`, types.StringValue(memberUserId), types.StringNull(), types.StringValue("2026-01-02T03:04:05Z")},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var response organizationMembershipResponse
			if err := json.Unmarshal([]byte(tc.response), &response); err != nil {
				t.Fatal(err)
			}

			listed := mapOrganizationMembershipToDataSourceModel(&response)
			if !listed.UserId.Equal(tc.userId) || !listed.Email.Equal(tc.email) || !listed.ActivatedAt.Equal(tc.activatedAt) {
				t.Errorf("data source: got user_id %s, email %s, activated_at %s", listed.UserId, listed.Email, listed.ActivatedAt)
			}

			managed := OrganizationMembershipModel{ActivatedAt: types.StringValue("stale")}
			mapOrganizationMembershipResponseToModel(&response, &managed)
			if !managed.UserId.Equal(tc.userId) || !managed.ActivatedAt.Equal(tc.activatedAt) {
				t.Errorf("resource: got user_id %s, activated_at %s", managed.UserId, managed.ActivatedAt)
			}
		})
	}
}

func TestOrganizationMembership_ActivatedAtIsReadOnly(t *testing.T) {
	var response resource.SchemaResponse
	NewOrganizationMembership().Schema(context.Background(), resource.SchemaRequest{}, &response)
	attribute := response.Schema.Attributes["activated_at"]
	if attribute == nil || !attribute.IsComputed() || attribute.IsOptional() || attribute.IsRequired() {
		t.Errorf("expected activated_at to be computed only, got %+v", attribute)
	}
}

func TestMembershipDataSources_TheAddressIsSensitiveAsInTheResources(t *testing.T) {
	sources := map[string]struct {
		source datasource.DataSource
		list   string
	}{
		"allquiet_team_membership":          {NewTeamMembershipDataSource(), ""},
		"allquiet_team_memberships":         {NewTeamMembershipsDataSource(), "team_memberships"},
		"allquiet_organization_membership":  {NewOrganizationMembershipDataSource(), ""},
		"allquiet_organization_memberships": {NewOrganizationMembershipsDataSource(), "organization_memberships"},
	}

	for name, tc := range sources {
		t.Run(name, func(t *testing.T) {
			var response datasource.SchemaResponse
			tc.source.Schema(context.Background(), datasource.SchemaRequest{}, &response)
			attributes := response.Schema.Attributes
			if tc.list != "" {
				list, ok := attributes[tc.list].(datasourceschema.ListNestedAttribute)
				if !ok {
					t.Fatalf("%s is a %T", tc.list, attributes[tc.list])
				}
				attributes = list.NestedObject.Attributes
			}
			email := attributes["email"]
			if email == nil || !email.IsSensitive() || !email.IsComputed() {
				t.Errorf("expected email to be computed and sensitive, got %+v", email)
			}
		})
	}
}
