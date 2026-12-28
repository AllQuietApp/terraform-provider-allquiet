package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const chatLookupIntegration = "7b0e6a52-3f1d-4c8e-9a47-5d2c1e8f6b90"

// readChatLookup runs the read of a lookup data source against a server that answers every request with answer.
func readChatLookup[M any](t *testing.T, create func() datasource.DataSource, data *M, status int, answer func(r *http.Request) string) ([]string, error) {
	t.Helper()
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = append(requested, r.URL.RequestURI())
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer(r)))
	}))
	defer server.Close()

	source, ok := create().(*lookupDataSource[M])
	if !ok {
		t.Fatalf("the data source does not read into %T", data)
	}
	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")
	return requested, source.read(context.Background(), client, data)
}

func always(answer string) func(*http.Request) string {
	return func(*http.Request) string { return answer }
}

func TestSlackChannelsDataSource_ReadsTheChannels(t *testing.T) {
	data := SlackChannelsModel{OutboundIntegrationId: types.StringValue(chatLookupIntegration)}

	requested, err := readChatLookup(t, NewOutboundIntegrationSlackChannelsDataSource, &data, http.StatusOK, always(
		`{"channels":[{"id":"C1","name":"alerts","isPrivate":false,"isAnonymized":false,"workspaceId":"T1"},{"id":"C2","name":"Private channel","isPrivate":true,"isAnonymized":true}]}`))

	if err != nil {
		t.Fatal(err)
	}
	if len(requested) != 1 || requested[0] != "/outbound-integration/"+chatLookupIntegration+"/slack/channels" {
		t.Fatalf("unexpected requests %v", requested)
	}
	if data.OutboundIntegrationId.ValueString() != chatLookupIntegration {
		t.Error("expected the id of the configuration to stay")
	}
	if len(data.Channels) != 2 || data.Channels[0].Id != "C1" || data.Channels[0].Name != "alerts" || *data.Channels[0].WorkspaceId != "T1" {
		t.Fatalf("unexpected channels %+v", data.Channels)
	}
	if !data.Channels[1].IsPrivate || !data.Channels[1].IsAnonymized || data.Channels[1].WorkspaceId != nil {
		t.Errorf("unexpected private channel %+v", data.Channels[1])
	}
}

func TestDiscordChannelsDataSource_ReadsTheServersWithTheirChannels(t *testing.T) {
	data := DiscordChannelsModel{OutboundIntegrationId: types.StringValue(chatLookupIntegration)}

	requested, err := readChatLookup(t, NewOutboundIntegrationDiscordChannelsDataSource, &data, http.StatusOK, always(
		`{"servers":[{"id":"S1","name":"Operations","channels":[{"id":"111","name":"alerts"}]},{"id":"S2","name":"Empty"}]}`))

	if err != nil {
		t.Fatal(err)
	}
	if len(requested) != 1 || requested[0] != "/outbound-integration/"+chatLookupIntegration+"/discord/channels" {
		t.Fatalf("unexpected requests %v", requested)
	}
	if len(data.Servers) != 2 || data.Servers[0].Name != "Operations" || data.Servers[0].Channels[0].Id != "111" {
		t.Fatalf("unexpected servers %+v", data.Servers)
	}
	if data.Servers[1].Channels == nil || len(data.Servers[1].Channels) != 0 {
		t.Error("expected an empty list of channels for a server without one")
	}
}

func TestMattermostTeamsDataSource_ReadsEveryPage(t *testing.T) {
	data := MattermostTeamsModel{OutboundIntegrationId: types.StringValue(chatLookupIntegration), Search: types.StringValue("ops team")}

	requested, err := readChatLookup(t, NewOutboundIntegrationMattermostTeamsDataSource, &data, http.StatusOK, func(r *http.Request) string {
		if r.URL.Query().Get("page") == "0" {
			return `{"teams":[{"id":"t1","name":"Ops","isUnavailable":false}],"hasMore":true}`
		}
		return `{"teams":[{"id":"t2","name":"Ops EU","isUnavailable":true}],"hasMore":false}`
	})

	if err != nil {
		t.Fatal(err)
	}
	wanted := []string{
		"/outbound-integration/" + chatLookupIntegration + "/mattermost/teams?search=ops+team&page=0&limit=200",
		"/outbound-integration/" + chatLookupIntegration + "/mattermost/teams?search=ops+team&page=1&limit=200",
	}
	if strings.Join(requested, " ") != strings.Join(wanted, " ") {
		t.Fatalf("unexpected requests %v", requested)
	}
	if len(data.Teams) != 2 || data.Teams[0].Id != "t1" || !data.Teams[1].IsUnavailable {
		t.Fatalf("unexpected teams %+v", data.Teams)
	}
}

func TestMattermostChannelsDataSource_AsksForTheTeam(t *testing.T) {
	data := MattermostChannelsModel{OutboundIntegrationId: types.StringValue(chatLookupIntegration), TeamId: types.StringValue("t1")}

	requested, err := readChatLookup(t, NewOutboundIntegrationMattermostChannelsDataSource, &data, http.StatusOK, always(
		`{"channels":[{"id":"c1","name":"alerts","isArchived":false,"isUnavailable":false},{"id":"c2","name":"old","isArchived":true,"isUnavailable":false}],"hasMore":false}`))

	if err != nil {
		t.Fatal(err)
	}
	if len(requested) != 1 || requested[0] != "/outbound-integration/"+chatLookupIntegration+"/mattermost/channels?teamId=t1&page=0&limit=200" {
		t.Fatalf("unexpected requests %v", requested)
	}
	if len(data.Channels) != 2 || data.Channels[0].Name != "alerts" || !data.Channels[1].IsArchived {
		t.Fatalf("unexpected channels %+v", data.Channels)
	}
}

func TestMattermostChannelsDataSource_ATeamWithoutChannelsIsAnEmptyList(t *testing.T) {
	data := MattermostChannelsModel{OutboundIntegrationId: types.StringValue(chatLookupIntegration), TeamId: types.StringValue("t1")}

	_, err := readChatLookup(t, NewOutboundIntegrationMattermostChannelsDataSource, &data, http.StatusOK, always(`{"channels":[],"hasMore":false}`))

	if err != nil {
		t.Fatal(err)
	}
	if data.Channels == nil || len(data.Channels) != 0 {
		t.Errorf("expected an empty list, got %+v", data.Channels)
	}
}

func TestMattermostLookupDataSources_ReadOnAfterAnEmptyPageWhileThereIsMore(t *testing.T) {
	pages := func(itemsName string) func(r *http.Request) string {
		return func(r *http.Request) string {
			switch r.URL.Query().Get("page") {
			case "0":
				return `{"` + itemsName + `":[{"id":"first","name":"First"}],"hasMore":true}`
			case "1":
				return `{"` + itemsName + `":[],"hasMore":true}`
			default:
				return `{"` + itemsName + `":[{"id":"last","name":"Last"}],"hasMore":false}`
			}
		}
	}

	channels := MattermostChannelsModel{OutboundIntegrationId: types.StringValue(chatLookupIntegration), TeamId: types.StringValue("t1")}
	requested, err := readChatLookup(t, NewOutboundIntegrationMattermostChannelsDataSource, &channels, http.StatusOK, pages("channels"))
	if err != nil {
		t.Fatal(err)
	}
	if len(requested) != 3 {
		t.Errorf("expected three pages to be read, got %v", requested)
	}
	if len(channels.Channels) != 2 || channels.Channels[0].Id != "first" || channels.Channels[1].Id != "last" {
		t.Errorf("unexpected channels %+v", channels.Channels)
	}

	teams := MattermostTeamsModel{OutboundIntegrationId: types.StringValue(chatLookupIntegration)}
	requested, err = readChatLookup(t, NewOutboundIntegrationMattermostTeamsDataSource, &teams, http.StatusOK, pages("teams"))
	if err != nil {
		t.Fatal(err)
	}
	if len(requested) != 3 {
		t.Errorf("expected three pages to be read, got %v", requested)
	}
	if len(teams.Teams) != 2 || teams.Teams[1].Id != "last" {
		t.Errorf("unexpected teams %+v", teams.Teams)
	}
}

func TestChatLookupDataSources_ARefusalThatIsAnsweredWithSuccessIsAnError(t *testing.T) {
	refused := always(`{"succeeded":false,"errors":[{"description":"The lookup was refused for a reason."}]}`)
	id := types.StringValue(chatLookupIntegration)

	errs := map[string]error{}
	_, errs["slack channels"] = readChatLookup(t, NewOutboundIntegrationSlackChannelsDataSource, &SlackChannelsModel{OutboundIntegrationId: id}, http.StatusOK, refused)
	_, errs["discord channels"] = readChatLookup(t, NewOutboundIntegrationDiscordChannelsDataSource, &DiscordChannelsModel{OutboundIntegrationId: id}, http.StatusOK, refused)
	_, errs["mattermost teams"] = readChatLookup(t, NewOutboundIntegrationMattermostTeamsDataSource, &MattermostTeamsModel{OutboundIntegrationId: id}, http.StatusOK, refused)
	_, errs["mattermost channels"] = readChatLookup(t, NewOutboundIntegrationMattermostChannelsDataSource, &MattermostChannelsModel{OutboundIntegrationId: id, TeamId: types.StringValue("t1")}, http.StatusOK, refused)
	_, errs["confluence sites"] = readChatLookup(t, NewOutboundIntegrationConfluenceSitesDataSource, &ConfluenceSitesModel{OutboundIntegrationId: id}, http.StatusOK, refused)

	for name, err := range errs {
		if err == nil || !strings.Contains(err.Error(), "The lookup was refused for a reason.") {
			t.Errorf("%s: expected the reason of the API, got %v", name, err)
		}
	}
}

func TestTeamsInstallationDataSource_ReadsTheTeamItsChannelsAndThePermissions(t *testing.T) {
	data := TeamsInstallationModel{OutboundIntegrationId: types.StringValue(chatLookupIntegration)}

	requested, err := readChatLookup(t, NewOutboundIntegrationTeamsInstallationDataSource, &data, http.StatusOK, always(
		`{"team":{"id":"19:team","name":"Operations"},"channels":[{"id":"19:general","name":"General"}],"canArchiveChannels":true,"canTagOnCallMembers":false}`))

	if err != nil {
		t.Fatal(err)
	}
	if len(requested) != 1 || requested[0] != "/outbound-integration/"+chatLookupIntegration+"/teams/installation" {
		t.Fatalf("unexpected requests %v", requested)
	}
	if data.TeamId.ValueString() != "19:team" || data.TeamName.ValueString() != "Operations" || len(data.Channels) != 1 || data.Channels[0].Id != "19:general" {
		t.Fatalf("unexpected installation %+v", data)
	}
	if !data.CanArchiveChannels.ValueBool() || data.CanTagOnCallMembers.IsNull() || data.CanTagOnCallMembers.ValueBool() {
		t.Error("expected the returned permissions")
	}
	if !data.CanNotifyOnCallMembers.IsNull() {
		t.Error("expected no value for a permission All Quiet could not determine")
	}
}

func TestChatLookupDataSources_ShowTheReasonOfARefusedLookup(t *testing.T) {
	refused := always(`{"succeeded":false,"errors":[{"description":"The lookup was refused for a reason."}]}`)
	id := types.StringValue(chatLookupIntegration)

	errs := map[string]error{}
	_, errs["slack channels"] = readChatLookup(t, NewOutboundIntegrationSlackChannelsDataSource, &SlackChannelsModel{OutboundIntegrationId: id}, http.StatusBadRequest, refused)
	_, errs["discord channels"] = readChatLookup(t, NewOutboundIntegrationDiscordChannelsDataSource, &DiscordChannelsModel{OutboundIntegrationId: id}, http.StatusBadRequest, refused)
	_, errs["mattermost teams"] = readChatLookup(t, NewOutboundIntegrationMattermostTeamsDataSource, &MattermostTeamsModel{OutboundIntegrationId: id}, http.StatusBadRequest, refused)
	_, errs["mattermost channels"] = readChatLookup(t, NewOutboundIntegrationMattermostChannelsDataSource, &MattermostChannelsModel{OutboundIntegrationId: id, TeamId: types.StringValue("t1")}, http.StatusBadRequest, refused)
	_, errs["teams installation"] = readChatLookup(t, NewOutboundIntegrationTeamsInstallationDataSource, &TeamsInstallationModel{OutboundIntegrationId: id}, http.StatusBadRequest, refused)

	for name, err := range errs {
		if err == nil || !strings.Contains(err.Error(), "The lookup was refused for a reason.") {
			t.Errorf("%s: expected the reason of the API, got %v", name, err)
		}
	}
}

func testAccChatLookupConfig(integrationType string, dataSource string, arguments string) string {
	return testAccOutboundIntegrationSettingsConfig("test", integrationType, "", "") + `
data "allquiet_outbound_integration_` + dataSource + `" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
` + arguments + `}
`
}

func TestAccChatLookupDataSources_AnIntegrationThatIsNotConnectedIsRefusedWithTheReason(t *testing.T) {
	cases := map[string]struct {
		integrationType string
		dataSource      string
		arguments       string
		reason          string
	}{
		"slack channels":      {"Slack", "slack_channels", "", `No\s+Slack\s+Access\s+Token`},
		"discord channels":    {"Discord", "discord_channels", "", `No\s+Access\s+Token\s+found`},
		"mattermost teams":    {"Mattermost", "mattermost_teams", "", `Mattermost\s+server\s+URL\s+is\s+required`},
		"mattermost channels": {"Mattermost", "mattermost_channels", "  team_id = \"team-1\"\n", `Mattermost\s+server\s+URL\s+is\s+required`},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			testAccSteps(t, resource.TestStep{
				Config:      testAccChatLookupConfig(tc.integrationType, tc.dataSource, tc.arguments),
				ExpectError: regexp.MustCompile(`(?s)` + tc.reason),
			})
		})
	}
}

// A Microsoft Teams integration is created only by installing the app in Microsoft Teams, so the lookup is tried
// on an integration of another type.
func TestAccChatLookupDataSources_TheTeamsInstallationOfAnotherTypeIsRefused(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config:      testAccChatLookupConfig("Webhook", "teams_installation", ""),
		ExpectError: regexp.MustCompile(`(?s)not\s+of\s+type\s+Teams`),
	})
}

func TestAccChatLookupDataSources_ASearchForMattermostChannelsNeedsThreeCharacters(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config:      testAccChatLookupConfig("Mattermost", "mattermost_channels", "  team_id = \"team-1\"\n  search  = \"ab\"\n"),
		ExpectError: regexp.MustCompile(`(?s)search.*at\s+least\s+3`),
	})
}
