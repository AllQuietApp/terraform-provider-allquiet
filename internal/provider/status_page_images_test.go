package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const fakeStatusPageId = "11111111-1111-1111-1111-111111111111"

// fakeStatusPageAPI keeps one status page in memory, so that a test can change it like somebody in the web app would.
type fakeStatusPageAPI struct {
	sync.Mutex
	page     map[string]any
	requests []string
	uploads  int
	verified int
	// older is an API that knows neither images nor the DNS records of a custom host.
	older bool
	// activeAfter is the number of checks after which the custom host is active.
	activeAfter int
	// moreCertificateValues are listed as further records under the name of the first one.
	moreCertificateValues []string
	refuseImages          string
}

var imageProperties = map[string]string{"logo": "publicLogoUrl", "logo-dark-mode": "publicLogoDarkModeUrl", "favicon": "publicFaviconUrl"}

func (f *fakeStatusPageAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()

	route := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/status-page"), "/"+fakeStatusPageId)
	f.requests = append(f.requests, r.Method+" "+route)
	image := strings.TrimPrefix(route, "/")

	switch {
	case r.Method == http.MethodPost && route == "":
		f.page = map[string]any{"id": fakeStatusPageId}
		f.store(r.Body)
	case f.page == nil:
		w.WriteHeader(http.StatusNotFound)
		return
	case r.Method == http.MethodPut && route == "":
		f.store(r.Body)
	case r.Method == http.MethodDelete && route == "":
		f.page = nil
		w.WriteHeader(http.StatusNoContent)
		return
	case r.Method == http.MethodGet && route == "":
	case f.older:
		w.WriteHeader(http.StatusNotFound)
		return
	case r.Method == http.MethodPost && route == "/custom-host/verify":
		f.verified++
		f.describeHost()
	case r.Method == http.MethodPut && imageProperties[image] != "":
		if f.refuseImages != "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, `{"succeeded":false,"errors":[{"field":"","description":%q}]}`, f.refuseImages)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		content, _ := io.ReadAll(file)
		f.uploads++
		f.page[imageProperties[image]] = fmt.Sprintf("https://media.example.com/%d-%s", f.uploads, content)
	case r.Method == http.MethodDelete && imageProperties[image] != "":
		f.page[imageProperties[image]] = nil
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	_ = json.NewEncoder(w).Encode(f.page)
}

func (f *fakeStatusPageAPI) store(body io.Reader) {
	previousHost := f.host()
	previousSettings := f.page["customHostSettings"]
	_ = json.NewDecoder(body).Decode(&f.page)
	if !f.older {
		f.page["organizationId"] = "22222222-2222-2222-2222-222222222222"
	}
	if f.host() == "" {
		return
	}
	if f.host() == previousHost {
		f.page["customHostSettings"] = previousSettings
		return
	}
	f.verified = 0
	f.describeHost()
}

func (f *fakeStatusPageAPI) host() string {
	settings, _ := f.page["customHostSettings"].(map[string]any)
	host, _ := settings["host"].(string)
	return host
}

// describeHost lists the records like All Quiet does: the certificate's after the first check, and only the CNAME record
// once the host is active.
func (f *fakeStatusPageAPI) describeHost() {
	host := f.host()
	settings := map[string]any{"host": host}
	f.page["customHostSettings"] = settings
	if f.older {
		return
	}
	record := func(kind, name, value, purpose string) map[string]any {
		return map[string]any{"type": kind, "name": name, "value": value, "purpose": purpose}
	}
	records := []any{record("CNAME", host, "pages.example.com", "Routing")}
	status := "Active"
	if f.activeAfter == 0 || f.verified < f.activeAfter {
		status = "Pending"
		records = append(records, record("TXT", "_owner."+host, "owner", "OwnershipVerification"))
		if f.verified > 0 {
			for _, value := range append([]string{"certificate"}, f.moreCertificateValues...) {
				records = append(records, record("TXT", "_acme."+host, value, "SslValidation"))
			}
		}
	}
	settings["status"] = status
	settings["cnameTarget"] = "pages.example.com"
	settings["dnsRecords"] = records
}

func (f *fakeStatusPageAPI) change(change func(page map[string]any)) func() {
	return func() {
		f.Lock()
		defer f.Unlock()
		change(f.page)
	}
}

func (f *fakeStatusPageAPI) count(request string) int {
	f.Lock()
	defer f.Unlock()
	count := 0
	for _, received := range f.requests {
		if received == request {
			count++
		}
	}
	return count
}

func (f *fakeStatusPageAPI) expectRequests(request string, want int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if got := f.count(request); got != want {
			return fmt.Errorf("%q was sent %d times, want %d", request, got, want)
		}
		return nil
	}
}

func startFakeStatusPageAPI(t *testing.T, fake *fakeStatusPageAPI) {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	t.Setenv("ALLQUIET_ENDPOINT", server.URL)
	t.Setenv("ALLQUIET_API_KEY", "EXAMPLE_SECRET_key")
	t.Setenv("ALLQUIET_ORGANIZATION_ID", "")

	pause := customHostCheckPause
	customHostCheckPause = time.Millisecond
	t.Cleanup(func() { customHostCheckPause = pause })
}

func fakeSteps(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Steps: steps})
}

func fakeStatusPageConfig(more string) string {
	return fmt.Sprintf(`
resource "allquiet_status_page" "test" {
  display_name                = "Page"
  public_title                = "Page"
  history_in_days             = 30
  disable_public_subscription = false
  %s
}
`, more)
}

func writeImage(t *testing.T, content string) (string, func(string)) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "logo.png")
	write := func(content string) {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(content)
	return file, write
}

const statusPageAddress = "allquiet_status_page.test"

func planAction(action plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(statusPageAddress, action)}}
}

func TestStatusPageImages_AreUploadedOnceAndAgainWhenTheFileChanges(t *testing.T) {
	fake := &fakeStatusPageAPI{}
	startFakeStatusPageAPI(t, fake)
	file, write := writeImage(t, "one")
	images := fmt.Sprintf(`
  slug           = "page"
  logo           = { source = %[1]q }
  logo_dark_mode = { source = %[1]q }
  favicon        = { source = %[1]q }`, file)

	fakeSteps(t,
		resource.TestStep{
			Config: fakeStatusPageConfig(images),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(statusPageAddress, "logo.url", "https://media.example.com/1-one"),
				resource.TestCheckResourceAttr(statusPageAddress, "logo_dark_mode.url", "https://media.example.com/2-one"),
				resource.TestCheckResourceAttr(statusPageAddress, "favicon.url", "https://media.example.com/3-one"),
				resource.TestCheckResourceAttrSet(statusPageAddress, "logo.source_hash"),
			),
		},
		resource.TestStep{
			Config:           fakeStatusPageConfig(images + "\n  public_description = \"Changed\""),
			ConfigPlanChecks: planAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(statusPageAddress, "logo.url", "https://media.example.com/1-one"),
				fake.expectRequests("PUT /logo", 1),
			),
		},
		resource.TestStep{
			PreConfig:        func() { write("two") },
			Config:           fakeStatusPageConfig(images + "\n  public_description = \"Changed\""),
			ConfigPlanChecks: planAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(statusPageAddress, "logo.url", "https://media.example.com/4-two"),
				resource.TestCheckResourceAttr(statusPageAddress, "favicon.url", "https://media.example.com/6-two"),
			),
		},
	)
}

func TestStatusPageImages_AnImageReplacedInTheWebAppIsUploadedAgain(t *testing.T) {
	for name, outside := range map[string]any{"replaced": "https://media.example.com/outside", "removed": nil} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeStatusPageAPI{}
			startFakeStatusPageAPI(t, fake)
			file, _ := writeImage(t, "one")
			config := fakeStatusPageConfig(fmt.Sprintf("slug = \"page\"\n  logo = { source = %q }", file))

			fakeSteps(t,
				resource.TestStep{Config: config},
				resource.TestStep{
					PreConfig:        fake.change(func(page map[string]any) { page["publicLogoUrl"] = outside }),
					Config:           config,
					ConfigPlanChecks: planAction(plancheck.ResourceActionUpdate),
					Check:            resource.TestCheckResourceAttr(statusPageAddress, "logo.url", "https://media.example.com/2-one"),
				},
			)
		})
	}
}

func TestStatusPageImages_RemovingTheArgumentRemovesTheImageThatTerraformUploaded(t *testing.T) {
	fake := &fakeStatusPageAPI{}
	startFakeStatusPageAPI(t, fake)
	file, _ := writeImage(t, "one")

	fakeSteps(t,
		resource.TestStep{Config: fakeStatusPageConfig(fmt.Sprintf("slug = \"page\"\n  logo = { source = %q }", file))},
		resource.TestStep{
			Config:           fakeStatusPageConfig(`slug = "page"`),
			ConfigPlanChecks: planAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(statusPageAddress, "logo.url"),
				fake.expectRequests("DELETE /logo", 1),
				fake.expectRequests("DELETE /favicon", 0),
			),
		},
	)
}

func TestStatusPageImages_AnImageThatWasNeverConfiguredIsLeftAlone(t *testing.T) {
	fake := &fakeStatusPageAPI{}
	startFakeStatusPageAPI(t, fake)

	fakeSteps(t,
		resource.TestStep{Config: fakeStatusPageConfig(`slug = "page"`)},
		resource.TestStep{
			PreConfig:        fake.change(func(page map[string]any) { page["publicLogoUrl"] = "https://media.example.com/web-app" }),
			Config:           fakeStatusPageConfig(`slug = "page"`),
			ConfigPlanChecks: planAction(plancheck.ResourceActionNoop),
		},
		resource.TestStep{
			Config: fakeStatusPageConfig("slug = \"page\"\n  public_description = \"Changed\""),
			Check:  fake.expectRequests("DELETE /logo", 0),
		},
	)
}

func TestStatusPageImages_ARefusedImageIsReportedAndTriedAgain(t *testing.T) {
	fake := &fakeStatusPageAPI{}
	startFakeStatusPageAPI(t, fake)
	file, _ := writeImage(t, "one")
	withLogo := fakeStatusPageConfig(fmt.Sprintf("slug = \"page\"\n  logo = { source = %q }", file))

	fakeSteps(t,
		resource.TestStep{Config: fakeStatusPageConfig(`slug = "page"`)},
		resource.TestStep{
			PreConfig:   func() { fake.refuseImages = "Logo must be at least 16x16 pixels" },
			Config:      withLogo,
			ExpectError: regexp.MustCompile("Logo must be at least 16x16 pixels"),
		},
		resource.TestStep{
			PreConfig:        func() { fake.refuseImages = "" },
			Config:           withLogo,
			ConfigPlanChecks: planAction(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttr(statusPageAddress, "logo.url", "https://media.example.com/1-one"),
		},
	)
}

func TestStatusPageImages_AFileThatCannotBeReadFailsThePlan(t *testing.T) {
	fake := &fakeStatusPageAPI{}
	startFakeStatusPageAPI(t, fake)

	fakeSteps(t, resource.TestStep{
		Config:      fakeStatusPageConfig("slug = \"page\"\n  logo = { source = \"/does/not/exist.png\" }"),
		ExpectError: regexp.MustCompile("Unable to read the image"),
	})
	if fake.count("POST ") != 0 {
		t.Fatal("the status page was created although the image cannot be read")
	}
}

func TestStatusPageImages_AnOlderAPIIsNamedInTheError(t *testing.T) {
	fake := &fakeStatusPageAPI{older: true}
	startFakeStatusPageAPI(t, fake)
	file, _ := writeImage(t, "one")

	fakeSteps(t,
		resource.TestStep{Config: fakeStatusPageConfig(`slug = "page"`)},
		resource.TestStep{
			Config:      fakeStatusPageConfig(fmt.Sprintf("slug = \"page\"\n  logo = { source = %q }", file)),
			ExpectError: regexp.MustCompile("does not support images of a status page yet"),
		},
	)
}

func TestStatusPageImages_TheDataSourceShowsWhatIsStored(t *testing.T) {
	fake := &fakeStatusPageAPI{}
	startFakeStatusPageAPI(t, fake)
	config := fakeStatusPageConfig(`slug = "page"`)

	fakeSteps(t,
		resource.TestStep{Config: config},
		resource.TestStep{
			PreConfig: fake.change(func(page map[string]any) { page["publicLogoUrl"] = "https://media.example.com/web-app" }),
			Config:    config + fmt.Sprintf("data \"allquiet_status_page\" \"test\" { id = %q }", fakeStatusPageId),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.allquiet_status_page.test", "logo.url", "https://media.example.com/web-app"),
				resource.TestCheckNoResourceAttr("data.allquiet_status_page.test", "favicon.url"),
				resource.TestCheckNoResourceAttr(statusPageAddress, "logo.url"),
			),
		},
	)
}

func TestUploadStatusPageImage_SendsTheOrganizationAndOneKey(t *testing.T) {
	var uri string
	var keys []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uri, keys = r.Method+" "+r.URL.RequestURI(), r.Header.Values("X-Authorization")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	client := NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")
	client.OrganizationId = fakeStatusPageId

	if _, err := client.UploadStatusPageImage(context.Background(), "1", "logo", "logo.png", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if uri != "PUT /status-page/1/logo?organizationId="+fakeStatusPageId || len(keys) != 1 {
		t.Fatalf("unexpected request %q with %d keys", uri, len(keys))
	}
}
