// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const documentLookupIntegration = "81cd20be-5837-4dd8-a951-2207a025a231"

// readDocumentLookup reads a data source as Terraform does: with a configuration that holds only the given
// attributes, against an API that answers every request with answer.
func readDocumentLookup[M any](t *testing.T, source datasource.DataSource, configured map[string]string, answer http.HandlerFunc) (*M, []string, string) {
	t.Helper()
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.RequestURI())
		answer(w, r)
	}))
	defer server.Close()

	ctx := context.Background()
	source.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{
		ProviderData: NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test"),
	}, &datasource.ConfigureResponse{})

	var schema datasource.SchemaResponse
	source.Schema(ctx, datasource.SchemaRequest{}, &schema)
	objectType, ok := schema.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatal("expected the schema to be an object")
	}
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}
	for name, value := range configured {
		values[name] = tftypes.NewValue(tftypes.String, value)
	}

	response := datasource.ReadResponse{State: tfsdk.State{Schema: schema.Schema}}
	source.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schema.Schema, Raw: tftypes.NewValue(objectType, values)}}, &response)
	if response.Diagnostics.HasError() {
		return nil, requests, response.Diagnostics.Errors()[0].Detail()
	}

	var data M
	if diagnostics := response.State.Get(ctx, &data); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}
	return &data, requests, ""
}

func answerWith(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
}

func expectOneRequest(t *testing.T, requests []string, want string) {
	t.Helper()
	if len(requests) != 1 || requests[0] != want {
		t.Errorf("got the requests %v, want %s", requests, want)
	}
}

func TestConfluenceSitesDataSource_ListsTheSites(t *testing.T) {
	data, requests, failure := readDocumentLookup[ConfluenceSitesModel](t, NewOutboundIntegrationConfluenceSitesDataSource(),
		map[string]string{"outbound_integration_id": documentLookupIntegration},
		answerWith(`{"sites":[{"id":"cloud-1","name":"Shop","url":"https://shop.example","scopes":["read:page:confluence"]},{"id":"cloud-2"}]}`))
	if failure != "" {
		t.Fatal(failure)
	}

	expectOneRequest(t, requests, "/outbound-integration/"+documentLookupIntegration+"/confluence/resources")
	if len(data.Sites) != 2 || *data.Sites[0].Id != "cloud-1" || *data.Sites[0].Name != "Shop" || *data.Sites[0].Url != "https://shop.example" {
		t.Fatalf("unexpected sites %v", data.Sites)
	}
	if data.Sites[1].Name != nil || data.Sites[1].Url != nil {
		t.Error("expected name and address that All Quiet leaves out to be empty")
	}
}

func TestConfluenceSpacesDataSource_ListsTheSpacesOfTheSite(t *testing.T) {
	cases := map[string]struct {
		configured map[string]string
		request    string
	}{
		"every space": {
			map[string]string{"outbound_integration_id": documentLookupIntegration, "cloud_id": "cloud 1"},
			"/confluence/spaces?cloudId=cloud+1",
		},
		"a search": {
			map[string]string{"outbound_integration_id": documentLookupIntegration, "cloud_id": "cloud-1", "search": "on call & more"},
			"/confluence/spaces?cloudId=cloud-1&search=on+call+%26+more",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			data, requests, failure := readDocumentLookup[ConfluenceSpacesModel](t, NewOutboundIntegrationConfluenceSpacesDataSource(), tc.configured,
				answerWith(`{"spaces":[{"id":"space-1","name":"Operations","iconUrl":"https://shop.example/icon.png"}],"hasMore":true}`))
			if failure != "" {
				t.Fatal(failure)
			}

			expectOneRequest(t, requests, "/outbound-integration/"+documentLookupIntegration+tc.request)
			if len(data.Spaces) != 1 || *data.Spaces[0].Id != "space-1" || *data.Spaces[0].Name != "Operations" || !data.HasMore.ValueBool() {
				t.Errorf("unexpected spaces %v, has more %s", data.Spaces, data.HasMore)
			}
		})
	}
}

func TestConfluencePagesDataSource_ListsThePagesOfTheSpace(t *testing.T) {
	data, requests, failure := readDocumentLookup[ConfluencePagesModel](t, NewOutboundIntegrationConfluencePagesDataSource(),
		map[string]string{"outbound_integration_id": documentLookupIntegration, "cloud_id": "cloud-1", "space_id": "space-1", "search": "runbook"},
		answerWith(`{"pages":[{"id":"page-1","title":"Operations","level":0,"position":"1"},{"id":"page-2","title":"Runbooks","level":1,"position":"7"}],"hasMore":false}`))
	if failure != "" {
		t.Fatal(failure)
	}

	expectOneRequest(t, requests, "/outbound-integration/"+documentLookupIntegration+"/confluence/pages?cloudId=cloud-1&spaceId=space-1&search=runbook")
	if len(data.Pages) != 2 || data.Pages[1].Id != "page-2" || data.Pages[1].Title != "Runbooks" || data.Pages[1].Level != 1 || data.HasMore.ValueBool() {
		t.Errorf("unexpected pages %v, has more %s", data.Pages, data.HasMore)
	}
}

func TestNotionPagesDataSource_ReadsEveryPageOfResults(t *testing.T) {
	answer := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = w.Write([]byte(`{"items":[{"id":"7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a","title":"Operations","level":0,"disabled":false}],"hasMore":true,"nextCursor":"second page"}`))
		default:
			_, _ = w.Write([]byte(`{"items":[{"id":"0c8e2b9d-4a6f-4d3b-8c52-2e3f4a5b6c7d","title":"Tasks","icon":{"type":"emoji","emoji":"x"},"level":0,"disabled":true},{"level":0,"disabled":false}],"hasMore":false}`))
		}
	}

	data, requests, failure := readDocumentLookup[NotionPagesModel](t, NewOutboundIntegrationNotionPagesDataSource(),
		map[string]string{"outbound_integration_id": documentLookupIntegration, "search": "on call"}, answer)
	if failure != "" {
		t.Fatal(failure)
	}

	first := "/outbound-integration/" + documentLookupIntegration + "/notion/pages?limit=50&search=on+call"
	if len(requests) != 2 || requests[0] != first || requests[1] != first+"&cursor=second+page" {
		t.Errorf("unexpected requests %v", requests)
	}
	if len(data.Pages) != 3 || *data.Pages[0].Title != "Operations" || data.Pages[0].Disabled || *data.Pages[1].Id != "0c8e2b9d-4a6f-4d3b-8c52-2e3f4a5b6c7d" || !data.Pages[1].Disabled {
		t.Fatalf("unexpected pages %v", data.Pages)
	}
	if data.Pages[2].Id != nil || data.Pages[2].Title != nil {
		t.Error("expected id and title that All Quiet leaves out to be empty")
	}
	if data.HasMore.ValueBool() {
		t.Error("expected has_more to be false when every entry was read")
	}
}

func TestNotionPagesDataSource_StopsAtTheMaximum(t *testing.T) {
	entries := strings.TrimSuffix(strings.Repeat(`{"title":"Page","level":0,"disabled":false},`, notionPagesPerRequest), ",")

	data, requests, failure := readDocumentLookup[NotionPagesModel](t, NewOutboundIntegrationNotionPagesDataSource(),
		map[string]string{"outbound_integration_id": documentLookupIntegration},
		answerWith(`{"items":[`+entries+`],"hasMore":true,"nextCursor":"next"}`))
	if failure != "" {
		t.Fatal(failure)
	}

	if len(data.Pages) != notionPagesMaximum || len(requests) != notionPagesMaximum/notionPagesPerRequest {
		t.Errorf("read %d entries with %d requests", len(data.Pages), len(requests))
	}
	if !data.HasMore.ValueBool() {
		t.Error("expected has_more to say that Notion holds more entries")
	}
}

func TestNotionPagesDataSource_WithoutACursorTheNextPageCannotBeReadAndThereIsMore(t *testing.T) {
	cases := map[string]string{
		"no cursor":       `{"items":[{"title":"Page","level":0,"disabled":false}],"hasMore":true}`,
		"an empty cursor": `{"items":[{"title":"Page","level":0,"disabled":false}],"hasMore":true,"nextCursor":""}`,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			data, requests, failure := readDocumentLookup[NotionPagesModel](t, NewOutboundIntegrationNotionPagesDataSource(),
				map[string]string{"outbound_integration_id": documentLookupIntegration}, answerWith(body))
			if failure != "" {
				t.Fatal(failure)
			}
			if len(requests) != 1 {
				t.Errorf("expected one request, got %d", len(requests))
			}
			if !data.HasMore.ValueBool() {
				t.Error("expected has_more to say that Notion holds more entries")
			}
		})
	}
}

func TestNotionPagesDataSource_ReadsOnAfterAnEmptyPageWhileThereIsMore(t *testing.T) {
	answer := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = w.Write([]byte(`{"items":[],"hasMore":true,"nextCursor":"second page"}`))
		default:
			_, _ = w.Write([]byte(`{"items":[{"title":"Page","level":0,"disabled":false}],"hasMore":false}`))
		}
	}

	data, requests, failure := readDocumentLookup[NotionPagesModel](t, NewOutboundIntegrationNotionPagesDataSource(),
		map[string]string{"outbound_integration_id": documentLookupIntegration}, answer)
	if failure != "" {
		t.Fatal(failure)
	}
	if len(requests) != 2 || len(data.Pages) != 1 || data.HasMore.ValueBool() {
		t.Errorf("read %d entries with %d requests, more %t", len(data.Pages), len(requests), data.HasMore.ValueBool())
	}
}

func TestNotionPagesDataSource_EmptyPagesWithoutAnEndStopAndThereIsMore(t *testing.T) {
	data, requests, failure := readDocumentLookup[NotionPagesModel](t, NewOutboundIntegrationNotionPagesDataSource(),
		map[string]string{"outbound_integration_id": documentLookupIntegration}, answerWith(`{"items":[],"hasMore":true,"nextCursor":"next"}`))
	if failure != "" {
		t.Fatal(failure)
	}
	if len(requests) != notionPagesMaximum/notionPagesPerRequest || len(data.Pages) != 0 || !data.HasMore.ValueBool() {
		t.Errorf("read %d entries with %d requests, more %t", len(data.Pages), len(requests), data.HasMore.ValueBool())
	}
}

func TestGoogleDriveFoldersDataSource_ListsTheFolders(t *testing.T) {
	cases := map[string]struct {
		configured map[string]string
		request    string
	}{
		"the top of the drive": {
			map[string]string{"outbound_integration_id": documentLookupIntegration},
			"/google-workspace/drive-folders",
		},
		"below a folder": {
			map[string]string{"outbound_integration_id": documentLookupIntegration, "parent_id": "folder-1"},
			"/google-workspace/drive-folders?parentId=folder-1",
		},
		"a search below a folder": {
			map[string]string{"outbound_integration_id": documentLookupIntegration, "parent_id": "folder-1", "search": "post mortems"},
			"/google-workspace/drive-folders?parentId=folder-1&search=post+mortems",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			data, requests, failure := readDocumentLookup[GoogleDriveFoldersModel](t, NewOutboundIntegrationGoogleDriveFoldersDataSource(), tc.configured,
				answerWith(`{"items":[{"id":"folder-2","name":"Post mortems"}]}`))
			if failure != "" {
				t.Fatal(failure)
			}

			expectOneRequest(t, requests, "/outbound-integration/"+documentLookupIntegration+tc.request)
			if len(data.Folders) != 1 || data.Folders[0].Id != "folder-2" || data.Folders[0].Name != "Post mortems" {
				t.Errorf("unexpected folders %v", data.Folders)
			}
		})
	}
}

func TestDocumentLookupDataSources_AnEmptyAnswerIsAnEmptyList(t *testing.T) {
	data, _, failure := readDocumentLookup[GoogleDriveFoldersModel](t, NewOutboundIntegrationGoogleDriveFoldersDataSource(),
		map[string]string{"outbound_integration_id": documentLookupIntegration}, answerWith(`{"items":[]}`))
	if failure != "" {
		t.Fatal(failure)
	}
	if data.Folders == nil || len(data.Folders) != 0 {
		t.Errorf("expected an empty list, got %v", data.Folders)
	}
}

func TestDocumentLookupDataSources_ShowTheReasonAllQuietGivesForARefusal(t *testing.T) {
	identified := map[string]string{"outbound_integration_id": documentLookupIntegration}
	inASite := map[string]string{"outbound_integration_id": documentLookupIntegration, "cloud_id": "cloud-1"}
	inASpace := map[string]string{"outbound_integration_id": documentLookupIntegration, "cloud_id": "cloud-1", "space_id": "space-1"}
	refuse := func(reason string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"succeeded":false,"errors":[{"description":` + strconv.Quote(reason) + `}]}`))
		}
	}

	cases := map[string]struct {
		reason string
		read   func(answer http.HandlerFunc) string
	}{
		"confluence sites": {"No Confluence access token found.", func(answer http.HandlerFunc) string {
			_, _, failure := readDocumentLookup[ConfluenceSitesModel](t, NewOutboundIntegrationConfluenceSitesDataSource(), identified, answer)
			return failure
		}},
		"confluence spaces": {"No Confluence access token found.", func(answer http.HandlerFunc) string {
			_, _, failure := readDocumentLookup[ConfluenceSpacesModel](t, NewOutboundIntegrationConfluenceSpacesDataSource(), inASite, answer)
			return failure
		}},
		"confluence pages": {"No Confluence access token found.", func(answer http.HandlerFunc) string {
			_, _, failure := readDocumentLookup[ConfluencePagesModel](t, NewOutboundIntegrationConfluencePagesDataSource(), inASpace, answer)
			return failure
		}},
		"notion pages": {"No Notion access token found.", func(answer http.HandlerFunc) string {
			_, _, failure := readDocumentLookup[NotionPagesModel](t, NewOutboundIntegrationNotionPagesDataSource(), identified, answer)
			return failure
		}},
		"google drive folders": {"The integration is not of type GoogleDocs or GoogleSheets.", func(answer http.HandlerFunc) string {
			_, _, failure := readDocumentLookup[GoogleDriveFoldersModel](t, NewOutboundIntegrationGoogleDriveFoldersDataSource(), identified, answer)
			return failure
		}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if failure := tc.read(refuse(tc.reason)); !strings.Contains(failure, tc.reason) {
				t.Errorf("expected the reason %q in the error, got %q", tc.reason, failure)
			}
		})
	}
}
