package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDataSources_FindWhatTheResourcesManage(t *testing.T) {
	// The brackets show that the name is compared as text and not as a pattern.
	name := "Lookup (" + uuid.New().String() + ")"
	resources := `
resource "allquiet_team" "test" {
  display_name = "` + name + `"
}

resource "allquiet_integration" "test" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Webhook"
  labels       = ["shop"]
}

resource "allquiet_integration" "similar" {
  display_name = "` + name + ` too"
  team_id      = allquiet_team.test.id
  type         = "Webhook"
}

resource "allquiet_outbound_integration" "test" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  type         = "Webhook"

  webhook_settings = {
    template       = jsonencode({ method = "POST", url = "https://hooks.example/{{id}}" })
    model          = jsonencode({ id = "81cd20be-5837-4dd8-a951-2207a025a231", title = "Disk full" })
    signing_method = "HMAC_SHA256_AllQuiet"
    signing_secret = "EXAMPLE_SECRET_SIGNING"
  }
}

resource "allquiet_routing" "test" {
  display_name = "` + name + `"
  team_id      = allquiet_team.test.id
  rules = [{
    conditions = { statuses = ["Open"] }
    actions    = { discard = true }
  }]
}

resource "allquiet_service" "test" {
  display_name       = "` + name + `"
  public_title       = "Shop"
  public_description = "The shop"
}

resource "allquiet_status_page" "test" {
  display_name       = "` + name + `"
  public_title       = "Shop status"
  public_description = "The shop"
  history_in_days    = 30
  slug               = "lookup-` + uuid.New().String() + `"
  disable_public_subscription = true
  services           = [allquiet_service.test.id]
}

resource "allquiet_team_escalations" "test" {
  team_id = allquiet_team.test.id
  escalation_tiers = [{
    schedules = [{ rotations = [{ members = [] }] }]
  }]
}
`
	kinds := []string{"integration", "outbound_integration", "routing", "service", "status_page"}

	lookups := ""
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr("data.allquiet_integration.by_id", "labels.0", "shop"),
		resource.TestCheckResourceAttrPair("data.allquiet_integration.by_id", "webhook_url", "allquiet_integration.test", "webhook_url"),
		resource.TestCheckResourceAttr("data.allquiet_outbound_integration.by_id", "type", "Webhook"),
		resource.TestCheckResourceAttrPair("data.allquiet_outbound_integration.by_id", "webhook_settings.template", "allquiet_outbound_integration.test", "webhook_settings.template"),
		resource.TestCheckResourceAttr("data.allquiet_outbound_integration.by_id", "webhook_settings.signing_method", "HMAC_SHA256_AllQuiet"),
		resource.TestCheckNoResourceAttr("data.allquiet_outbound_integration.by_id", "webhook_settings.signing_secret"),
		resource.TestCheckResourceAttrPair("data.allquiet_outbound_integration.by_id", "has_valid_configuration", "allquiet_outbound_integration.test", "has_valid_configuration"),
		resource.TestCheckResourceAttr("data.allquiet_routing.by_id", "rules.0.conditions.statuses.0", "Open"),
		resource.TestCheckResourceAttr("data.allquiet_routing.by_id", "rules.0.actions.discard", "true"),
		resource.TestCheckResourceAttr("data.allquiet_service.by_id", "public_title", "Shop"),
		resource.TestCheckResourceAttrPair("data.allquiet_status_page.by_id", "services.0", "allquiet_service.test", "id"),
		resource.TestCheckResourceAttrPair("data.allquiet_team_escalations.test", "id", "allquiet_team_escalations.test", "id"),
		resource.TestCheckResourceAttr("data.allquiet_team_escalations.test", "escalation_tiers.#", "1"),
	}
	for _, kind := range kinds {
		managed := "allquiet_" + kind + ".test"
		lookups += `
data "allquiet_` + kind + `" "by_id" {
  id = ` + managed + `.id
}

data "allquiet_` + kind + `" "by_name" {
  display_name = ` + managed + `.display_name
}
`
		checks = append(checks,
			resource.TestCheckResourceAttr("data.allquiet_"+kind+".by_id", "display_name", name),
			resource.TestCheckResourceAttrPair("data.allquiet_"+kind+".by_name", "id", managed, "id"),
		)
	}
	lookups += `
data "allquiet_team_escalations" "test" {
  team_id = allquiet_team_escalations.test.team_id
}
`

	testAccSteps(t, resource.TestStep{Config: resources + lookups, Check: resource.ComposeAggregateTestCheckFunc(checks...)})
}

func TestAccDataSources_AnAmbiguousNameNeedsTheTeam(t *testing.T) {
	name := "Ambiguous " + uuid.New().String()
	config := func(narrowed string) string {
		return `
resource "allquiet_team" "test" {
  count        = 2
  display_name = "Ambiguous ${count.index}"
}

resource "allquiet_integration" "test" {
  count        = 2
  display_name = "` + name + `"
  team_id      = allquiet_team.test[count.index].id
  type         = "Webhook"
}

data "allquiet_integration" "test" {
  display_name = allquiet_integration.test[1].display_name
  ` + narrowed + `
  depends_on = [allquiet_integration.test]
}
`
	}
	testAccSteps(t,
		resource.TestStep{Config: config(""), ExpectError: regexp.MustCompile(`(?s)more\s+than\s+one`)},
		resource.TestStep{
			Config: config(`team_id = allquiet_team.test[1].id`),
			Check:  resource.TestCheckResourceAttrPair("data.allquiet_integration.test", "id", "allquiet_integration.test.1", "id"),
		},
	)
}

func TestAccDataSources_FactsAboutAllQuietAndTheKey(t *testing.T) {
	testAccSteps(t, resource.TestStep{
		Config: `
data "allquiet_integration_types" "test" {}
data "allquiet_outbound_integration_types" "test" {}
data "allquiet_time_zones" "test" {}
data "allquiet_ip_addresses" "test" {}
data "allquiet_api_key" "test" {}

output "webhook" {
  value = one([for type in data.allquiet_integration_types.test.types : type.display_name if type.id == "Webhook"])
}

output "slack" {
  value = one([for type in data.allquiet_outbound_integration_types.test.types : type.connection_method if type.id == "Slack"])
}

output "berlin" {
  value = contains(data.allquiet_time_zones.test.time_zones[*].id, "Europe/Berlin")
}

output "routing" {
  value = contains(one([for scope in data.allquiet_api_key.test.permissions : scope.permissions if scope.resource == "routings"]), "create")
}
`,
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckOutput("webhook", "Webhook"),
			resource.TestCheckOutput("slack", "OAuth"),
			resource.TestCheckOutput("berlin", "true"),
			resource.TestCheckOutput("routing", "true"),
			resource.TestCheckResourceAttrSet("data.allquiet_ip_addresses.test", "ip_addresses.0"),
			resource.TestCheckResourceAttrSet("data.allquiet_api_key.test", "organizations.0.id"),
			resource.TestCheckResourceAttr("data.allquiet_api_key.test", "has_organization_wide_team_access", "true"),
		),
	})
}

func TestAccDataSources_TeamAndUserSettings(t *testing.T) {
	suffix := uuid.New().String()
	testAccSteps(t, resource.TestStep{
		Config: `
resource "allquiet_team" "test" {
  display_name = "Settings ` + suffix + `"
  time_zone_id = "Europe/Berlin"
  labels       = ["shop"]
  incident_engagement_report_settings = { day_of_week = "mon", time = "09:00" }
  calendar_publishing_settings        = { is_published = true }
}

resource "allquiet_user" "test" {
  display_name = "Settings"
  email        = "acceptance-tests+settings+` + suffix + `@allquiet.app"
  time_zone_id = "Europe/Berlin"
}

data "allquiet_team" "test" {
  display_name = allquiet_team.test.display_name
}

data "allquiet_teams" "test" {
  display_name = allquiet_team.test.display_name
}

data "allquiet_user" "test" {
  email = allquiet_user.test.email
}

data "allquiet_users" "test" {
  email = allquiet_user.test.email
}
`,
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("data.allquiet_team.test", "time_zone_id", "Europe/Berlin"),
			resource.TestCheckResourceAttr("data.allquiet_team.test", "labels.0", "shop"),
			resource.TestCheckResourceAttr("data.allquiet_team.test", "incident_engagement_report_settings.day_of_week", "mon"),
			resource.TestCheckResourceAttr("data.allquiet_team.test", "calendar_publishing_settings.is_published", "true"),
			resource.TestCheckResourceAttr("data.allquiet_teams.test", "teams.0.time_zone_id", "Europe/Berlin"),
			resource.TestCheckResourceAttr("data.allquiet_teams.test", "teams.0.labels.0", "shop"),
			resource.TestCheckResourceAttr("data.allquiet_teams.test", "teams.0.incident_engagement_report_settings.time", "09:00"),
			resource.TestCheckResourceAttr("data.allquiet_user.test", "time_zone_id", "Europe/Berlin"),
			resource.TestCheckResourceAttr("data.allquiet_users.test", "users.0.time_zone_id", "Europe/Berlin"),
		),
	})
}

func TestListAllReadsEveryPage(t *testing.T) {
	var offsets []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		offsets = append(offsets, offset)
		answer := `{"items":["a","b"],"hasMore":true}`
		if offset == "2" {
			answer = `{"items":["c"],"hasMore":false}`
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()

	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")
	items, err := listAll[string](context.Background(), client, "/things", "items")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[2] != "c" || len(offsets) != 2 {
		t.Fatalf("unexpected items %v with offsets %v", items, offsets)
	}
}

func TestListAll_ReadsOnAfterAnEmptyPageWhileThereIsMore(t *testing.T) {
	var offsets []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		offset := r.URL.Query().Get("offset")
		offsets = append(offsets, offset)
		answer := `{"items":[],"hasMore":true}`
		switch offset {
		case "0":
			answer = `{"items":["a","b"],"hasMore":true}`
		case "102":
			answer = `{"items":["c"],"hasMore":false}`
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()

	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")
	items, err := listAll[string](context.Background(), client, "/things", "items")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[2] != "c" || strings.Join(offsets, ",") != "0,2,102" {
		t.Fatalf("unexpected items %v with offsets %v", items, offsets)
	}
}

func TestListAll_AListThatNeverEndsIsAnErrorAndNotAShorterList(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{"items":[],"hasMore":true}`))
	}))
	defer server.Close()

	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")
	items, err := listPages[string](context.Background(), client, "/things", "items", 5)
	if err == nil || !strings.Contains(err.Error(), "still has more") {
		t.Fatalf("expected an error that says there is more, got %v with %d items", err, len(items))
	}
	if requests != 5 {
		t.Fatalf("expected 5 requests, got %d", requests)
	}
}

func TestDataSourceSchemasAreValid(t *testing.T) {
	for _, create := range (&AllQuietProvider{}).DataSources(context.Background()) {
		source := create()
		var metadata datasource.MetadataResponse
		source.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "allquiet"}, &metadata)
		var schema datasource.SchemaResponse
		source.Schema(context.Background(), datasource.SchemaRequest{}, &schema)
		if diagnostics := schema.Schema.ValidateImplementation(context.Background()); diagnostics.HasError() {
			t.Errorf("%s: %v", metadata.TypeName, diagnostics)
		}
	}
}

func TestUserDataSourceReturnsThePhoneNumber(t *testing.T) {
	phoneNumber := "+12035479055"
	var data UserDataSourceModel
	mapUserResponseToDataSourceModel(&userDataSourceResponse{PhoneNumber: &phoneNumber}, &data)
	if data.PhoneNumber.ValueString() != phoneNumber || !data.TimeZoneId.IsNull() {
		t.Fatalf("unexpected phone number %s and time zone %s", data.PhoneNumber, data.TimeZoneId)
	}
}
