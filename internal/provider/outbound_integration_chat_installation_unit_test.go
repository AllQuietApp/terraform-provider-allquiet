package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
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
		"an id that is known only after the apply":     {types.StringValue(exampleInstallationId), types.StringUnknown(), true},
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
