package provider

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func stringSet(values ...string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}

func stringMap(values map[string]string) types.Map {
	elements := map[string]attr.Value{}
	for key, value := range values {
		elements[key] = types.StringValue(value)
	}
	return types.MapValueMust(types.StringType, elements)
}

func pointerTo[T any](value T) *T { return &value }

func answerOf(status int, body string) *http.Response {
	request := &http.Request{Method: http.MethodGet, URL: &url.URL{Path: "/organizations/one/scim"}, Header: http.Header{}}
	request.Header.Set("X-Api-Key", "EXAMPLE_SECRET_key_of_the_provider")
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: request}
}

func TestSetupKey_ARefusedKeyGetsADiagnosticThatNamesTheOneThatIsNeeded(t *testing.T) {
	_, err := setupJSON[struct{}](answerOf(http.StatusForbidden, `{"succeeded":false,"errors":[{"description":"Forbidden"}]}`), nil)
	if !errors.Is(err, errSetupKeyNeeded) {
		t.Fatalf("a 403 must ask for a key of the organization, got %v", err)
	}

	var diagnostics diag.Diagnostics
	addSetupError(&diagnostics, "Not read", err)
	detail := diagnostics[0].Detail()
	for _, expected := range []string{"API key of the organization itself", "not restricted to teams", "403", "Forbidden"} {
		if !strings.Contains(detail, expected) {
			t.Errorf("the detail lacks %q: %s", expected, detail)
		}
	}
	if strings.Contains(detail, "EXAMPLE_SECRET") || strings.Contains(detail, "personal access token") {
		t.Errorf("neither the key nor a guess about its kind belongs into the diagnostic: %s", detail)
	}
}

func TestSetupKey_ARefusedPersonalAccessTokenIsNamedFromTheAnswerOfAllQuiet(t *testing.T) {
	_, err := setupJSON[struct{}](answerOf(http.StatusForbidden, `{"succeeded":false,"errors":[{"description":"Personal access tokens cannot set the provision flag."}]}`), nil)

	var diagnostics diag.Diagnostics
	addSetupError(&diagnostics, "Not read", err)
	if detail := diagnostics[0].Detail(); !strings.Contains(detail, "The key of this provider is a personal access token") {
		t.Errorf("detail: %s", detail)
	}
}

func TestSetupKey_AnotherRefusalKeepsTheAnswerOfAllQuiet(t *testing.T) {
	_, err := setupJSON[struct{}](answerOf(http.StatusBadRequest, `{"succeeded":false,"errors":[{"description":"Not like this"}]}`), nil)
	if err == nil || errors.Is(err, errSetupKeyNeeded) {
		t.Fatalf("a 400 is no refused key: %v", err)
	}

	var diagnostics diag.Diagnostics
	addSetupError(&diagnostics, "Not written", err)
	if detail := diagnostics[0].Detail(); !strings.Contains(detail, "Not like this") || strings.Contains(detail, "API key of the organization") {
		t.Errorf("detail: %s", detail)
	}
}
