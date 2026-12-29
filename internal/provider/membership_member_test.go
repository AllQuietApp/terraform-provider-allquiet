package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const memberUserId = "22222222-2222-2222-2222-222222222222"

func TestIsSameMember(t *testing.T) {
	lookupFailed := errors.New("lookup failed")
	storedUser := types.StringValue(memberUserId)

	cases := map[string]struct {
		plannedEmail types.String
		storedEmail  types.String
		storedUserId types.String
		emailOfUser  string
		lookupError  error
		wantSame     bool
		wantError    error
		wantLookups  int
	}{
		"same address in another case": {
			plannedEmail: types.StringValue("Member@Example.com"),
			storedEmail:  types.StringValue("member@example.com"),
			storedUserId: storedUser,
			wantSame:     true,
		},
		"no stored address and the user has the planned one": {
			plannedEmail: types.StringValue("member@example.com"),
			storedEmail:  types.StringNull(),
			storedUserId: storedUser,
			emailOfUser:  "Member@example.com",
			wantSame:     true,
			wantLookups:  1,
		},
		"another stored address and the user has the planned one": {
			plannedEmail: types.StringValue("renamed@example.com"),
			storedEmail:  types.StringValue("member@example.com"),
			storedUserId: storedUser,
			emailOfUser:  "renamed@example.com",
			wantSame:     true,
			wantLookups:  1,
		},
		"the user has another address": {
			plannedEmail: types.StringValue("other@example.com"),
			storedEmail:  types.StringValue("member@example.com"),
			storedUserId: storedUser,
			emailOfUser:  "member@example.com",
			wantLookups:  1,
		},
		"the lookup fails": {
			plannedEmail: types.StringValue("renamed@example.com"),
			storedEmail:  types.StringValue("member@example.com"),
			storedUserId: storedUser,
			lookupError:  lookupFailed,
			wantError:    lookupFailed,
			wantLookups:  1,
		},
		"an invitation that is not accepted yet and the same address": {
			plannedEmail: types.StringValue("Member@example.com"),
			storedEmail:  types.StringValue("member@example.com"),
			storedUserId: types.StringNull(),
			wantSame:     true,
		},
		"an invitation that is not accepted yet and another address": {
			plannedEmail: types.StringValue("other@example.com"),
			storedEmail:  types.StringValue("member@example.com"),
			storedUserId: types.StringNull(),
		},
		"no stored user and no stored address": {
			plannedEmail: types.StringValue("member@example.com"),
			storedEmail:  types.StringNull(),
			storedUserId: types.StringNull(),
		},
		"unknown planned address": {
			plannedEmail: types.StringUnknown(),
			storedEmail:  types.StringValue("member@example.com"),
			storedUserId: storedUser,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			lookups := 0
			userHasEmail := func(id string, email string) (bool, error) {
				lookups++
				if tc.lookupError != nil {
					return false, tc.lookupError
				}
				return id == memberUserId && strings.EqualFold(email, tc.emailOfUser), nil
			}

			same, err := isSameMember(tc.plannedEmail, tc.storedEmail, tc.storedUserId, userHasEmail)

			if !errors.Is(err, tc.wantError) {
				t.Errorf("error: got %v, want %v", err, tc.wantError)
			}
			if same != tc.wantSame {
				t.Errorf("same member: got %t, want %t", same, tc.wantSame)
			}
			if lookups != tc.wantLookups {
				t.Errorf("lookups: got %d, want %d", lookups, tc.wantLookups)
			}
		})
	}
}

func TestUserHasEmail(t *testing.T) {
	cases := map[string]struct {
		status    int
		body      string
		want      bool
		wantError bool
	}{
		"the user has the address in another case": {http.StatusOK, `{"id":"` + memberUserId + `","email":"Member@example.com"}`, true, false},
		"the user has another address":             {http.StatusOK, `{"id":"` + memberUserId + `","email":"other@example.com"}`, false, false},
		"the key may not read the user":            {http.StatusForbidden, `{}`, false, true},
		"the user is not found":                    {http.StatusNotFound, `{}`, false, true},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/user/"+memberUserId {
					t.Errorf("unexpected request %s", r.URL.Path)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")

			got, err := client.userHasEmail(context.Background(), memberUserId, "member@example.com")

			if (err != nil) != tc.wantError {
				t.Errorf("error: got %v, want an error: %t", err, tc.wantError)
			}
			if got != tc.want {
				t.Errorf("has the address: got %t, want %t", got, tc.want)
			}
		})
	}
}

func TestUserHasEmail_WithoutAClientIsAnError(t *testing.T) {
	var client *AllQuietAPIClient

	got, err := client.userHasEmail(context.Background(), memberUserId, "member@example.com")

	if err == nil || got {
		t.Errorf("got %t and error %v, want false and an error", got, err)
	}
}

func planMemberWithAnotherAddress(t *testing.T, userStatus int, userBody string) (resource.ModifyPlanResponse, types.String) {
	t.Helper()
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(userStatus)
		_, _ = w.Write([]byte(userBody))
	}))
	defer server.Close()
	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")

	var schemaResponse resource.SchemaResponse
	NewTeamMembership().Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
	stored := TeamMembershipModel{
		Id:     types.StringValue("33333333-3333-3333-3333-333333333333"),
		TeamId: types.StringValue("44444444-4444-4444-4444-444444444444"),
		UserId: types.StringValue(memberUserId),
		Email:  types.StringValue("member@example.com"),
		Role:   types.StringValue("Member"),
	}
	planned := stored
	planned.UserId = types.StringUnknown()
	planned.Email = types.StringValue("renamed@example.com")

	state := tfsdk.State{Schema: schemaResponse.Schema}
	if diagnostics := state.Set(ctx, &stored); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	plan := tfsdk.Plan{Schema: schemaResponse.Schema}
	if diagnostics := plan.Set(ctx, &planned); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}

	response := resource.ModifyPlanResponse{Plan: plan}
	planMember(ctx, client, resource.ModifyPlanRequest{State: state, Plan: plan}, &response)

	var plannedUserId types.String
	if diagnostics := response.Plan.GetAttribute(ctx, path.Root("user_id"), &plannedUserId); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	return response, plannedUserId
}

func TestPlanMember_KeepsTheMembershipWhenItsUserHasTheNewAddress(t *testing.T) {
	response, plannedUserId := planMemberWithAnotherAddress(t, http.StatusOK, `{"id":"`+memberUserId+`","email":"renamed@example.com"}`)

	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", response.Diagnostics)
	}
	if len(response.RequiresReplace) != 0 {
		t.Errorf("expected no replacement, got %v", response.RequiresReplace)
	}
	if !plannedUserId.Equal(types.StringValue(memberUserId)) {
		t.Errorf("planned user_id: got %s, want the stored user", plannedUserId)
	}
}

func TestPlanMember_ReplacesTheMembershipWhenTheAddressBelongsToSomeoneElse(t *testing.T) {
	response, plannedUserId := planMemberWithAnotherAddress(t, http.StatusOK, `{"id":"`+memberUserId+`","email":"member@example.com"}`)

	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", response.Diagnostics)
	}
	if len(response.RequiresReplace) != 1 || !response.RequiresReplace[0].Equal(path.Root("user_id")) {
		t.Errorf("expected a replacement because of user_id, got %v", response.RequiresReplace)
	}
	if !plannedUserId.IsUnknown() {
		t.Errorf("planned user_id: got %s, want unknown", plannedUserId)
	}
}

func TestPlanMember_FailsInsteadOfReplacingWhenTheUserCannotBeRead(t *testing.T) {
	response, _ := planMemberWithAnotherAddress(t, http.StatusForbidden, `{}`)

	if len(response.RequiresReplace) != 0 {
		t.Errorf("expected no replacement, got %v", response.RequiresReplace)
	}
	if response.Diagnostics.ErrorsCount() != 1 {
		t.Fatalf("expected one error, got %v", response.Diagnostics)
	}
	failure := response.Diagnostics.Errors()[0]
	if failure.Summary() != "Client Error" || !strings.Contains(failure.Detail(), "Unable to check whether the member of this membership has the configured email address") {
		t.Errorf("unexpected error: %s: %s", failure.Summary(), failure.Detail())
	}
	if strings.Contains(failure.Detail(), "example.com") {
		t.Error("the error names the address, which is a sensitive attribute")
	}
}
