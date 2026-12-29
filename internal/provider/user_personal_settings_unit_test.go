package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// What All Quiet answers for a user whose personal settings it does not show to the API key.
const userWithoutPersonalSettings = `{"id":"1","displayName":"Member","email":"member@shop.example",
	"phoneNumber":null,"timeZoneId":null,"incidentNotificationSettings":null,"calendarPublishingSettings":null,"disableWeeklyIncidentEngagementReport":null}`

// What All Quiet answers to an API key that is limited to teams for a member of one of its teams.
const userWithMaskedPhoneNumber = `{"id":"2","displayName":"Millie Brown","email":"millie@shop.example",
	"phoneNumber":"+12****9055","timeZoneId":"Europe/Berlin","disableWeeklyIncidentEngagementReport":true,
	"incidentNotificationSettings":{"shouldSendSms":true,"delayInMinSms":5,"severitiesSms":["Critical"]},
	"calendarPublishingSettings":{"isPublished":true,"onlyIncludeTier1":false}}`

func expectNoPersonalSettings(t *testing.T, user UserDataSourceModel) {
	t.Helper()
	if !user.PhoneNumber.IsNull() || !user.TimeZoneId.IsNull() {
		t.Errorf("expected null for user %s, got phone_number %s and time_zone_id %s", user.Id, user.PhoneNumber, user.TimeZoneId)
	}
}

func expectTheMaskedPhoneNumber(t *testing.T, user UserDataSourceModel) {
	t.Helper()
	if user.PhoneNumber.ValueString() != "+12****9055" || user.TimeZoneId.ValueString() != "Europe/Berlin" {
		t.Errorf("expected the phone number as All Quiet masks it and the time zone, got %s and %s", user.PhoneNumber, user.TimeZoneId)
	}
}

func TestUserDataSource_KeepsThePersonalSettingsNullWhenAllQuietDoesNotReturnThem(t *testing.T) {
	data, _, failure := readDocumentLookup[UserDataSourceModel](t, NewUserDataSource(), map[string]string{"email": "member@shop.example"},
		answerWith(userWithoutPersonalSettings))
	if failure != "" {
		t.Fatal(failure)
	}
	expectNoPersonalSettings(t, *data)
}

func TestUserDataSource_ReadsThePhoneNumberAsAllQuietMasksIt(t *testing.T) {
	data, _, failure := readDocumentLookup[UserDataSourceModel](t, NewUserDataSource(), map[string]string{"email": "millie@shop.example"},
		answerWith(userWithMaskedPhoneNumber))
	if failure != "" {
		t.Fatal(failure)
	}
	expectTheMaskedPhoneNumber(t, *data)
}

func TestUsersDataSource_KeepsThePersonalSettingsNullPerUser(t *testing.T) {
	data, _, failure := readDocumentLookup[UsersDataSourceModel](t, NewUsersDataSource(), map[string]string{},
		answerWith(`{"users":[`+userWithoutPersonalSettings+`,`+userWithMaskedPhoneNumber+`,{"id":"3","displayName":"Left out","email":"left-out@shop.example"}],"hasMore":false}`))
	if failure != "" {
		t.Fatal(failure)
	}
	if len(data.Users) != 3 {
		t.Fatalf("expected three users, got %d", len(data.Users))
	}
	expectNoPersonalSettings(t, data.Users[0])
	expectTheMaskedPhoneNumber(t, data.Users[1])
	expectNoPersonalSettings(t, data.Users[2])
}

func TestOrganizationUsersDataSource_KeepsTheTimeZoneNullWhenAllQuietDoesNotReturnIt(t *testing.T) {
	data, _, failure := readDocumentLookup[OrganizationUsersDataSourceModel](t, NewOrganizationUsersDataSource(),
		map[string]string{"organization_id": testRootOrganizationId},
		answerWith(`{"users":[
			{"id":"1","email":"member@shop.example","displayName":"Member","timeZoneId":null,"association":"member"},
			{"id":"2","email":"left-out@shop.example","displayName":"Left out","association":"member"},
			{"id":"3","email":"millie@shop.example","displayName":"Millie Brown","timeZoneId":"Europe/Berlin","association":"provisioned"}],"hasMore":false}`))
	if failure != "" {
		t.Fatal(failure)
	}

	for _, user := range data.Users[:2] {
		if !user.TimeZoneId.IsNull() {
			t.Errorf("expected null for user %s, got time_zone_id %s", user.Id, user.TimeZoneId)
		}
	}
	if data.Users[2].TimeZoneId.ValueString() != "Europe/Berlin" {
		t.Errorf("expected the time zone All Quiet returns, got %s", data.Users[2].TimeZoneId)
	}
}

func TestPersonalSettings_EveryDescriptionSaysWhoGetsAValue(t *testing.T) {
	ctx := context.Background()
	var user, users, directory datasource.SchemaResponse
	NewUserDataSource().Schema(ctx, datasource.SchemaRequest{}, &user)
	NewUsersDataSource().Schema(ctx, datasource.SchemaRequest{}, &users)
	NewOrganizationUsersDataSource().Schema(ctx, datasource.SchemaRequest{}, &directory)

	descriptions := map[string]string{
		"data.allquiet_user.phone_number":               user.Schema.Attributes["phone_number"].GetMarkdownDescription(),
		"data.allquiet_user.time_zone_id":               user.Schema.Attributes["time_zone_id"].GetMarkdownDescription(),
		"data.allquiet_users.phone_number":              nestedDescription(t, users.Schema.Attributes["users"], "phone_number"),
		"data.allquiet_users.time_zone_id":              nestedDescription(t, users.Schema.Attributes["users"], "time_zone_id"),
		"data.allquiet_organization_users.time_zone_id": nestedDescription(t, directory.Schema.Attributes["users"], "time_zone_id"),
	}
	for attribute, description := range descriptions {
		expectations := []string{
			"Empty when All Quiet does not show the personal settings of this user to the API key",
			"a personal access token of the user",
			"an organization API key",
			"not to the personal access token of another user",
		}
		// The directory refuses an API key that is limited to teams, so its description does not name one.
		if !strings.HasPrefix(attribute, "data.allquiet_organization_users.") {
			expectations = append(expectations, "limited to teams gets them only for the members of its teams")
		}
		for _, expected := range expectations {
			if !strings.Contains(description, expected) {
				t.Errorf("%s does not say %q", attribute, expected)
			}
		}
		if strings.HasSuffix(attribute, ".phone_number") && !strings.Contains(description, "masked") {
			t.Errorf("%s does not say that the phone number can be masked", attribute)
		}
	}
}

func TestPersonalSettings_TheResourcesSayWhichKeyManagesThem(t *testing.T) {
	ctx := context.Background()
	var user, notificationSettings resource.SchemaResponse
	NewUser().Schema(ctx, resource.SchemaRequest{}, &user)
	NewUserIncidentNotificationSettings().Schema(ctx, resource.SchemaRequest{}, &notificationSettings)

	for name, description := range map[string]string{
		"allquiet_user": user.Schema.GetMarkdownDescription(),
		"allquiet_user_incident_notification_settings": notificationSettings.Schema.GetMarkdownDescription(),
	} {
		for _, expected := range []string{"an organization-wide API key", "personal access token"} {
			if !strings.Contains(description, expected) {
				t.Errorf("%s does not say %q", name, expected)
			}
		}
	}
}
