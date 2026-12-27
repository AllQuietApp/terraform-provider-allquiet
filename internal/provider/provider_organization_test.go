package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestOrganizationIdIsSentWithEveryRequest(t *testing.T) {
	var received []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = append(received, r.Method+" "+r.URL.RequestURI())
	}))
	defer server.Close()

	const organizationId = "11111111-1111-1111-1111-111111111111"
	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")
	client.OrganizationId = organizationId

	send := func(resp *http.Response, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	ctx := context.Background()
	send(client.post(ctx, "/team", map[string]string{}))
	send(client.put(ctx, "/team/1", map[string]string{}))
	send(client.get(ctx, "/service/search?displayName=a+b"))
	send(client.delete(ctx, "/team/1"))
	send(client.get(ctx, "/organization-membership/search?OrganizationId=2&userId=3"))
	audioFile := filepath.Join(t.TempDir(), "greeting.mp3")
	if err := os.WriteFile(audioFile, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _ = client.UploadCallRoutingMedia(ctx, "1", "greeting", audioFile)
	client.OrganizationId = ""
	send(client.get(ctx, "/team/1"))

	expected := []string{
		"POST /team?organizationId=" + organizationId,
		"PUT /team/1?organizationId=" + organizationId,
		"GET /service/search?displayName=a+b&organizationId=" + organizationId,
		"DELETE /team/1?organizationId=" + organizationId,
		"GET /organization-membership/search?OrganizationId=2&userId=3",
		"POST /inbound-integration/1/call-routing-media/greeting?organizationId=" + organizationId,
		"GET /team/1",
	}
	for i, want := range expected {
		if received[i] != want {
			t.Errorf("request %d: expected %q, got %q", i, want, received[i])
		}
	}
}

// Uses an API key of a root organization that has at least one sub-organization.
// Such a key needs an organization id for every write, so the other tests cannot share it.
func testAccUseRootOrganizationKey(t *testing.T) string {
	t.Helper()
	key := os.Getenv("ALLQUIET_ROOT_ORGANIZATION_API_KEY")
	if key == "" {
		t.Skip("ALLQUIET_ROOT_ORGANIZATION_API_KEY is not set")
	}
	t.Setenv("ALLQUIET_API_KEY", key)
	return key
}

func TestAccProvider_OrganizationIdSelectsTheOrganizationOfTheKey(t *testing.T) {
	key := testAccUseRootOrganizationKey(t)
	type organizationList struct {
		Items []organizationResponse `json:"items"`
	}
	client := testAccClient(key, testAccEndpoint())
	organizations, err := getJSON[organizationList](context.Background(), client, "/organizations")
	if err != nil {
		t.Fatal(err)
	}
	if len(organizations.Items) < 2 {
		t.Fatalf("the key has %d organizations, the test needs two", len(organizations.Items))
	}
	// Other tests create and delete sub-organizations with this key, possibly at the same time.
	rootOrganizationId := ""
	for _, organization := range organizations.Items {
		if organization.RootOrganizationId == nil {
			rootOrganizationId = organization.Id
		}
	}
	if rootOrganizationId == "" {
		t.Fatal("the key has no root organization")
	}

	config := func(organizationId string) string {
		return `
provider "allquiet" {` + organizationId + `
}

resource "allquiet_team" "test" {
  display_name = "Organization of the provider ` + uuid.New().String() + `"
}
`
	}

	testAccSteps(t,
		resource.TestStep{Config: config(""), ExpectError: regexp.MustCompile(`organizationId`)},
		resource.TestStep{Config: config(`
  organization_id = "not-an-id"`), ExpectError: regexp.MustCompile(`(?s)organization_id.*must\s+be\s+a\s+valid`)},
		resource.TestStep{
			Config: config(`
  organization_id = "` + rootOrganizationId + `"`),
			Check: resource.TestCheckResourceAttrSet("allquiet_team.test", "id"),
		},
	)
}

func TestAccProvider_OrganizationIdFromTheEnvironment(t *testing.T) {
	t.Setenv("ALLQUIET_ORGANIZATION_ID", uuid.New().String())
	testAccSteps(t,
		resource.TestStep{Config: testAccCatchUpTeam, ExpectError: regexp.MustCompile(`(?i)organization`)},
	)
}
