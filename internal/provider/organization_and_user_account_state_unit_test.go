package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func organizationFromAnswer(t *testing.T, answer string) OrganizationModel {
	t.Helper()
	var response organizationResponse
	if err := json.Unmarshal([]byte(answer), &response); err != nil {
		t.Fatal(err)
	}
	var data OrganizationModel
	mapOrganizationResponseToModel(&response, &data)
	return data
}

func TestOrganization_ReadsTheRootTheBillableUserAndTheTimesOfASubOrganization(t *testing.T) {
	data := organizationFromAnswer(t, `{
		"id":"`+testSubOrganizationId+`","displayName":"Europe","rootOrganizationId":"`+testRootOrganizationId+`",
		"isRootOrganization":false,"rootOrganization":{"id":"`+testRootOrganizationId+`","displayName":"Shop"},
		"billableUserId":"77777777-7777-7777-7777-777777777777",
		"createdAt":"2026-01-02T03:04:05Z","updatedAt":"2026-02-03T04:05:06Z"}`)

	if data.IsRootOrganization.IsNull() || data.IsRootOrganization.ValueBool() {
		t.Errorf("expected is_root_organization false, got %s", data.IsRootOrganization)
	}
	if data.RootOrganizationId.ValueString() != testRootOrganizationId || data.RootOrganizationDisplayName.ValueString() != "Shop" {
		t.Errorf("unexpected root %s %s", data.RootOrganizationId, data.RootOrganizationDisplayName)
	}
	if data.BillableUserId.ValueString() != "77777777-7777-7777-7777-777777777777" {
		t.Errorf("unexpected billable_user_id %s", data.BillableUserId)
	}
	if data.CreatedAt.ValueString() != "2026-01-02T03:04:05Z" || data.UpdatedAt.ValueString() != "2026-02-03T04:05:06Z" {
		t.Errorf("unexpected created_at %s and updated_at %s", data.CreatedAt, data.UpdatedAt)
	}
}

func TestOrganization_LeavesEmptyWhatARootOrganizationDoesNotHave(t *testing.T) {
	data := organizationFromAnswer(t, `{"id":"`+testRootOrganizationId+`","displayName":"Shop","isRootOrganization":true,"createdAt":"2026-01-02T03:04:05Z"}`)

	if !data.IsRootOrganization.ValueBool() {
		t.Errorf("expected is_root_organization true, got %s", data.IsRootOrganization)
	}
	if !data.RootOrganizationId.IsNull() || !data.RootOrganizationDisplayName.IsNull() || !data.BillableUserId.IsNull() || !data.UpdatedAt.IsNull() {
		t.Errorf("expected null for what All Quiet leaves out, got %+v", data)
	}
}

func TestOrganization_TheNewAttributesAreReadOnly(t *testing.T) {
	ctx := context.Background()
	var resourceSchema resource.SchemaResponse
	NewOrganization().Schema(ctx, resource.SchemaRequest{}, &resourceSchema)
	var dataSourceSchema datasource.SchemaResponse
	NewOrganizationDataSource().Schema(ctx, datasource.SchemaRequest{}, &dataSourceSchema)

	for _, name := range []string{"root_organization_id", "is_root_organization", "root_organization_display_name", "billable_user_id", "created_at", "updated_at"} {
		if attribute, found := resourceSchema.Schema.Attributes[name]; !found || !attribute.IsComputed() || attribute.IsOptional() || attribute.IsRequired() {
			t.Errorf("expected %s of the resource to be read-only", name)
		}
		if attribute, found := dataSourceSchema.Schema.Attributes[name]; !found || !attribute.IsComputed() || attribute.IsOptional() || attribute.IsRequired() {
			t.Errorf("expected %s of the data source to be read-only", name)
		}
	}
}

func userFromAnswer(t *testing.T, answer string) UserModel {
	t.Helper()
	var response userResponse
	if err := json.Unmarshal([]byte(answer), &response); err != nil {
		t.Fatal(err)
	}
	var data UserModel
	mapUserResponseToModel(&response, &data)
	return data
}

func TestUser_ReadsTheAccountState(t *testing.T) {
	data := userFromAnswer(t, `{"id":"1","displayName":"Millie Brown","email":"millie@shop.example","timeZoneId":"UTC",
		"emailConfirmed":false,"isProvisioned":true,"provisioningSource":"Terraform"}`)

	if data.EmailConfirmed.IsNull() || data.EmailConfirmed.ValueBool() {
		t.Errorf("expected email_confirmed false, got %s", data.EmailConfirmed)
	}
	if !data.IsProvisioned.ValueBool() || data.ProvisioningSource.ValueString() != "Terraform" {
		t.Errorf("unexpected is_provisioned %s and provisioning_source %s", data.IsProvisioned, data.ProvisioningSource)
	}
}

func TestUser_KeepsTheAccountStateNullWhenAllQuietDoesNotReturnIt(t *testing.T) {
	data := userFromAnswer(t, `{"id":"1","displayName":"Millie Brown","email":"millie@shop.example","timeZoneId":"UTC"}`)

	if !data.EmailConfirmed.IsNull() || !data.IsProvisioned.IsNull() || !data.ProvisioningSource.IsNull() {
		t.Errorf("expected null, got %s %s %s", data.EmailConfirmed, data.IsProvisioned, data.ProvisioningSource)
	}
}

func TestUser_TheAccountStateIsReadOnlyAndNotSent(t *testing.T) {
	var schema resource.SchemaResponse
	NewUser().Schema(context.Background(), resource.SchemaRequest{}, &schema)
	for _, name := range []string{"email_confirmed", "is_provisioned", "provisioning_source"} {
		if attribute, found := schema.Schema.Attributes[name]; !found || !attribute.IsComputed() || attribute.IsOptional() || attribute.IsRequired() {
			t.Errorf("expected %s to be read-only", name)
		}
	}

	plan := UserModel{
		DisplayName: types.StringValue("Millie Brown"), Email: types.StringValue("millie@shop.example"), TimeZoneId: types.StringValue("UTC"),
		UserName: types.StringNull(), CalendarPublishingSettings: types.ObjectNull(calendarPublishingSettingsAttributeTypes),
		EmailConfirmed: types.BoolValue(true), IsProvisioned: types.BoolValue(true), ProvisioningSource: types.StringValue("Terraform"),
	}
	body, err := json.Marshal(mapUserCreateRequest(context.Background(), &plan, nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"displayName":"Millie Brown","email":"millie@shop.example","timeZoneId":"UTC"}` {
		t.Errorf("unexpected request %s", body)
	}
}

func TestUserDataSource_ReadsTheAccountStateAndKeepsItNullWhenItIsNotReturned(t *testing.T) {
	data, _, failure := readDocumentLookup[UserDataSourceModel](t, NewUserDataSource(), map[string]string{"email": "millie@shop.example"},
		answerWith(`{"id":"1","displayName":"Millie Brown","email":"millie@shop.example","emailConfirmed":true,"isProvisioned":false}`))
	if failure != "" {
		t.Fatal(failure)
	}
	if !data.EmailConfirmed.ValueBool() || data.IsProvisioned.IsNull() || data.IsProvisioned.ValueBool() || !data.ProvisioningSource.IsNull() {
		t.Errorf("unexpected account state %s %s %s", data.EmailConfirmed, data.IsProvisioned, data.ProvisioningSource)
	}

	data, _, failure = readDocumentLookup[UserDataSourceModel](t, NewUserDataSource(), map[string]string{"email": "millie@shop.example"},
		answerWith(`{"id":"1","displayName":"Millie Brown","email":"millie@shop.example"}`))
	if failure != "" {
		t.Fatal(failure)
	}
	if !data.EmailConfirmed.IsNull() || !data.IsProvisioned.IsNull() || !data.ProvisioningSource.IsNull() {
		t.Errorf("expected null, got %s %s %s", data.EmailConfirmed, data.IsProvisioned, data.ProvisioningSource)
	}
}

func TestOrganizationUsersDataSource_ReadsEveryPageOfTheSearch(t *testing.T) {
	data, requests, failure := readDocumentLookup[OrganizationUsersDataSourceModel](t, NewOrganizationUsersDataSource(),
		map[string]string{"organization_id": testRootOrganizationId, "search": "shop.example"},
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("offset") == "0" {
				_, _ = w.Write([]byte(`{"users":[{"id":"1","email":"millie@shop.example","displayName":"Millie Brown","timeZoneId":"Europe/Berlin",
					"emailConfirmed":true,"isProvisioned":true,"provisioningSource":"Terraform","association":"provisioned"}],"hasMore":true}`))
				return
			}
			_, _ = w.Write([]byte(`{"users":[{"id":"2","emailConfirmed":false,"isProvisioned":false,"association":"member"}],"hasMore":false}`))
		})
	if failure != "" {
		t.Fatal(failure)
	}

	list := "/organizations/" + testRootOrganizationId + "/users?search=shop.example&limit=100&offset="
	if len(requests) != 2 || requests[0] != list+"0" || requests[1] != list+"1" {
		t.Errorf("unexpected requests %v", requests)
	}
	if len(data.Users) != 2 {
		t.Fatalf("expected two users, got %d", len(data.Users))
	}
	first, second := data.Users[0], data.Users[1]
	if first.Id.ValueString() != "1" || first.Email.ValueString() != "millie@shop.example" || first.DisplayName.ValueString() != "Millie Brown" ||
		first.TimeZoneId.ValueString() != "Europe/Berlin" || !first.EmailConfirmed.ValueBool() || !first.IsProvisioned.ValueBool() ||
		first.ProvisioningSource.ValueString() != "Terraform" || first.Association.ValueString() != "provisioned" {
		t.Errorf("unexpected first user %+v", first)
	}
	if !second.Email.IsNull() || !second.DisplayName.IsNull() || !second.TimeZoneId.IsNull() || !second.ProvisioningSource.IsNull() ||
		second.EmailConfirmed.IsNull() || second.EmailConfirmed.ValueBool() || second.IsProvisioned.ValueBool() || second.Association.ValueString() != "member" {
		t.Errorf("unexpected second user %+v", second)
	}
}

func TestOrganizationUsersDataSource_WithoutASearchSendsNone(t *testing.T) {
	data, requests, failure := readDocumentLookup[OrganizationUsersDataSourceModel](t, NewOrganizationUsersDataSource(),
		map[string]string{"organization_id": testRootOrganizationId}, answerWith(`{"users":[],"hasMore":false}`))
	if failure != "" {
		t.Fatal(failure)
	}
	expectOneRequest(t, requests, "/organizations/"+testRootOrganizationId+"/users?limit=100&offset=0")
	if data.Users == nil || len(data.Users) != 0 {
		t.Errorf("expected an empty list, got %v", data.Users)
	}
}

// All Quiet leaves the account state out for a user whom the organization of the API key did not provision.
func TestOrganizationUsersDataSource_KeepsTheAccountStateNullWhenAllQuietDoesNotReturnIt(t *testing.T) {
	data, _, failure := readDocumentLookup[OrganizationUsersDataSourceModel](t, NewOrganizationUsersDataSource(),
		map[string]string{"organization_id": testRootOrganizationId},
		answerWith(`{"users":[
			{"id":"1","email":"member@shop.example","displayName":"Member","association":"member"},
			{"id":"2","emailConfirmed":null,"isProvisioned":null,"provisioningSource":null,"association":"member"},
			{"id":"3","emailConfirmed":false,"isProvisioned":false,"association":"member"}],"hasMore":false}`))
	if failure != "" {
		t.Fatal(failure)
	}

	for _, user := range data.Users[:2] {
		if !user.EmailConfirmed.IsNull() || !user.IsProvisioned.IsNull() || !user.ProvisioningSource.IsNull() {
			t.Errorf("expected null for user %s, got email_confirmed %s, is_provisioned %s, provisioning_source %s", user.Id, user.EmailConfirmed, user.IsProvisioned, user.ProvisioningSource)
		}
	}
	returned := data.Users[2]
	if returned.EmailConfirmed.IsNull() || returned.EmailConfirmed.ValueBool() || returned.IsProvisioned.IsNull() || returned.IsProvisioned.ValueBool() {
		t.Errorf("expected false where All Quiet returns false, got %s %s", returned.EmailConfirmed, returned.IsProvisioned)
	}
}

func TestUsersDataSource_KeepsTheAccountStateNullWhenAllQuietDoesNotReturnIt(t *testing.T) {
	data, _, failure := readDocumentLookup[UsersDataSourceModel](t, NewUsersDataSource(), map[string]string{},
		answerWith(`{"users":[{"id":"1","displayName":"Member","email":"member@shop.example","emailConfirmed":null,"isProvisioned":null},
			{"id":"2","displayName":"Millie Brown","email":"millie@shop.example","emailConfirmed":false,"isProvisioned":true,"provisioningSource":"Terraform"}],"hasMore":false}`))
	if failure != "" {
		t.Fatal(failure)
	}
	member, provisioned := data.Users[0], data.Users[1]
	if !member.EmailConfirmed.IsNull() || !member.IsProvisioned.IsNull() || !member.ProvisioningSource.IsNull() {
		t.Errorf("expected null, got %s %s %s", member.EmailConfirmed, member.IsProvisioned, member.ProvisioningSource)
	}
	if provisioned.EmailConfirmed.IsNull() || provisioned.EmailConfirmed.ValueBool() || !provisioned.IsProvisioned.ValueBool() || provisioned.ProvisioningSource.ValueString() != "Terraform" {
		t.Errorf("unexpected account state %s %s %s", provisioned.EmailConfirmed, provisioned.IsProvisioned, provisioned.ProvisioningSource)
	}
}

func TestAccountState_EveryDescriptionSaysWhoGetsAValue(t *testing.T) {
	ctx := context.Background()
	var user resource.SchemaResponse
	NewUser().Schema(ctx, resource.SchemaRequest{}, &user)
	var userDataSource, users, directory datasource.SchemaResponse
	NewUserDataSource().Schema(ctx, datasource.SchemaRequest{}, &userDataSource)
	NewUsersDataSource().Schema(ctx, datasource.SchemaRequest{}, &users)
	NewOrganizationUsersDataSource().Schema(ctx, datasource.SchemaRequest{}, &directory)

	descriptions := map[string]func(name string) string{
		"allquiet_user":                    func(name string) string { return user.Schema.Attributes[name].GetMarkdownDescription() },
		"data.allquiet_user":               func(name string) string { return userDataSource.Schema.Attributes[name].GetMarkdownDescription() },
		"data.allquiet_users":              func(name string) string { return nestedDescription(t, users.Schema.Attributes["users"], name) },
		"data.allquiet_organization_users": func(name string) string { return nestedDescription(t, directory.Schema.Attributes["users"], name) },
	}
	for source, description := range descriptions {
		for _, name := range []string{"email_confirmed", "is_provisioned", "provisioning_source"} {
			text := description(name)
			for _, expected := range []string{
				"Empty when All Quiet does not show the account state of this user to the API key",
				"an organization-wide API key of the organization that provisioned the user",
				"a personal access token of the user",
				"not for a user who is only a member of the organization",
			} {
				if !strings.Contains(text, expected) {
					t.Errorf("%s.%s does not say %q", source, name, expected)
				}
			}
		}
	}
}

func nestedDescription(t *testing.T, list dsschema.Attribute, name string) string {
	t.Helper()
	nested, ok := list.(dsschema.ListNestedAttribute)
	if !ok {
		t.Fatal("expected a nested list")
	}
	return nested.NestedObject.Attributes[name].GetMarkdownDescription()
}
