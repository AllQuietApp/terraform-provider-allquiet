package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var userOnCallReminderAttributes = []string{"on_call_reminder", "on_call_reminder_push"}

// The agreements to mail from All Quiet belong to the user. No request of the provider may name them.
var userMailAgreements = []string{"onBoardingOptin", "reviewReminderEmails", "productUpdates"}

func userResourceSchema(t *testing.T) resourceschema.Schema {
	t.Helper()
	var response resource.SchemaResponse
	NewUser().Schema(context.Background(), resource.SchemaRequest{}, &response)
	return response.Schema
}

func userOnCallReminderAttribute(t *testing.T, name string) resourceschema.BoolAttribute {
	t.Helper()
	attribute, ok := userResourceSchema(t).Attributes[name].(resourceschema.BoolAttribute)
	if !ok {
		t.Fatalf("%s is a %T", name, userResourceSchema(t).Attributes[name])
	}
	return attribute
}

func userConfiguration(t *testing.T, configured map[string]tftypes.Value) tfsdk.Config {
	t.Helper()
	userSchema := userResourceSchema(t)
	objectType, ok := userSchema.Type().TerraformType(context.Background()).(tftypes.Object)
	if !ok {
		t.Fatal("the schema of allquiet_user is no object")
	}
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}
	for name, value := range configured {
		values[name] = value
	}
	return tfsdk.Config{Schema: userSchema, Raw: tftypes.NewValue(objectType, values)}
}

func userRequestJSON(t *testing.T, plan *UserModel) string {
	t.Helper()
	var diagnostics diag.Diagnostics
	body := requestJSON(t, mapUserCreateRequest(context.Background(), plan, &diagnostics))
	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	return body
}

func TestUserRequest_SendsAnOnCallReminderOnlyWhenConfiguredAndNeverAMailAgreement(t *testing.T) {
	cases := map[string]struct {
		onCallReminder     types.Bool
		onCallReminderPush types.Bool
		wanted             []string
		notWanted          []string
	}{
		"both left out":             {types.BoolNull(), types.BoolNull(), []string{`"displayName"`}, []string{"notificationSettings", "onCallReminder"}},
		"both not yet known":        {types.BoolUnknown(), types.BoolUnknown(), []string{`"displayName"`}, []string{"notificationSettings", "onCallReminder"}},
		"only the mail":             {types.BoolValue(false), types.BoolNull(), []string{`"notificationSettings":{"onCallReminder":false}`}, []string{"onCallReminderPush"}},
		"only the push":             {types.BoolNull(), types.BoolValue(true), []string{`"notificationSettings":{"onCallReminderPush":true}`}, []string{`"onCallReminder"`}},
		"both":                      {types.BoolValue(true), types.BoolValue(false), []string{`"notificationSettings":{"onCallReminder":true,"onCallReminderPush":false}`}, nil},
		"false is a value to send":  {types.BoolValue(false), types.BoolValue(false), []string{`"onCallReminder":false`, `"onCallReminderPush":false`}, nil},
		"the push not yet known":    {types.BoolValue(true), types.BoolUnknown(), []string{`"notificationSettings":{"onCallReminder":true}`}, []string{"onCallReminderPush"}},
		"the mail left out, a push": {types.BoolNull(), types.BoolValue(false), []string{`"notificationSettings":{"onCallReminderPush":false}`}, []string{`"onCallReminder"`}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := userRequestJSON(t, &UserModel{
				DisplayName:        types.StringValue("Millie"),
				Email:              types.StringValue("millie@mail.example"),
				TimeZoneId:         types.StringValue("UTC"),
				OnCallReminder:     tc.onCallReminder,
				OnCallReminderPush: tc.onCallReminderPush,
			})

			assertRequest(t, body, tc.wanted, append(tc.notWanted, userMailAgreements...))
		})
	}
}

func TestUserRequest_HasNoFieldForAMailAgreement(t *testing.T) {
	enabled := true
	body := strings.ToLower(requestJSON(t, userCreateRequest{NotificationSettings: &userOnCallRemindersRequest{OnCallReminder: &enabled, OnCallReminderPush: &enabled}}))

	for _, agreement := range append([]string{"optin", "reviewreminder", "productupdate"}, userMailAgreements...) {
		if strings.Contains(body, strings.ToLower(agreement)) {
			t.Errorf("a request of the provider names %s: %s", agreement, body)
		}
	}
	var sent struct {
		NotificationSettings map[string]any `json:"notificationSettings"`
	}
	if err := json.Unmarshal([]byte(body), &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent.NotificationSettings) != 2 {
		t.Errorf("expected the two on-call reminders and nothing else, got %v", sent.NotificationSettings)
	}
}

func TestUserReminders_OnlyTheConfiguredOnesAreSent(t *testing.T) {
	boolean := func(value bool) tftypes.Value { return tftypes.NewValue(tftypes.Bool, value) }
	cases := map[string]struct {
		configured map[string]tftypes.Value
		wanted     []string
		notWanted  []string
	}{
		"left out, the plan holds the stored values": {nil, []string{`"displayName"`}, []string{"notificationSettings"}},
		"the mail configured":                        {map[string]tftypes.Value{"on_call_reminder": boolean(true)}, []string{`"notificationSettings":{"onCallReminder":true}`}, []string{"onCallReminderPush"}},
		"the push configured":                        {map[string]tftypes.Value{"on_call_reminder_push": boolean(false)}, []string{`"notificationSettings":{"onCallReminderPush":false}`}, []string{`"onCallReminder"`}},
		"both configured": {
			map[string]tftypes.Value{"on_call_reminder": boolean(true), "on_call_reminder_push": boolean(false)},
			[]string{`"notificationSettings":{"onCallReminder":true,"onCallReminderPush":false}`}, nil,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			plan := &UserModel{
				DisplayName:        types.StringValue("Millie"),
				Email:              types.StringValue("millie@mail.example"),
				TimeZoneId:         types.StringValue("UTC"),
				OnCallReminder:     types.BoolValue(true),
				OnCallReminderPush: types.BoolValue(false),
			}

			diagnostics := keepOnlyTheConfiguredOnCallReminders(context.Background(), userConfiguration(t, tc.configured), plan)

			if diagnostics.HasError() {
				t.Fatal(diagnostics)
			}
			assertRequest(t, userRequestJSON(t, plan), tc.wanted, append(tc.notWanted, userMailAgreements...))
		})
	}
}

func TestUserReminders_HiddenAndLeftOutNothingIsSentAndTheStateStaysEmpty(t *testing.T) {
	plan := &UserModel{
		DisplayName:        types.StringValue("Millie"),
		Email:              types.StringValue("millie@mail.example"),
		TimeZoneId:         types.StringValue("UTC"),
		OnCallReminder:     types.BoolNull(),
		OnCallReminderPush: types.BoolNull(),
	}

	diagnostics := keepOnlyTheConfiguredOnCallReminders(context.Background(), userConfiguration(t, nil), plan)

	if diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	assertRequest(t, userRequestJSON(t, plan), []string{`"displayName"`}, append([]string{"notificationSettings", "onCallReminder"}, userMailAgreements...))

	var hidden userResponse
	if err := json.Unmarshal([]byte(`{"id":"1","displayName":"Millie","timeZoneId":"UTC"}`), &hidden); err != nil {
		t.Fatal(err)
	}
	mapUserResponseToModel(&hidden, plan)
	if !plan.OnCallReminder.IsNull() || !plan.OnCallReminderPush.IsNull() {
		t.Errorf("expected no reminders in the state, got %s and %s", plan.OnCallReminder, plan.OnCallReminderPush)
	}
}

func TestUserResponse_ReadsTheOnCallReminders(t *testing.T) {
	cases := map[string]struct {
		response string
		mail     types.Bool
		push     types.Bool
	}{
		"both on":            {`{"id":"1","notificationSettings":{"onBoardingOptin":true,"onCallReminder":true,"onCallReminderPush":true,"reviewReminderEmails":true,"productUpdates":true}}`, types.BoolValue(true), types.BoolValue(true)},
		"both off":           {`{"id":"1","notificationSettings":{"onCallReminder":false,"onCallReminderPush":false}}`, types.BoolValue(false), types.BoolValue(false)},
		"one of each":        {`{"id":"1","notificationSettings":{"onCallReminder":false,"onCallReminderPush":true}}`, types.BoolValue(false), types.BoolValue(true)},
		"hidden":             {`{"id":"1"}`, types.BoolNull(), types.BoolNull()},
		"an explicit null":   {`{"id":"1","notificationSettings":null}`, types.BoolNull(), types.BoolNull()},
		"an older All Quiet": {`{"id":"1","displayName":"Millie","timeZoneId":"UTC"}`, types.BoolNull(), types.BoolNull()},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var response userResponse
			if err := json.Unmarshal([]byte(tc.response), &response); err != nil {
				t.Fatal(err)
			}
			model := UserModel{OnCallReminder: types.BoolUnknown(), OnCallReminderPush: types.BoolUnknown()}

			mapUserResponseToModel(&response, &model)

			if !model.OnCallReminder.Equal(tc.mail) || !model.OnCallReminderPush.Equal(tc.push) {
				t.Errorf("expected %s and %s, got %s and %s", tc.mail, tc.push, model.OnCallReminder, model.OnCallReminderPush)
			}
		})
	}
}

func TestUserOnCallReminders_AreOptionalAndKeptByAllQuiet(t *testing.T) {
	for _, name := range userOnCallReminderAttributes {
		attribute := userOnCallReminderAttribute(t, name)

		if !attribute.Optional || !attribute.Computed || attribute.Required || attribute.Sensitive || attribute.Default != nil {
			t.Errorf("expected %s to be optional and computed without a default, got optional %t, computed %t, required %t, sensitive %t", name, attribute.Optional, attribute.Computed, attribute.Required, attribute.Sensitive)
		}
		for _, said := range []string{"If you leave this out", "new user", "keeps", "web app"} {
			if !strings.Contains(attribute.MarkdownDescription, said) {
				t.Errorf("the description of %s does not say %q: %s", name, said, attribute.MarkdownDescription)
			}
		}
	}
}

func TestUserOnCallReminders_ALeftOutReminderPlansWhatIsStored(t *testing.T) {
	existing := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})}
	beingCreated := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, nil)}
	cases := map[string]struct {
		state    tfsdk.State
		config   types.Bool
		stored   types.Bool
		planned  types.Bool
		expected types.Bool
	}{
		"left out, on is stored":  {existing, types.BoolNull(), types.BoolValue(true), types.BoolUnknown(), types.BoolValue(true)},
		"left out, off is stored": {existing, types.BoolNull(), types.BoolValue(false), types.BoolUnknown(), types.BoolValue(false)},
		"left out, hidden":        {existing, types.BoolNull(), types.BoolNull(), types.BoolUnknown(), types.BoolNull()},
		"left out of a new user":  {beingCreated, types.BoolNull(), types.BoolNull(), types.BoolUnknown(), types.BoolUnknown()},
		"configured":              {existing, types.BoolValue(false), types.BoolValue(true), types.BoolValue(false), types.BoolValue(false)},
	}

	for _, name := range userOnCallReminderAttributes {
		attribute := userOnCallReminderAttribute(t, name)
		for caseName, tc := range cases {
			t.Run(name+" "+caseName, func(t *testing.T) {
				request := planmodifier.BoolRequest{Path: path.Root(name), State: tc.state, ConfigValue: tc.config, StateValue: tc.stored, PlanValue: tc.planned}
				response := planmodifier.BoolResponse{PlanValue: request.PlanValue}

				for _, modifier := range attribute.PlanModifiers {
					modifier.PlanModifyBool(context.Background(), request, &response)
				}

				if !response.PlanValue.Equal(tc.expected) {
					t.Errorf("expected %s, got %s", tc.expected, response.PlanValue)
				}
			})
		}
	}
}

func TestUserDataSource_ReadsTheOnCallReminders(t *testing.T) {
	var schemaResponse datasource.SchemaResponse
	NewUserDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &schemaResponse)
	for _, name := range userOnCallReminderAttributes {
		attribute, found := schemaResponse.Schema.Attributes[name]
		if !found || !attribute.IsComputed() || attribute.IsOptional() || attribute.IsRequired() {
			t.Errorf("expected %s of the data source to be read-only", name)
		}
	}

	var listSchemaResponse datasource.SchemaResponse
	NewUsersDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &listSchemaResponse)
	users, ok := listSchemaResponse.Schema.Attributes["users"].(datasourceschema.ListNestedAttribute)
	if !ok {
		t.Fatal("users of the list data source is no nested list")
	}
	for _, name := range userOnCallReminderAttributes {
		if attribute, found := users.NestedObject.Attributes[name]; !found || !attribute.IsComputed() {
			t.Errorf("expected %s of a user in the list data source to be read-only", name)
		}
	}

	cases := map[string]struct {
		response string
		mail     types.Bool
		push     types.Bool
	}{
		"shown":  {`{"id":"1","notificationSettings":{"onCallReminder":false,"onCallReminderPush":true,"productUpdates":true}}`, types.BoolValue(false), types.BoolValue(true)},
		"hidden": {`{"id":"1"}`, types.BoolNull(), types.BoolNull()},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var response userDataSourceResponse
			if err := json.Unmarshal([]byte(tc.response), &response); err != nil {
				t.Fatal(err)
			}
			var model UserDataSourceModel

			mapUserResponseToDataSourceModel(&response, &model)

			if !model.OnCallReminder.Equal(tc.mail) || !model.OnCallReminderPush.Equal(tc.push) {
				t.Errorf("expected %s and %s, got %s and %s", tc.mail, tc.push, model.OnCallReminder, model.OnCallReminderPush)
			}
		})
	}
}
