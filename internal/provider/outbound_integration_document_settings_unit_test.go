// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDocumentSettingsRequest_ABlockIsSentWithAllItsFieldsAndLeftOutWithoutTheBlock(t *testing.T) {
	folder := &DriveFolderSettings{DriveFolderId: types.StringValue("folder-1")}

	cases := map[string]struct {
		plan    OutboundIntegrationModel
		want    string
		notWant string
	}{
		"confluence": {
			OutboundIntegrationModel{ConfluenceSettings: &ConfluenceSettings{CloudId: types.StringValue("cloud-1"), SpaceId: types.StringValue("space-1"), PageId: types.StringValue("page-1")}},
			`"confluenceSettings":{"cloudId":"cloud-1","spaceId":"space-1","pageId":"page-1"}`, "notionSettings",
		},
		"confluence without a page": {
			OutboundIntegrationModel{ConfluenceSettings: &ConfluenceSettings{CloudId: types.StringValue("cloud-1"), SpaceId: types.StringValue("space-1")}},
			`"confluenceSettings":{"cloudId":"cloud-1","spaceId":"space-1","pageId":null}`, "",
		},
		"an empty confluence block empties the fields": {
			OutboundIntegrationModel{ConfluenceSettings: &ConfluenceSettings{}},
			`"confluenceSettings":{"cloudId":null,"spaceId":null,"pageId":null}`, "",
		},
		"notion": {
			OutboundIntegrationModel{NotionSettings: &NotionSettings{PageId: types.StringValue("7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a")}},
			`"notionSettings":{"pageId":"7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a"}`, "confluenceSettings",
		},
		"an empty notion block empties the page": {
			OutboundIntegrationModel{NotionSettings: &NotionSettings{}},
			`"notionSettings":{"pageId":null}`, "",
		},
		"a notion page that is not known yet is left to All Quiet": {
			OutboundIntegrationModel{NotionSettings: &NotionSettings{PageId: types.StringUnknown()}},
			`"notionSettings":{"pageId":null}`, "",
		},
		"google docs": {
			OutboundIntegrationModel{GoogleDocsSettings: folder},
			`"googleDocsSettings":{"driveFolderId":"folder-1"}`, "googleSheetsSettings",
		},
		"google sheets": {
			OutboundIntegrationModel{GoogleSheetsSettings: folder},
			`"googleSheetsSettings":{"driveFolderId":"folder-1"}`, "googleDocsSettings",
		},
		"an empty google sheets block empties the folder": {
			OutboundIntegrationModel{GoogleSheetsSettings: &DriveFolderSettings{}},
			`"googleSheetsSettings":{"driveFolderId":null}`, "",
		},
		"no block": {
			OutboundIntegrationModel{},
			`"displayName"`, "Settings\":{",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := outboundSettingsUpdateJSON(t, &tc.plan, &OutboundIntegrationModel{})
			if !strings.Contains(body, tc.want) {
				t.Errorf("request does not contain %s: %s", tc.want, body)
			}
			if tc.notWant != "" && strings.Contains(body, tc.notWant) {
				t.Errorf("request contains %s: %s", tc.notWant, body)
			}
		})
	}
}

const documentSettingsOfEveryType = `{
	"confluenceSettings":{"cloudId":"cloud-2","spaceId":"space-2","pageId":"page-2"},
	"notionSettings":{"pageId":"0c8e2b9d-4a6f-4d3b-8c52-2e3f4a5b6c7d"},
	"googleDocsSettings":{"driveFolderId":"folder-2"},
	"googleSheetsSettings":{"driveFolderId":"folder-3"}}`

func TestDocumentSettingsRead_TheStateHoldsABlockOnlyWhileTheConfigurationDoes(t *testing.T) {
	unmanaged := readOutboundSettings(t, documentSettingsOfEveryType, &OutboundIntegrationModel{})
	if unmanaged.ConfluenceSettings != nil || unmanaged.NotionSettings != nil || unmanaged.GoogleDocsSettings != nil || unmanaged.GoogleSheetsSettings != nil {
		t.Fatal("expected no settings in the state of a configuration without the blocks")
	}

	managed := readOutboundSettings(t, documentSettingsOfEveryType, &OutboundIntegrationModel{
		ConfluenceSettings:   &ConfluenceSettings{CloudId: types.StringValue("cloud-1"), SpaceId: types.StringValue("space-1")},
		NotionSettings:       &NotionSettings{PageId: types.StringValue("7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a")},
		GoogleDocsSettings:   &DriveFolderSettings{DriveFolderId: types.StringValue("folder-1")},
		GoogleSheetsSettings: &DriveFolderSettings{},
	})
	confluence := managed.ConfluenceSettings
	if confluence.CloudId.ValueString() != "cloud-2" || confluence.SpaceId.ValueString() != "space-2" || confluence.PageId.ValueString() != "page-2" {
		t.Errorf("expected the returned Confluence settings, got %v", confluence)
	}
	if managed.NotionSettings.PageId.ValueString() != "0c8e2b9d-4a6f-4d3b-8c52-2e3f4a5b6c7d" {
		t.Errorf("expected the returned Notion page, got %s", managed.NotionSettings.PageId)
	}
	if managed.GoogleDocsSettings.DriveFolderId.ValueString() != "folder-2" || managed.GoogleSheetsSettings.DriveFolderId.ValueString() != "folder-3" {
		t.Errorf("expected the returned folders, got %s and %s", managed.GoogleDocsSettings.DriveFolderId, managed.GoogleSheetsSettings.DriveFolderId)
	}
}

func TestDocumentSettingsRead_FieldsAllQuietLeavesOutAreEmptyInTheState(t *testing.T) {
	state := readOutboundSettings(t, `{"confluenceSettings":{"cloudId":"cloud-1"},"notionSettings":{},"googleDocsSettings":{}}`, &OutboundIntegrationModel{
		ConfluenceSettings: &ConfluenceSettings{CloudId: types.StringValue("cloud-1"), SpaceId: types.StringValue("space-1"), PageId: types.StringValue("page-1")},
		NotionSettings:     &NotionSettings{PageId: types.StringValue("7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a")},
		GoogleDocsSettings: &DriveFolderSettings{DriveFolderId: types.StringValue("folder-1")},
	})

	if state.ConfluenceSettings.CloudId.ValueString() != "cloud-1" || !state.ConfluenceSettings.SpaceId.IsNull() || !state.ConfluenceSettings.PageId.IsNull() {
		t.Errorf("expected only the site in the state, got %v", state.ConfluenceSettings)
	}
	if !state.NotionSettings.PageId.IsNull() || !state.GoogleDocsSettings.DriveFolderId.IsNull() {
		t.Error("expected a page and a folder that were emptied elsewhere to leave the state")
	}
}

func TestDocumentSettingsRead_AnIntegrationOfAnotherTypeKeepsTheConfiguredBlock(t *testing.T) {
	configured := &ConfluenceSettings{CloudId: types.StringValue("cloud-1")}

	state := readOutboundSettings(t, `{"type":"Webhook"}`, &OutboundIntegrationModel{ConfluenceSettings: configured})

	if state.ConfluenceSettings != configured {
		t.Error("expected the block of the configuration while All Quiet returns none")
	}
}

func TestNotionSettingsRead_ThePageIdStaysAsTheConfigurationSpellsIt(t *testing.T) {
	cases := map[string]struct {
		configured string
		returned   string
		want       string
	}{
		"upper case":   {"7D0F3C1E-5B7A-4C7E-9A43-1F2E3D4C5B6A", "7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a", "7D0F3C1E-5B7A-4C7E-9A43-1F2E3D4C5B6A"},
		"lower case":   {"7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a", "7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a", "7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a"},
		"another page": {"7D0F3C1E-5B7A-4C7E-9A43-1F2E3D4C5B6A", "0c8e2b9d-4a6f-4d3b-8c52-2e3f4a5b6c7d", "0c8e2b9d-4a6f-4d3b-8c52-2e3f4a5b6c7d"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			state := readOutboundSettings(t, `{"notionSettings":{"pageId":"`+tc.returned+`"}}`, &OutboundIntegrationModel{
				NotionSettings: &NotionSettings{PageId: types.StringValue(tc.configured)},
			})
			if got := state.NotionSettings.PageId.ValueString(); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestNotionSettingsSchema_APageIdThatIsNoUuidIsRefused(t *testing.T) {
	attribute, ok := notionSettingsSchema().Attributes["page_id"].(schema.StringAttribute)
	if !ok || len(attribute.Validators) != 1 {
		t.Fatal("expected page_id to be a string with one validator")
	}

	cases := map[string]bool{
		"7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a": true,
		"7D0F3C1E-5B7A-4C7E-9A43-1F2E3D4C5B6A": true,
		"7d0f3c1e5b7a4c7e9a431f2e3d4c5b6a":     false,
		"not-an-id":                            false,
	}
	for pageId, valid := range cases {
		var response validator.StringResponse
		attribute.Validators[0].ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("notion_settings").AtName("page_id"),
			ConfigValue: types.StringValue(pageId),
		}, &response)
		if response.Diagnostics.HasError() == valid {
			t.Errorf("%s: expected valid to be %t", pageId, valid)
		}
	}
}

func TestOutboundDataSource_ShowsTheReturnedDocumentSettings(t *testing.T) {
	var response outboundIntegrationResponse
	if err := json.Unmarshal([]byte(documentSettingsOfEveryType), &response); err != nil {
		t.Fatal(err)
	}
	data := &OutboundIntegrationModel{}

	mapOutboundIntegrationResponseWithReturnedSettings(context.Background(), &response, data)

	if data.ConfluenceSettings == nil || data.ConfluenceSettings.PageId.ValueString() != "page-2" {
		t.Error("expected the returned Confluence settings")
	}
	if data.NotionSettings == nil || data.NotionSettings.PageId.ValueString() != "0c8e2b9d-4a6f-4d3b-8c52-2e3f4a5b6c7d" {
		t.Error("expected the returned Notion settings")
	}
	if data.GoogleDocsSettings == nil || data.GoogleDocsSettings.DriveFolderId.ValueString() != "folder-2" {
		t.Error("expected the returned Google Docs settings")
	}
	if data.GoogleSheetsSettings == nil || data.GoogleSheetsSettings.DriveFolderId.ValueString() != "folder-3" {
		t.Error("expected the returned Google Sheets settings")
	}
}

func TestOutboundDataSource_ShowsNoDocumentSettingsOfAnotherType(t *testing.T) {
	data := &OutboundIntegrationModel{}

	mapOutboundIntegrationResponseWithReturnedSettings(context.Background(), &outboundIntegrationResponse{Type: "Webhook"}, data)

	if data.ConfluenceSettings != nil || data.NotionSettings != nil || data.GoogleDocsSettings != nil || data.GoogleSheetsSettings != nil {
		t.Error("expected no document settings for an integration that has none")
	}
}
