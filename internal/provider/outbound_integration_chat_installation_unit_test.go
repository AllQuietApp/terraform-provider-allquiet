package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	exampleInstallationId      = "6f1c2a0e-7c55-4f0b-9a37-2d1e8b4c9a10"
	exampleOtherInstallationId = "b3d9e6a4-1f28-4c7d-8e52-0a6f3c1d7b99"
)

type recordedRequest struct {
	method string
	body   string
}

// startOutboundIntegrationApi answers every request with the given integration and records what it was sent. Like All
// Quiet, the stand-in for a correct answer returns no installation id.
func startOutboundIntegrationApi(t *testing.T, answer string) (*AllQuietAPIClient, *[]recordedRequest) {
	t.Helper()
	requests := &[]recordedRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		*requests = append(*requests, recordedRequest{r.Method, string(body)})
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	return NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test"), requests
}

func chatIntegrationAnswer(integrationType string, settings string) string {
	return `{"id":"0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31","displayName":"Chat","teamId":"7a2c9e4b-6d1f-4b3a-9c58-1f0e3d5b7a92","type":"` + integrationType + `",` + settings +
		`"hasValidConfiguration":true,"connection":{"isConnected":true}}`
}

func TestChatInstallationCreate_SendsTheInstallationIdAndKeepsTheConfiguredOneInTheState(t *testing.T) {
	cases := map[string]struct {
		answer string
		plan   *OutboundIntegrationModel
		wanted string
		read   func(*OutboundIntegrationModel) types.String
	}{
		"Microsoft Teams": {
			chatIntegrationAnswer("Teams", `"teamsSettings":{"channelIds":[],"tagOnCallMembers":null},`),
			&OutboundIntegrationModel{Type: types.StringValue("Teams"), TeamsSettings: &TeamsSettings{
				InstallationId:                types.StringValue(exampleInstallationId),
				ChannelIds:                    types.ListUnknown(types.StringType),
				IsTeamsMessagePayloadReadOnly: types.BoolUnknown(),
				TagOnCallMembers:              types.BoolUnknown(),
			}},
			`"teamsSettings":{"installationId":"` + exampleInstallationId + `"}`,
			func(data *OutboundIntegrationModel) types.String { return data.TeamsSettings.InstallationId },
		},
		"Google Chat": {
			chatIntegrationAnswer("GoogleChat", ""),
			&OutboundIntegrationModel{Type: types.StringValue("GoogleChat"), GoogleChatSettings: &GoogleChatSettings{InstallationId: types.StringValue(exampleInstallationId)}},
			`"googleChatSettings":{"installationId":"` + exampleInstallationId + `"}`,
			func(data *OutboundIntegrationModel) types.String { return data.GoogleChatSettings.InstallationId },
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client, requests := startOutboundIntegrationApi(t, tc.answer)

			response, err := client.CreateOutboundIntegrationResource(context.Background(), tc.plan)
			if err != nil {
				t.Fatal(err)
			}
			mapOutboundIntegrationResponseToModel(context.Background(), response, tc.plan)

			if len(*requests) != 1 || (*requests)[0].method != http.MethodPost {
				t.Fatalf("expected one POST, got %+v", *requests)
			}
			assertRequest(t, (*requests)[0].body, []string{tc.wanted}, nil)
			if got := tc.read(tc.plan); got.ValueString() != exampleInstallationId {
				t.Errorf("expected the configured installation id in the state, got %s", got)
			}
			if !tc.plan.IsConnected.ValueBool() {
				t.Error("expected the integration to be connected")
			}
		})
	}
}

func TestChatInstallationUpdate_RepeatsTheInstallationIdOfThePlanOrSendsNone(t *testing.T) {
	answer := chatIntegrationAnswer("Teams", `"teamsSettings":{"channelIds":[]},`)
	withId := &OutboundIntegrationModel{
		Id:                 types.StringValue("0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31"),
		TeamsSettings:      &TeamsSettings{InstallationId: types.StringValue(exampleInstallationId), ChannelIds: types.ListUnknown(types.StringType)},
		GoogleChatSettings: &GoogleChatSettings{InstallationId: types.StringValue(exampleOtherInstallationId)},
	}
	withoutId := &OutboundIntegrationModel{
		Id:                 withId.Id,
		TeamsSettings:      &TeamsSettings{InstallationId: types.StringNull(), ChannelIds: types.ListUnknown(types.StringType)},
		GoogleChatSettings: &GoogleChatSettings{InstallationId: types.StringUnknown()},
	}
	withoutBlocks := &OutboundIntegrationModel{Id: withId.Id}

	client, requests := startOutboundIntegrationApi(t, answer)
	for _, plan := range []*OutboundIntegrationModel{withId, withoutId, withoutBlocks} {
		if _, err := client.UpdateOutboundIntegrationResource(context.Background(), plan.Id.ValueString(), plan, withId); err != nil {
			t.Fatal(err)
		}
	}

	if len(*requests) != 3 {
		t.Fatalf("expected three requests, got %d", len(*requests))
	}
	for _, request := range *requests {
		if request.method != http.MethodPut {
			t.Errorf("expected a PUT, got %s", request.method)
		}
	}
	assertRequest(t, (*requests)[0].body, []string{
		`"teamsSettings":{"installationId":"` + exampleInstallationId + `"}`,
		`"googleChatSettings":{"installationId":"` + exampleOtherInstallationId + `"}`,
	}, nil)
	assertRequest(t, (*requests)[1].body, []string{`"teamsSettings":{}`, `"googleChatSettings":{}`}, []string{"installationId"})
	assertRequest(t, (*requests)[2].body, nil, []string{"installationId", "teamsSettings", "googleChatSettings"})
}

// An answer never carries the id. Should one do so, it still does not replace what the configuration holds.
func TestChatInstallationRead_TakesTheInstallationIdFromTheStateAndNeverFromAnAnswer(t *testing.T) {
	answers := map[string]string{
		"an answer without the id": chatIntegrationAnswer("Teams", `"teamsSettings":{"channelIds":["19:general"]},`),
		"an answer with an id": chatIntegrationAnswer("Teams",
			`"teamsSettings":{"installationId":"`+exampleOtherInstallationId+`","channelIds":["19:general"]},"googleChatSettings":{"installationId":"`+exampleOtherInstallationId+`"},`),
	}

	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			var response outboundIntegrationResponse
			if err := json.Unmarshal([]byte(answer), &response); err != nil {
				t.Fatal(err)
			}
			if again := requestJSON(t, response); strings.Contains(again, exampleOtherInstallationId) {
				t.Error("expected the answer to be read without an installation id")
			}

			managed := &OutboundIntegrationModel{
				DisplayName:        types.StringValue("Chat"),
				TeamsSettings:      &TeamsSettings{InstallationId: types.StringValue(exampleInstallationId)},
				GoogleChatSettings: &GoogleChatSettings{InstallationId: types.StringValue(exampleInstallationId)},
			}
			mapOutboundIntegrationResponseToState(context.Background(), &response, managed)
			if got := managed.TeamsSettings.InstallationId.ValueString(); got != exampleInstallationId {
				t.Errorf("Microsoft Teams: expected the installation id of the state, got %s", got)
			}
			if got := listValues(t, managed.TeamsSettings.ChannelIds); got != "19:general" {
				t.Errorf("Microsoft Teams: expected the returned channels, got %s", got)
			}
			if got := managed.GoogleChatSettings.InstallationId.ValueString(); got != exampleInstallationId {
				t.Errorf("Google Chat: expected the installation id of the state, got %s", got)
			}

			withoutBlocks := &OutboundIntegrationModel{DisplayName: types.StringValue("Chat")}
			mapOutboundIntegrationResponseToState(context.Background(), &response, withoutBlocks)
			if withoutBlocks.TeamsSettings != nil || withoutBlocks.GoogleChatSettings != nil {
				t.Error("expected no settings in the state of a configuration without the blocks")
			}

			imported := &OutboundIntegrationModel{Id: types.StringValue("0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31")}
			mapOutboundIntegrationResponseToState(context.Background(), &response, imported)
			if imported.TeamsSettings == nil || !imported.TeamsSettings.InstallationId.IsNull() {
				t.Error("expected the Microsoft Teams settings of an import without an installation id")
			}
			if imported.GoogleChatSettings != nil {
				t.Error("expected no Google Chat settings after an import, because All Quiet returns none")
			}
		})
	}
}

func TestChatInstallationId_ReplacesTheIntegrationOnlyWhenTheStateHoldsAnotherId(t *testing.T) {
	cases := map[string]struct {
		state   types.String
		plan    types.String
		replace bool
	}{
		"another id than the state":                    {types.StringValue(exampleInstallationId), types.StringValue(exampleOtherInstallationId), true},
		"no id in the state, as after an import":       {types.StringNull(), types.StringValue(exampleInstallationId), false},
		"the id is taken out of the configuration":     {types.StringValue(exampleInstallationId), types.StringNull(), false},
		"an id that is known only after the apply":     {types.StringValue(exampleInstallationId), types.StringUnknown(), false},
		"the same id in upper case":                    {types.StringValue(exampleInstallationId), types.StringValue(strings.ToUpper(exampleInstallationId)), false},
		"neither the state nor the configuration name": {types.StringNull(), types.StringNull(), false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := installationIdRequiresReplace(tc.state, tc.plan); got != tc.replace {
				t.Errorf("expected replace %t, got %t", tc.replace, got)
			}
		})
	}
}

func TestChatInstallationId_IsSensitiveAndReplacesInBothBlocks(t *testing.T) {
	var schema resource.SchemaResponse
	NewOutboundIntegration().Schema(context.Background(), resource.SchemaRequest{}, &schema)

	for _, block := range []string{"teams_settings", "google_chat_settings"} {
		settings, isBlock := schema.Schema.Attributes[block].(resourceschema.SingleNestedAttribute)
		if !isBlock {
			t.Fatalf("expected the block %s", block)
		}
		installationId, isString := settings.Attributes["installation_id"].(resourceschema.StringAttribute)
		if !isString {
			t.Fatalf("expected %s.installation_id", block)
		}
		if !installationId.Sensitive || !installationId.Optional || installationId.Computed {
			t.Errorf("expected %s.installation_id to be sensitive, optional and not computed", block)
		}
		if len(installationId.PlanModifiers) != 1 {
			t.Fatalf("expected one plan modifier on %s.installation_id", block)
		}
		if _, replaces := installationId.PlanModifiers[0].(planmodifier.String); !replaces {
			t.Errorf("expected a plan modifier for a string on %s.installation_id", block)
		}
	}
}

func TestChatInstallationId_IsRequiredToCreateAnIntegrationOfItsType(t *testing.T) {
	supplied := types.StringValue(exampleInstallationId)
	cases := map[string]struct {
		integrationType types.String
		teams           types.String
		googleChat      types.String
		attribute       string
		tool            string
	}{
		"Microsoft Teams without an id":       {types.StringValue("Teams"), types.StringNull(), types.StringNull(), "teams_settings.installation_id", "a team in Microsoft Teams"},
		"Microsoft Teams with the other id":   {types.StringValue("Teams"), types.StringNull(), supplied, "teams_settings.installation_id", "a team in Microsoft Teams"},
		"Microsoft Teams with its id":         {types.StringValue("Teams"), supplied, types.StringNull(), "", ""},
		"Microsoft Teams with an unknown id":  {types.StringValue("Teams"), types.StringUnknown(), types.StringNull(), "", ""},
		"Google Chat without an id":           {types.StringValue("GoogleChat"), types.StringNull(), types.StringNull(), "google_chat_settings.installation_id", "a Google Chat space"},
		"Google Chat with its id":             {types.StringValue("GoogleChat"), types.StringNull(), supplied, "", ""},
		"a type that needs no installation":   {types.StringValue("Slack"), types.StringNull(), types.StringNull(), "", ""},
		"a type that is known after an apply": {types.StringUnknown(), types.StringNull(), types.StringNull(), "", ""},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			attribute, message := installationIdMissingToCreate(tc.integrationType, tc.teams, tc.googleChat)
			if tc.attribute == "" {
				if message != "" {
					t.Fatalf("expected no refusal, got %s", message)
				}
				return
			}
			if attribute.String() != tc.attribute {
				t.Errorf("expected the refusal at %s, got %s", tc.attribute, attribute)
			}
			for _, wanted := range []string{"Add the All Quiet app to " + tc.tool, tc.attribute, "welcome message", "import"} {
				if !strings.Contains(message, wanted) {
					t.Errorf("expected the refusal to hold %q, got %s", wanted, message)
				}
			}
		})
	}
}

func chatInstallationIdAttribute(t *testing.T, block string) resourceschema.StringAttribute {
	t.Helper()
	var schema resource.SchemaResponse
	NewOutboundIntegration().Schema(context.Background(), resource.SchemaRequest{}, &schema)
	settings, isBlock := schema.Schema.Attributes[block].(resourceschema.SingleNestedAttribute)
	if !isBlock {
		t.Fatalf("expected the block %s", block)
	}
	installationId, isString := settings.Attributes["installation_id"].(resourceschema.StringAttribute)
	if !isString {
		t.Fatalf("expected %s.installation_id", block)
	}
	return installationId
}

// Whoever knows an installation id can connect that chat to a team, and a plan is often printed where others read it.
func TestChatInstallationId_ARefusedValueAppearsNowhereInTheDiagnostics(t *testing.T) {
	refused := map[string]string{
		"the whole link of the welcome message": "https://example.com/install?installationId=" + exampleInstallationId,
		"an id with a line break at its end":    exampleInstallationId + "\n",
		"an id with spaces around it":           " " + exampleInstallationId + " ",
		"an id without its hyphens":             strings.ReplaceAll(exampleInstallationId, "-", ""),
		"an id in braces":                       "{" + exampleInstallationId + "}",
	}

	for _, block := range []string{"teams_settings", "google_chat_settings"} {
		installationId := chatInstallationIdAttribute(t, block)
		for name, value := range refused {
			t.Run(block+": "+name, func(t *testing.T) {
				var response validator.StringResponse
				for _, check := range installationId.Validators {
					check.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, &response)
				}

				if !response.Diagnostics.HasError() {
					t.Fatal("expected the value to be refused")
				}
				for _, diagnostic := range response.Diagnostics {
					shown := diagnostic.Summary() + "\n" + diagnostic.Detail()
					for _, secret := range []string{value, strings.TrimSpace(value), exampleInstallationId, strings.ReplaceAll(exampleInstallationId, "-", "")} {
						if strings.Contains(shown, secret) {
							t.Error("the diagnostic holds the refused value")
						}
					}
					for _, wanted := range []string{"8-4-4-4-12", "welcome message"} {
						if !strings.Contains(shown, wanted) {
							t.Errorf("expected the diagnostic to hold %q", wanted)
						}
					}
				}
			})
		}

		var accepted validator.StringResponse
		for _, check := range installationId.Validators {
			check.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(strings.ToUpper(exampleInstallationId))}, &accepted)
			check.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringUnknown()}, &accepted)
			check.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringNull()}, &accepted)
		}
		if accepted.Diagnostics.HasError() {
			t.Errorf("%s: expected an id, an unknown and no value to pass", block)
		}
	}
}

func planOfChatIntegration(t *testing.T, stored *OutboundIntegrationModel, planned *OutboundIntegrationModel) resource.ModifyPlanResponse {
	t.Helper()
	ctx := context.Background()
	managed := NewOutboundIntegration()
	var schema resource.SchemaResponse
	managed.Schema(ctx, resource.SchemaRequest{}, &schema)

	state := tfsdk.State{Schema: schema.Schema}
	plan := tfsdk.Plan{Schema: schema.Schema}
	if stored == nil {
		state.Raw = tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)
	} else if diagnostics := state.Set(ctx, stored); diagnostics.HasError() {
		t.Fatalf("the state does not fit the schema: %v", diagnostics)
	}
	if planned == nil {
		plan.Raw = tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)
	} else if diagnostics := plan.Set(ctx, planned); diagnostics.HasError() {
		t.Fatalf("the plan does not fit the schema: %v", diagnostics)
	}

	planner, modifiesPlans := managed.(resource.ResourceWithModifyPlan)
	if !modifiesPlans {
		t.Fatal("expected the resource to modify plans")
	}
	response := resource.ModifyPlanResponse{Plan: plan}
	planner.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: plan, Config: tfsdk.Config{Schema: schema.Schema, Raw: plan.Raw}}, &response)
	return response
}

func chatIntegrationModel(integrationType string, teamsInstallationId types.String, googleChatInstallationId types.String) *OutboundIntegrationModel {
	model := &OutboundIntegrationModel{
		Id:          types.StringValue("0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31"),
		DisplayName: types.StringValue("Chat"),
		TeamId:      types.StringValue("7a2c9e4b-6d1f-4b3a-9c58-1f0e3d5b7a92"),
		Type:        types.StringValue(integrationType),
	}
	if integrationType == "Teams" {
		model.TeamsSettings = &TeamsSettings{InstallationId: teamsInstallationId, ChannelIds: types.ListNull(types.StringType)}
	} else {
		model.GoogleChatSettings = &GoogleChatSettings{InstallationId: googleChatInstallationId}
	}
	return model
}

// All Quiet ends an installation together with its last integration, and refuses its id from then on.
func TestChatInstallationPlan_AReplacementWarnsThatTheStoredInstallationMayEnd(t *testing.T) {
	stored, other := types.StringValue(exampleInstallationId), types.StringValue(exampleOtherInstallationId)
	cases := map[string]struct {
		integrationType string
		attribute       string
		stored          types.String
		planned         types.String
		warns           bool
		comesBack       string
	}{
		"Microsoft Teams with another id":                 {"Teams", "teams_settings.installation_id", stored, other, true, "both give a new installation id"},
		"Google Chat with another id":                     {"GoogleChat", "google_chat_settings.installation_id", stored, other, true, "works again with the same id"},
		"Microsoft Teams with its id":                     {"Teams", "", stored, stored, false, ""},
		"Microsoft Teams without an id in the state":      {"Teams", "", types.StringNull(), other, false, ""},
		"Google Chat whose id leaves the configuration":   {"GoogleChat", "", stored, types.StringNull(), false, ""},
		"Microsoft Teams with its id in another spelling": {"Teams", "", stored, types.StringValue(strings.ToUpper(exampleInstallationId)), false, ""},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			response := planOfChatIntegration(t,
				chatIntegrationModel(tc.integrationType, tc.stored, tc.stored),
				chatIntegrationModel(tc.integrationType, tc.planned, tc.planned))

			if response.Diagnostics.HasError() {
				t.Fatalf("expected no error, got %v", response.Diagnostics)
			}
			var warnings []string
			for _, diagnostic := range response.Diagnostics.Warnings() {
				if strings.Contains(diagnostic.Summary(), "installation") {
					warnings = append(warnings, diagnostic.Summary()+"\n"+diagnostic.Detail())
					if _, pointsAtTheConfiguration := diagnostic.(diag.DiagnosticWithPath); pointsAtTheConfiguration {
						t.Error("the warning has an attribute path, so Terraform may print the line of the configuration that holds the id")
					}
				}
			}
			if !tc.warns {
				if len(warnings) != 0 {
					t.Fatalf("expected no warning about the installation, got %v", warnings)
				}
				return
			}
			if len(warnings) != 1 {
				t.Fatalf("expected one warning about the installation, got %d", len(warnings))
			}
			for _, wanted := range []string{tc.attribute, "ends an installation", "last integration", "refuses", "`connect`", tc.comesBack, "create_before_destroy"} {
				if !strings.Contains(warnings[0], wanted) {
					t.Errorf("expected the warning to hold %q, got %s", wanted, warnings[0])
				}
			}
			if strings.Contains(warnings[0], exampleInstallationId) || strings.Contains(warnings[0], exampleOtherInstallationId) {
				t.Error("the warning holds an installation id")
			}
		})
	}
}

// Terraform plans again during the apply, when the id is known, and reports a provider that then changes the planned
// update into a replacement as a bug of the provider. The plan cannot tell the two ids apart before, so it refuses.
func TestChatInstallationPlan_AnIdKnownOnlyAfterTheApplyIsRefusedWhenTheStateHoldsOne(t *testing.T) {
	stored, unknown := types.StringValue(exampleInstallationId), types.StringUnknown()
	cases := map[string]struct {
		integrationType string
		attribute       string
		stored          *types.String
		refused         bool
	}{
		"Microsoft Teams with an id in the state":    {"Teams", "teams_settings.installation_id", &stored, true},
		"Google Chat with an id in the state":        {"GoogleChat", "google_chat_settings.installation_id", &stored, true},
		"Microsoft Teams without an id in the state": {"Teams", "", &types.String{}, false},
		"Google Chat without an id in the state":     {"GoogleChat", "", &types.String{}, false},
		"Microsoft Teams that is created":            {"Teams", "", nil, false},
		"Google Chat that is created":                {"GoogleChat", "", nil, false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var state *OutboundIntegrationModel
			if tc.stored != nil {
				state = chatIntegrationModel(tc.integrationType, *tc.stored, *tc.stored)
			}
			response := planOfChatIntegration(t, state, chatIntegrationModel(tc.integrationType, unknown, unknown))

			errors := response.Diagnostics.Errors()
			if !tc.refused {
				if len(errors) != 0 {
					t.Fatalf("expected no error, got %v", errors)
				}
				return
			}
			if len(errors) != 1 {
				t.Fatalf("expected one error, got %v", errors)
			}
			if _, pointsAtTheConfiguration := errors[0].(diag.DiagnosticWithPath); pointsAtTheConfiguration {
				t.Error("the error has an attribute path, so Terraform may print the line of the configuration")
			}
			shown := errors[0].Summary() + "\n" + errors[0].Detail()
			for _, wanted := range []string{"The installation id is not known yet", tc.attribute + " is known only after the apply", "-target", "sensitive variable", "terraform destroy -refresh=false"} {
				if !strings.Contains(shown, wanted) {
					t.Errorf("expected the error to hold %q, got %s", wanted, shown)
				}
			}
			if strings.Contains(shown, exampleInstallationId) {
				t.Error("the error holds an installation id")
			}
		})
	}
}

// The plan that destroys an integration, or removes one that left the configuration, holds no values. It is never
// refused and gets no warning, whatever installation id the state holds.
func TestChatInstallationPlan_ADestroyIsNeitherRefusedNorWarnedAbout(t *testing.T) {
	stored := types.StringValue(exampleInstallationId)
	for _, integrationType := range []string{"Teams", "GoogleChat"} {
		t.Run(integrationType, func(t *testing.T) {
			response := planOfChatIntegration(t, chatIntegrationModel(integrationType, stored, stored), nil)

			if len(response.Diagnostics) != 0 {
				t.Fatalf("expected no diagnostics, got %v", response.Diagnostics)
			}
		})
	}
}
