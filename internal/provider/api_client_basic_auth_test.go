package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAccClient_SendsTheLoginOfAProtectedEnvironment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		username, password, _ := request.BasicAuth()
		if username != "qa" || password != "EXAMPLE_SECRET_login" || request.Header.Get("X-Authorization") != "EXAMPLE_SECRET_key" {
			writer.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("ALLQUIET_BASIC_AUTH", "qa:EXAMPLE_SECRET_login")

	response, err := testAccClient("EXAMPLE_SECRET_key", server.URL).get(context.Background(), "/team")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("the login or the API key is missing: %d", response.StatusCode)
	}
}

func TestBasicAuthFromEnvironment(t *testing.T) {
	cases := map[string]*BasicAuth{
		"":                          nil,
		"qa":                        nil,
		"qa:":                       nil,
		":EXAMPLE_SECRET_login":     nil,
		"qa:EXAMPLE_SECRET_login":   {Username: "qa", Password: "EXAMPLE_SECRET_login"},
		"qa:EXAMPLE_SECRET:with:it": {Username: "qa", Password: "EXAMPLE_SECRET:with:it"},
	}
	for value, expected := range cases {
		t.Run(value, func(t *testing.T) {
			t.Setenv("ALLQUIET_BASIC_AUTH", value)
			actual := basicAuthFromEnvironment()
			if (actual == nil) != (expected == nil) || (actual != nil && *actual != *expected) {
				t.Fatalf("unexpected login for %q", value)
			}
		})
	}
}

func TestAccEndpoint_IsTheDefaultOfTheProviderWhenNoneIsSet(t *testing.T) {
	t.Setenv("ALLQUIET_ENDPOINT", "")
	if testAccEndpoint() != defaultEndpoint("") {
		t.Fatalf("an acceptance test without ALLQUIET_ENDPOINT must use the endpoint the provider uses")
	}
	t.Setenv("ALLQUIET_ENDPOINT", "http://127.0.0.1:1/api/public/v1")
	if testAccEndpoint() != "http://127.0.0.1:1/api/public/v1" {
		t.Fatalf("ALLQUIET_ENDPOINT is not used")
	}
}
