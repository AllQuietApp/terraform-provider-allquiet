package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const ticketLookupTestIntegrationId = "81cd20be-5837-4dd8-a951-2207a025a231"

type datasourceSchemaOf struct {
	schema schema.Schema
}

func (s *datasourceSchemaOf) read(t *testing.T, source datasource.DataSource) {
	t.Helper()
	var response datasource.SchemaResponse
	source.Schema(context.Background(), datasource.SchemaRequest{}, &response)
	s.schema = response.Schema
}

// readTicketLookup reads a data source against a server that answers every request with the answer of its path,
// and stores the result as Terraform would. It returns the requests the server got.
func readTicketLookup[M any](t *testing.T, source datasource.DataSource, data *M, answers map[string]string) []string {
	t.Helper()
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.RequestURI())
		answer, found := answers[r.URL.RequestURI()]
		if !found {
			answer, found = answers[r.URL.Path]
		}
		if !found {
			t.Errorf("unexpected request %s", r.URL.RequestURI())
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()

	lookup, ok := source.(*lookupDataSource[M])
	if !ok {
		t.Fatalf("the data source is a %T", source)
	}
	if err := lookup.read(context.Background(), NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test"), data); err != nil {
		t.Fatal(err)
	}

	state := tfsdk.State{Schema: lookup.schema}
	if diagnostics := state.Set(context.Background(), data); diagnostics.HasError() {
		t.Fatalf("the model does not fit the schema: %v", diagnostics)
	}
	return requests
}

func ticketLookupTestPath(lookup string) string {
	return "/outbound-integration/" + ticketLookupTestIntegrationId + "/" + lookup
}

func TestJiraLookupDataSources_ReadWhatAllQuietReturns(t *testing.T) {
	id := types.StringValue(ticketLookupTestIntegrationId)

	resources := JiraResourcesModel{OutboundIntegrationId: id}
	readTicketLookup(t, NewOutboundIntegrationJiraResourcesDataSource(), &resources, map[string]string{
		ticketLookupTestPath("jira/resources"): `{"resources":[{"id":"cloud-1","name":"Example","url":"https://jira.example","avatarUrl":"https://jira.example/avatar.png","scopes":["read:jira-work"]}]}`,
	})
	if len(resources.Resources) != 1 || *resources.Resources[0].Id != "cloud-1" || resources.Resources[0].Scopes[0] != "read:jira-work" {
		t.Errorf("unexpected sites %v", resources.Resources)
	}

	projects := JiraProjectsModel{OutboundIntegrationId: id, CloudId: types.StringValue("cloud-1"), Search: types.StringValue("shop & more")}
	requests := readTicketLookup(t, NewOutboundIntegrationJiraProjectsDataSource(), &projects, map[string]string{
		ticketLookupTestPath("jira/projects"): `{"projects":[{"id":"10000","key":"SHOP","name":"Shop","style":"classic"}],"hasMore":true}`,
	})
	if requests[0] != ticketLookupTestPath("jira/projects")+"?cloudId=cloud-1&search=shop+%26+more&limit=100" {
		t.Errorf("unexpected request %s", requests[0])
	}
	if len(projects.Projects) != 1 || *projects.Projects[0].Key != "SHOP" || !projects.HasMore.ValueBool() {
		t.Errorf("unexpected projects %v", projects)
	}

	labels := JiraLabelsModel{OutboundIntegrationId: id, CloudId: types.StringValue("cloud-1")}
	requests = readTicketLookup(t, NewOutboundIntegrationJiraLabelsDataSource(), &labels, map[string]string{
		ticketLookupTestPath("jira/labels"): `{"labels":["all-quiet","shop"]}`,
	})
	if requests[0] != ticketLookupTestPath("jira/labels")+"?cloudId=cloud-1" || len(labels.Labels) != 2 {
		t.Errorf("unexpected labels %v for %s", labels.Labels, requests[0])
	}

	createMeta := JiraCreateMetaModel{OutboundIntegrationId: id, CloudId: types.StringValue("cloud-1"), ProjectId: types.StringValue("10000"), IssueTypeId: types.StringValue("10001")}
	requests = readTicketLookup(t, NewOutboundIntegrationJiraCreateMetaDataSource(), &createMeta, map[string]string{
		ticketLookupTestPath("jira/create-meta"): `{"fields":[{"fieldId":"customfield_10001","name":"Team","required":true,"editorType":"Option","options":[{"id":"10","label":"Shop"}]},{"fieldId":"labels","name":"Labels","required":false,"editorType":"Labels"}]}`,
	})
	if requests[0] != ticketLookupTestPath("jira/create-meta")+"?cloudId=cloud-1&projectId=10000&issueTypeId=10001" {
		t.Errorf("unexpected request %s", requests[0])
	}
	if len(createMeta.Fields) != 2 || !createMeta.Fields[0].Required || createMeta.Fields[0].Options[0].Label != "Shop" || createMeta.Fields[1].Options != nil {
		t.Errorf("unexpected fields %v", createMeta.Fields)
	}

	options := JiraOptionsModel{OutboundIntegrationId: id, CloudId: types.StringValue("cloud-1"), ProjectId: types.StringValue("10000")}
	requests = readTicketLookup(t, NewOutboundIntegrationJiraOptionsDataSource(), &options, map[string]string{
		ticketLookupTestPath("jira/options"): `{
			"issueTypes":[{"id":"10001","name":"Bug","description":"A defect","subtask":false,"scope":{"type":"PROJECT","projectId":"10000"}}],
			"statuses":{"projectId":"10000","issueTypes":[{"id":"10001","name":"Bug","subtask":false,"statuses":[{"id":"3","name":"Done","statusCategory":{"id":3,"key":"done","colorName":"green","name":"Done"}},{"id":"1","name":"Open"}]}]},
			"issuePriorities":[{"id":"1","name":"Highest","iconUrl":"https://jira.example/highest.svg"}],
			"customFields":[{"id":"customfield_10001","name":"Team","custom":true,"schema":{"type":"option","custom":"select"}},{"id":"labels","name":"Labels","custom":false}]}`,
	})
	if requests[0] != ticketLookupTestPath("jira/options")+"?cloudId=cloud-1&projectId=10000" {
		t.Errorf("unexpected request %s", requests[0])
	}
	statuses := options.IssueTypeStatuses[0].Statuses
	if *options.IssueTypes[0].Name != "Bug" || *statuses[0].StatusCategory.Key != "done" || statuses[1].StatusCategory != nil || *options.IssuePriorities[0].Id != "1" {
		t.Errorf("unexpected options %v", options)
	}
	if !options.CustomFields[0].Custom || *options.CustomFields[0].Schema.Custom != "select" || options.CustomFields[1].Schema != nil {
		t.Errorf("unexpected fields %v", options.CustomFields)
	}
}

func TestLinearLookupDataSources_FollowTheCursorToTheLastPage(t *testing.T) {
	id := types.StringValue(ticketLookupTestIntegrationId)

	priorities := LinearOptionsModel{OutboundIntegrationId: id}
	readTicketLookup(t, NewOutboundIntegrationLinearOptionsDataSource(), &priorities, map[string]string{
		ticketLookupTestPath("linear/options"): `{"priorities":[{"priority":0,"label":"No priority"},{"priority":1,"label":"Urgent"}]}`,
	})
	if len(priorities.Priorities) != 2 || priorities.Priorities[1].Priority != 1 || *priorities.Priorities[1].Label != "Urgent" {
		t.Errorf("unexpected priorities %v", priorities.Priorities)
	}

	teams := LinearTeamsModel{OutboundIntegrationId: id, Search: types.StringValue("shop")}
	requests := readTicketLookup(t, NewOutboundIntegrationLinearTeamsDataSource(), &teams, map[string]string{
		ticketLookupTestPath("linear/teams") + "?search=shop":                `{"teams":[{"id":"team-1","name":"Shop","states":[{"id":"state-1","name":"Todo","type":"unstarted","color":"#e2e2e2"}]}],"hasMore":true,"nextCursor":"cursor 1"}`,
		ticketLookupTestPath("linear/teams") + "?search=shop&after=cursor+1": `{"teams":[{"id":"team-2","name":"Shop support","states":[]}],"hasMore":false}`,
	})
	if len(requests) != 2 || len(teams.Teams) != 2 || teams.Teams[1].Id != "team-2" || *teams.Teams[0].States[0].Type != "unstarted" || teams.HasMore.ValueBool() {
		t.Errorf("unexpected teams %v with requests %v", teams, requests)
	}

	projects := LinearProjectsModel{OutboundIntegrationId: id, TeamId: types.StringValue("team-1")}
	requests = readTicketLookup(t, NewOutboundIntegrationLinearProjectsDataSource(), &projects, map[string]string{
		ticketLookupTestPath("linear/projects"): `{"projects":[{"id":"project-1","name":"Checkout"}],"hasMore":false}`,
	})
	if requests[0] != ticketLookupTestPath("linear/projects")+"?teamId=team-1" || projects.Projects[0].Id != "project-1" {
		t.Errorf("unexpected projects %v for %s", projects.Projects, requests[0])
	}

	labels := LinearLabelsModel{OutboundIntegrationId: id, TeamId: types.StringValue("team-1")}
	requests = readTicketLookup(t, NewOutboundIntegrationLinearLabelsDataSource(), &labels, map[string]string{
		ticketLookupTestPath("linear/labels"): `{"labels":[{"id":"label-1","name":"Bug","color":"#eb5757"}],"hasMore":false}`,
	})
	if requests[0] != ticketLookupTestPath("linear/labels")+"?teamId=team-1" || *labels.Labels[0].Name != "Bug" {
		t.Errorf("unexpected labels %v for %s", labels.Labels, requests[0])
	}
}

func TestGitHubAndGitLabLookupDataSources_ReadEveryPage(t *testing.T) {
	id := types.StringValue(ticketLookupTestIntegrationId)

	repositories := GitHubRepositoriesModel{OutboundIntegrationId: id}
	requests := readTicketLookup(t, NewOutboundIntegrationGitHubRepositoriesDataSource(), &repositories, map[string]string{
		ticketLookupTestPath("github/repositories") + "?page=1&perPage=100": `{"repositories":[{"id":42,"fullName":"example/repository","htmlUrl":"https://github.example/example/repository"}],"hasMore":true}`,
		ticketLookupTestPath("github/repositories") + "?page=2&perPage=100": `{"repositories":[{"id":43,"fullName":"example/other"}],"hasMore":false}`,
	})
	if len(requests) != 2 || len(repositories.Repositories) != 2 || repositories.Repositories[1].Id != 43 || repositories.Repositories[1].HtmlUrl != nil || repositories.HasMore.ValueBool() {
		t.Errorf("unexpected repositories %v with requests %v", repositories, requests)
	}

	gitHubLabels := GitHubLabelsModel{OutboundIntegrationId: id, RepositoryFullName: types.StringValue("example/repository"), Search: types.StringValue("bug")}
	requests = readTicketLookup(t, NewOutboundIntegrationGitHubLabelsDataSource(), &gitHubLabels, map[string]string{
		ticketLookupTestPath("github/labels"): `{"labels":[{"name":"bug","color":"d73a4a"}],"hasMore":false}`,
	})
	if requests[0] != ticketLookupTestPath("github/labels")+"?repositoryFullName=example%2Frepository&search=bug&page=1&perPage=100" || gitHubLabels.Labels[0].Name != "bug" {
		t.Errorf("unexpected labels %v for %s", gitHubLabels.Labels, requests[0])
	}

	projects := GitLabProjectsModel{OutboundIntegrationId: id}
	readTicketLookup(t, NewOutboundIntegrationGitLabProjectsDataSource(), &projects, map[string]string{
		ticketLookupTestPath("gitlab/projects"): `{"projects":[{"id":42,"pathWithNamespace":"example/project","webUrl":"https://gitlab.example/example/project"}],"hasMore":false}`,
	})
	if projects.Projects[0].Id != 42 || *projects.Projects[0].PathWithNamespace != "example/project" {
		t.Errorf("unexpected projects %v", projects.Projects)
	}

	gitLabLabels := GitLabLabelsModel{OutboundIntegrationId: id, ProjectId: types.Int64Value(42)}
	requests = readTicketLookup(t, NewOutboundIntegrationGitLabLabelsDataSource(), &gitLabLabels, map[string]string{
		ticketLookupTestPath("gitlab/labels"): `{"labels":[{"name":"incident","color":"#dc143c"}],"hasMore":false}`,
	})
	if requests[0] != ticketLookupTestPath("gitlab/labels")+"?projectId=42&page=1&perPage=100" || *gitLabLabels.Labels[0].Color != "#dc143c" {
		t.Errorf("unexpected labels %v for %s", gitLabLabels.Labels, requests[0])
	}
}

func TestSalesforceLookupDataSources_ReadWhatAllQuietReturns(t *testing.T) {
	id := types.StringValue(ticketLookupTestIntegrationId)

	recordTypes := SalesforceRecordTypesModel{OutboundIntegrationId: id, Search: types.StringValue("support")}
	requests := readTicketLookup(t, NewOutboundIntegrationSalesforceRecordTypesDataSource(), &recordTypes, map[string]string{
		ticketLookupTestPath("salesforce/record-types"): `{"recordTypes":[{"id":"012000000000001AAA","name":"Support","developerName":"Support"}],"hasMore":false}`,
	})
	if requests[0] != ticketLookupTestPath("salesforce/record-types")+"?search=support&page=1&perPage=100" || *recordTypes.RecordTypes[0].DeveloperName != "Support" {
		t.Errorf("unexpected record types %v for %s", recordTypes.RecordTypes, requests[0])
	}

	queues := SalesforceQueuesModel{OutboundIntegrationId: id}
	readTicketLookup(t, NewOutboundIntegrationSalesforceQueuesDataSource(), &queues, map[string]string{
		ticketLookupTestPath("salesforce/queues"): `{"queues":[{"id":"00G000000000001AAA","name":"First level"}],"hasMore":false}`,
	})
	if *queues.Queues[0].Name != "First level" {
		t.Errorf("unexpected queues %v", queues.Queues)
	}

	options := SalesforceOptionsModel{OutboundIntegrationId: id}
	readTicketLookup(t, NewOutboundIntegrationSalesforceOptionsDataSource(), &options, map[string]string{
		ticketLookupTestPath("salesforce/options"): `{"statuses":[{"value":"New","label":"New","active":true}],"priorities":[{"value":"High","label":"High","active":true}],"origins":[{"value":"Web","label":"Web","active":true}],"fields":[{"apiName":"Subject","label":"Subject"}]}`,
	})
	if *options.Statuses[0].Value != "New" || !options.Priorities[0].Active || *options.Origins[0].Label != "Web" || options.Fields[0].ApiName != "Subject" {
		t.Errorf("unexpected options %v", options)
	}
}

func TestReadTicketLookupPages_StopsAtTheCapAndSaysThatThereIsMore(t *testing.T) {
	cases := map[string]struct {
		pageOf   ticketLookupPage
		answer   func(request int) string
		pages    int
		items    int
		hasMore  bool
		lastPath string
	}{
		"numbered pages": {
			pageOf:   numberedTicketLookupPage,
			answer:   func(int) string { return `{"things":["a","b"],"hasMore":true}` },
			pages:    3,
			items:    6,
			hasMore:  true,
			lastPath: "/things?search=a&page=3&perPage=100",
		},
		"cursor pages": {
			pageOf: cursorTicketLookupPage,
			answer: func(request int) string {
				return fmt.Sprintf(`{"things":["a"],"hasMore":true,"nextCursor":"cursor-%d"}`, request)
			},
			pages:    3,
			items:    3,
			hasMore:  true,
			lastPath: "/things?search=a&after=cursor-2",
		},
		"without a cursor the next page cannot be read, and there is more": {
			pageOf:   cursorTicketLookupPage,
			answer:   func(int) string { return `{"things":["a"],"hasMore":true}` },
			pages:    1,
			items:    1,
			hasMore:  true,
			lastPath: "/things?search=a",
		},
		"an empty numbered page does not end the list while there is more": {
			pageOf: numberedTicketLookupPage,
			answer: func(request int) string {
				if request == 1 {
					return `{"things":[],"hasMore":true}`
				}
				return `{"things":["a"],"hasMore":false}`
			},
			pages:    2,
			items:    1,
			hasMore:  false,
			lastPath: "/things?search=a&page=2&perPage=100",
		},
		"an empty cursor page does not end the list while there is more": {
			pageOf: cursorTicketLookupPage,
			answer: func(request int) string {
				if request == 1 {
					return `{"things":[],"hasMore":true,"nextCursor":"cursor-1"}`
				}
				return `{"things":["a"],"hasMore":false}`
			},
			pages:    2,
			items:    1,
			hasMore:  false,
			lastPath: "/things?search=a&after=cursor-1",
		},
		"empty pages without an end stop at the cap, and there is more": {
			pageOf:   numberedTicketLookupPage,
			answer:   func(int) string { return `{"things":[],"hasMore":true}` },
			pages:    3,
			items:    0,
			hasMore:  true,
			lastPath: "/things?search=a&page=3&perPage=100",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var requests []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.URL.RequestURI())
				_, _ = w.Write([]byte(tc.answer(len(requests))))
			}))
			defer server.Close()

			client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")
			items, hasMore, err := readTicketLookupPages[string](context.Background(), client, "/things?search=a", "things", tc.pageOf, 3)
			if err != nil {
				t.Fatal(err)
			}
			if len(requests) != tc.pages || len(items) != tc.items || hasMore != tc.hasMore || requests[len(requests)-1] != tc.lastPath {
				t.Errorf("got %d items, more %t, requests %v", len(items), hasMore, requests)
			}
		})
	}
}

func TestTicketLookupDataSource_ShowsTheReasonOfARefusedLookup(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"succeeded":false,"errors":[{"description":"No Jira access token found."}]}`))
	}))
	defer server.Close()

	lookup, ok := NewOutboundIntegrationJiraResourcesDataSource().(*lookupDataSource[JiraResourcesModel])
	if !ok {
		t.Fatal("unexpected type of the data source")
	}
	err := lookup.read(context.Background(), NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test"), &JiraResourcesModel{OutboundIntegrationId: types.StringValue(ticketLookupTestIntegrationId)})

	if err == nil || !strings.Contains(err.Error(), "No Jira access token found.") {
		t.Fatalf("expected the reason of All Quiet, got %v", err)
	}
}

func TestTicketLookupDataSources_ARefusalThatIsAnsweredWithSuccessIsAnError(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{"succeeded":false,"errors":[{"description":"The tool refused the stored token."},{"field":"repository","description":"Not found."}]}`))
	}))
	defer server.Close()
	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")
	id := types.StringValue(ticketLookupTestIntegrationId)

	_, _, pagedErr := readTicketLookupPages[map[string]any](context.Background(), client, ticketLookupPath(id, "github/repositories"), "repositories", numberedTicketLookupPage, ticketLookupMaximumPages)

	single, ok := NewOutboundIntegrationJiraResourcesDataSource().(*lookupDataSource[JiraResourcesModel])
	if !ok {
		t.Fatal("unexpected type of the data source")
	}
	singleErr := single.read(context.Background(), client, &JiraResourcesModel{OutboundIntegrationId: id})

	for name, err := range map[string]error{"paged lookup": pagedErr, "lookup without pages": singleErr} {
		if err == nil || !strings.Contains(err.Error(), "The tool refused the stored token.") || !strings.Contains(err.Error(), "repository: Not found.") {
			t.Errorf("%s: expected the reasons of All Quiet, got %v", name, err)
		}
	}
	if requests != 2 {
		t.Errorf("expected no further page after the refusal, got %d requests", requests)
	}
}

func TestReadJSON_AnAnswerWithoutAFailedEnvelopeIsRead(t *testing.T) {
	answers := map[string]string{
		"an object without succeeded": `{"name":"kept"}`,
		"succeeded is true":           `{"succeeded":true,"name":"kept"}`,
		"succeeded is no boolean":     `{"succeeded":"no","name":"kept"}`,
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(answer))
			}))
			defer server.Close()

			read, err := getJSON[struct {
				Name string `json:"name"`
			}](context.Background(), NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test"), "/anything")

			if err != nil || read.Name != "kept" {
				t.Fatalf("expected the answer to be read, got %+v and %v", read, err)
			}
		})
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"succeeded":false}]`))
	}))
	defer server.Close()
	list, err := getJSON[[]map[string]bool](context.Background(), NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test"), "/anything")
	if err != nil || len(*list) != 1 {
		t.Fatalf("expected a list to be read as it is, got %v and %v", list, err)
	}
}

func testAccTicketLookupConfig(integrationType string, lookups string) string {
	return fmt.Sprintf(`
resource "allquiet_team" "test" {
  display_name = "Ticket lookups"
}

resource "allquiet_outbound_integration" "test" {
  display_name = "Ticket lookups (%[1]s)"
  team_id      = allquiet_team.test.id
  type         = %[1]q
}
%[2]s`, integrationType, lookups)
}

func testAccTicketLookupIsRefused(t *testing.T, integrationType string, reason string, lookups ...string) {
	t.Helper()
	steps := make([]resource.TestStep, 0, len(lookups))
	for _, lookup := range lookups {
		steps = append(steps, resource.TestStep{
			Config:      testAccTicketLookupConfig(integrationType, lookup),
			ExpectError: regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(reason), " ", `\s+`)),
		})
	}
	testAccSteps(t, steps...)
}

func TestAccJiraLookupDataSources_AnIntegrationThatIsNotConnectedIsRefusedWithTheReason(t *testing.T) {
	testAccTicketLookupIsRefused(t, "Jira", "No Jira access token found.",
		`data "allquiet_outbound_integration_jira_resources" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`,
		`data "allquiet_outbound_integration_jira_projects" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  cloud_id                = "cloud-1"
  search                  = "shop"
}`,
		`data "allquiet_outbound_integration_jira_labels" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  cloud_id                = "cloud-1"
}`,
		`data "allquiet_outbound_integration_jira_create_meta" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  cloud_id                = "cloud-1"
  project_id              = "10000"
  issue_type_id           = "10001"
}`,
		`data "allquiet_outbound_integration_jira_options" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  cloud_id                = "cloud-1"
  project_id              = "10000"
}`)
}

func TestAccLinearLookupDataSources_AnIntegrationThatIsNotConnectedIsRefusedWithTheReason(t *testing.T) {
	testAccTicketLookupIsRefused(t, "Linear", "No Linear access token found.",
		`data "allquiet_outbound_integration_linear_options" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`,
		`data "allquiet_outbound_integration_linear_teams" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`,
		`data "allquiet_outbound_integration_linear_projects" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  team_id                 = "team-1"
}`,
		`data "allquiet_outbound_integration_linear_labels" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  team_id                 = "team-1"
  search                  = "bug"
}`)
}

func TestAccGitHubLookupDataSources_AnIntegrationThatIsNotConnectedIsRefusedWithTheReason(t *testing.T) {
	testAccTicketLookupIsRefused(t, "GitHub", "Install the GitHub App for this integration",
		`data "allquiet_outbound_integration_github_repositories" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`,
		`data "allquiet_outbound_integration_github_labels" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  repository_full_name    = "example/repository"
}`)
}

func TestAccGitLabLookupDataSources_AnIntegrationThatIsNotConnectedIsRefusedWithTheReason(t *testing.T) {
	testAccTicketLookupIsRefused(t, "GitLab", "No GitLab access token found.",
		`data "allquiet_outbound_integration_gitlab_projects" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`,
		`data "allquiet_outbound_integration_gitlab_labels" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  project_id              = 42
}`)
}

func TestAccSalesforceLookupDataSources_AnIntegrationThatIsNotConnectedIsRefusedWithTheReason(t *testing.T) {
	testAccTicketLookupIsRefused(t, "Salesforce", "No Salesforce access token found.",
		`data "allquiet_outbound_integration_salesforce_record_types" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`,
		`data "allquiet_outbound_integration_salesforce_queues" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
  search                  = "support"
}`,
		`data "allquiet_outbound_integration_salesforce_options" "test" {
  outbound_integration_id = allquiet_outbound_integration.test.id
}`)
}
