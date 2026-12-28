package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func stringList(values ...string) types.List {
	elements := make([]attr.Value, len(values))
	for i, value := range values {
		elements[i] = types.StringValue(value)
	}
	return types.ListValueMust(types.StringType, elements)
}

func listValues(t *testing.T, list types.List) string {
	t.Helper()
	values := ListToStringArray(list)
	if values == nil {
		return "null"
	}
	return strings.Join(*values, ",")
}

func assertRequest(t *testing.T, body string, wanted []string, notWanted []string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(body, want) {
			t.Errorf("request does not contain %s: %s", want, body)
		}
	}
	for _, notWant := range notWanted {
		if strings.Contains(body, notWant) {
			t.Errorf("request contains %s: %s", notWant, body)
		}
	}
}

func TestDiscordSettingsRequest_SendsTheChannelsOnlyWhenConfigured(t *testing.T) {
	cases := map[string]struct {
		settings  *DiscordSettings
		wanted    []string
		notWanted []string
	}{
		"channels of the configuration":       {&DiscordSettings{SelectedChannelIds: stringList("111", "222")}, []string{`"discordSettings":{"selectedChannelIds":["111","222"]}`}, nil},
		"an empty list clears the selection":  {&DiscordSettings{SelectedChannelIds: stringList()}, []string{`"discordSettings":{"selectedChannelIds":[]}`}, nil},
		"left out when not configured":        {&DiscordSettings{SelectedChannelIds: types.ListUnknown(types.StringType)}, []string{`"discordSettings":{}`}, nil},
		"no settings when the block is gone":  {nil, []string{`"displayName"`}, []string{"discordSettings"}},
		"left out when null after an upgrade": {&DiscordSettings{SelectedChannelIds: types.ListNull(types.StringType)}, []string{`"discordSettings":{}`}, nil},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{DiscordSettings: tc.settings}))
			assertRequest(t, body, tc.wanted, tc.notWanted)
		})
	}
}

func TestTeamsSettingsRequest_SendsOnlyWhatTheConfigurationSets(t *testing.T) {
	notConfigured := &TeamsSettings{
		ChannelIds:                    types.ListUnknown(types.StringType),
		IsTeamsMessagePayloadReadOnly: types.BoolUnknown(),
		TagOnCallMembers:              types.BoolUnknown(),
	}
	configured := &TeamsSettings{
		ChannelIds:                    stringList("19:general"),
		IsTeamsMessagePayloadReadOnly: types.BoolValue(false),
		TagOnCallMembers:              types.BoolValue(true),
		DedicatedChannel: &DedicatedChannelSettings{
			IsEnabled:             types.BoolValue(true),
			Severities:            types.ListUnknown(types.StringType),
			ChannelNamePrefix:     types.StringUnknown(),
			IsPrivate:             types.BoolUnknown(),
			InviteOnCallMembers:   types.BoolValue(false),
			ArchiveOnResolve:      types.BoolUnknown(),
			ArchiveDelayInSeconds: types.Int64Unknown(),
		},
	}

	empty := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{TeamsSettings: notConfigured}))
	assertRequest(t, empty, []string{`"teamsSettings":{}`}, nil)

	full := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{TeamsSettings: configured}))
	assertRequest(t, full, []string{
		`"channelIds":["19:general"]`,
		`"isTeamsMessagePayloadReadOnly":false`,
		`"tagOnCallMembers":true`,
		`"dedicatedChannel":{"isEnabled":true,"severities":null,"channelNamePrefix":null,"isPrivate":null,"inviteOnCallMembers":false,"archiveOnResolve":null,"archiveDelayInSeconds":null}`,
	}, nil)

	without := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{}))
	assertRequest(t, without, nil, []string{"teamsSettings"})
}

func TestMattermostSettingsRequest_LeavesOutDedicatedChannelsThatAreNotConfigured(t *testing.T) {
	withoutDedicatedChannel := &MattermostSettings{SendIncidentsToMattermost: types.BoolValue(true), CreateIncidentsFromMattermost: types.BoolValue(false)}
	withDedicatedChannel := &MattermostSettings{
		SendIncidentsToMattermost:     types.BoolValue(true),
		CreateIncidentsFromMattermost: types.BoolValue(false),
		DedicatedChannel: &DedicatedChannelSettings{
			IsEnabled:             types.BoolValue(true),
			Severities:            stringList("Critical", "Warning"),
			ChannelNamePrefix:     types.StringValue("major"),
			IsPrivate:             types.BoolValue(false),
			InviteOnCallMembers:   types.BoolUnknown(),
			ArchiveOnResolve:      types.BoolValue(true),
			ArchiveDelayInSeconds: types.Int64Value(600),
		},
	}

	kept := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{MattermostSettings: withoutDedicatedChannel}))
	assertRequest(t, kept, []string{`"mattermostSettings"`}, []string{"dedicatedChannel"})

	sent := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{MattermostSettings: withDedicatedChannel}))
	assertRequest(t, sent, []string{
		`"dedicatedChannel":{"isEnabled":true,"severities":["Critical","Warning"],"channelNamePrefix":"major","isPrivate":false,"inviteOnCallMembers":null,"archiveOnResolve":true,"archiveDelayInSeconds":600}`,
	}, nil)
}

func TestSlackSettingsRequest_LeavesOutDedicatedChannelAttributesThatAreNotConfigured(t *testing.T) {
	onlyEnabled := &SlackSettings{DedicatedChannel: &DedicatedChannelSettings{
		IsEnabled:             types.BoolValue(true),
		Severities:            types.ListUnknown(types.StringType),
		ChannelNamePrefix:     types.StringUnknown(),
		IsPrivate:             types.BoolUnknown(),
		InviteOnCallMembers:   types.BoolUnknown(),
		ArchiveOnResolve:      types.BoolUnknown(),
		ArchiveDelayInSeconds: types.Int64Unknown(),
	}}
	configured := &SlackSettings{DedicatedChannel: &DedicatedChannelSettings{
		IsEnabled:             types.BoolValue(true),
		Severities:            stringList("Critical", "Warning"),
		ChannelNamePrefix:     types.StringValue("major"),
		IsPrivate:             types.BoolValue(false),
		InviteOnCallMembers:   types.BoolValue(false),
		ArchiveOnResolve:      types.BoolValue(true),
		ArchiveDelayInSeconds: types.Int64Value(0),
	}}

	leftOut := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{SlackSettings: onlyEnabled}))
	assertRequest(t, leftOut, []string{
		`"dedicatedChannel":{"isEnabled":true,"severities":null,"channelNamePrefix":null,"isPrivate":null,"inviteOnCallMembers":null,"archiveOnResolve":null,"archiveDelayInSeconds":null}`,
	}, nil)

	sent := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{SlackSettings: configured}))
	assertRequest(t, sent, []string{
		`"dedicatedChannel":{"isEnabled":true,"severities":["Critical","Warning"],"channelNamePrefix":"major","isPrivate":false,"inviteOnCallMembers":false,"archiveOnResolve":true,"archiveDelayInSeconds":0}`,
	}, nil)
}

const chatSettingsAnswer = `{
	"discordSettings":{"selectedChannelIds":["111"]},
	"teamsSettings":{"channelIds":["19:general"],"tagOnCallMembers":true,"dedicatedChannel":{"isEnabled":true,"severities":["Critical"],"channelNamePrefix":"inc","isPrivate":true,"inviteOnCallMembers":true,"archiveOnResolve":false}},
	"mattermostSettings":{"sendIncidentsToMattermost":true,"createIncidentsFromMattermost":false,"hasBotToken":false,"hasSlashCommandToken":false,"dedicatedChannel":{"isEnabled":true,"severities":["Warning"],"channelNamePrefix":"major","isPrivate":false,"inviteOnCallMembers":true,"archiveOnResolve":true,"archiveDelayInSeconds":0}}
}`

func TestChatSettingsRead_TheStateHoldsABlockOnlyWhileTheConfigurationDoes(t *testing.T) {
	unmanaged := readOutboundSettings(t, chatSettingsAnswer, &OutboundIntegrationModel{
		MattermostSettings: &MattermostSettings{SendIncidentsToMattermost: types.BoolValue(true)},
	})
	if unmanaged.DiscordSettings != nil || unmanaged.TeamsSettings != nil {
		t.Fatal("expected no Discord and Microsoft Teams settings in the state of a configuration without the blocks")
	}
	if unmanaged.MattermostSettings == nil || unmanaged.MattermostSettings.DedicatedChannel != nil {
		t.Fatal("expected Mattermost settings without the dedicated channels that the configuration does not hold")
	}

	managed := readOutboundSettings(t, chatSettingsAnswer, &OutboundIntegrationModel{
		DiscordSettings:    &DiscordSettings{SelectedChannelIds: types.ListUnknown(types.StringType)},
		TeamsSettings:      &TeamsSettings{ChannelIds: types.ListUnknown(types.StringType), TagOnCallMembers: types.BoolUnknown()},
		MattermostSettings: &MattermostSettings{DedicatedChannel: &DedicatedChannelSettings{IsEnabled: types.BoolValue(true)}},
	})
	if got := listValues(t, managed.DiscordSettings.SelectedChannelIds); got != "111" {
		t.Errorf("Discord channels: got %s", got)
	}
	if got := listValues(t, managed.TeamsSettings.ChannelIds); got != "19:general" {
		t.Errorf("Microsoft Teams channels: got %s", got)
	}
	if !managed.TeamsSettings.TagOnCallMembers.ValueBool() || !managed.TeamsSettings.IsTeamsMessagePayloadReadOnly.IsNull() {
		t.Error("expected the returned flags of Microsoft Teams, and none for the one All Quiet leaves out")
	}
	if managed.TeamsSettings.DedicatedChannel != nil {
		t.Error("expected no dedicated channels of Microsoft Teams, which the configuration does not hold")
	}
	dedicated := managed.MattermostSettings.DedicatedChannel
	if dedicated == nil || dedicated.ChannelNamePrefix.ValueString() != "major" || dedicated.ArchiveDelayInSeconds.ValueInt64() != 0 || dedicated.ArchiveDelayInSeconds.IsNull() {
		t.Fatal("expected the returned dedicated channels of Mattermost with the defaults All Quiet filled in")
	}
	if got := listValues(t, dedicated.Severities); got != "Warning" {
		t.Errorf("severities: got %s", got)
	}
}

func TestChatSettingsRead_AnImportShowsTheDedicatedChannelsOfMattermost(t *testing.T) {
	imported := readOutboundSettings(t, chatSettingsAnswer, &OutboundIntegrationModel{})

	if imported.MattermostSettings == nil || imported.MattermostSettings.DedicatedChannel == nil || !imported.MattermostSettings.DedicatedChannel.IsEnabled.ValueBool() {
		t.Fatal("expected the dedicated channels that All Quiet returns")
	}
}

func TestChatSettingsRead_ALeftOutListIsEmptyAndNotMissing(t *testing.T) {
	state := readOutboundSettings(t, `{"discordSettings":{},"teamsSettings":{}}`, &OutboundIntegrationModel{
		DiscordSettings: &DiscordSettings{SelectedChannelIds: types.ListUnknown(types.StringType)},
		TeamsSettings:   &TeamsSettings{ChannelIds: types.ListUnknown(types.StringType), DedicatedChannel: &DedicatedChannelSettings{}},
	})

	if state.DiscordSettings.SelectedChannelIds.IsNull() || len(state.DiscordSettings.SelectedChannelIds.Elements()) != 0 {
		t.Error("expected an empty list of Discord channels")
	}
	if state.TeamsSettings.ChannelIds.IsNull() || len(state.TeamsSettings.ChannelIds.Elements()) != 0 {
		t.Error("expected an empty list of Microsoft Teams channels")
	}
	if state.TeamsSettings.DedicatedChannel != nil {
		t.Error("expected no dedicated channels when All Quiet returns none")
	}
}

func TestChatSettingsDataSource_ShowsTheReturnedSettings(t *testing.T) {
	var response outboundIntegrationResponse
	if err := json.Unmarshal([]byte(chatSettingsAnswer), &response); err != nil {
		t.Fatal(err)
	}
	data := &OutboundIntegrationModel{}

	mapOutboundIntegrationResponseToDataSource(context.Background(), &response, data)

	if data.DiscordSettings == nil || listValues(t, data.DiscordSettings.SelectedChannelIds) != "111" {
		t.Error("expected the returned Discord channels")
	}
	if data.TeamsSettings == nil || data.TeamsSettings.DedicatedChannel == nil || data.TeamsSettings.DedicatedChannel.ChannelNamePrefix.ValueString() != "inc" {
		t.Error("expected the returned Microsoft Teams settings with their dedicated channels")
	}
	if data.MattermostSettings == nil || data.MattermostSettings.DedicatedChannel == nil || data.MattermostSettings.DedicatedChannel.ChannelNamePrefix.ValueString() != "major" {
		t.Error("expected the returned dedicated channels of Mattermost")
	}
}

func TestEnsureDiscordChannelsWereStored(t *testing.T) {
	stored := func(ids ...string) *outboundIntegrationResponse {
		return &outboundIntegrationResponse{DiscordSettings: &discordSettings{SelectedChannelIds: &ids}}
	}
	planned := func(list types.List) *OutboundIntegrationModel {
		return &OutboundIntegrationModel{DiscordSettings: &DiscordSettings{SelectedChannelIds: list}}
	}

	cases := map[string]struct {
		plan     *OutboundIntegrationModel
		response *outboundIntegrationResponse
		missing  string
	}{
		"every channel stored":         {planned(stringList("111", "222")), stored("111", "222"), ""},
		"a channel the bot cannot see": {planned(stringList("111", "222", "333")), stored("111"), "222, 333"},
		"nothing stored":               {planned(stringList("111")), &outboundIntegrationResponse{DiscordSettings: &discordSettings{}}, "111"},
		"channels not configured":      {planned(types.ListUnknown(types.StringType)), stored("111"), ""},
		"no block":                     {&OutboundIntegrationModel{}, stored("111"), ""},
		"not a Discord integration":    {planned(stringList("111")), &outboundIntegrationResponse{}, ""},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := ensureDiscordChannelsWereStored(tc.plan, tc.response)
			if tc.missing == "" {
				if err != nil {
					t.Fatalf("unexpected error: %s", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), ": "+tc.missing+".") {
				t.Fatalf("expected an error that names %s, got %v", tc.missing, err)
			}
		})
	}
}

func TestChatDedicatedChannelSchema_RefusesWhatAllQuietWouldRewrite(t *testing.T) {
	accepted := []string{"inc", "major-incident", "p1"}
	refused := []string{"Inc", "major incident", "-inc", "inc-", "a--b", ""}

	for _, prefix := range accepted {
		if !dedicatedChannelNamePrefix.MatchString(prefix) {
			t.Errorf("expected %q to be accepted", prefix)
		}
	}
	for _, prefix := range refused {
		if dedicatedChannelNamePrefix.MatchString(prefix) {
			t.Errorf("expected %q to be refused", prefix)
		}
	}
}
