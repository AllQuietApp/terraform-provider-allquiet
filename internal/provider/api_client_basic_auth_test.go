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
	t.Setenv("ALLQUIET_BASIC_AUTH_USERNAME", "qa")
	t.Setenv("ALLQUIET_BASIC_AUTH_PASSWORD", "EXAMPLE_SECRET_login")

	response, err := testAccClient("EXAMPLE_SECRET_key", server.URL).get(context.Background(), "/team")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("the login or the API key is missing: %d", response.StatusCode)
	}
}

func TestBasicAuthFromEnvironment_NeedsBothValues(t *testing.T) {
	t.Setenv("ALLQUIET_BASIC_AUTH_USERNAME", "qa")
	t.Setenv("ALLQUIET_BASIC_AUTH_PASSWORD", "")
	if basicAuthFromEnvironment() != nil {
		t.Fatal("a username without a password must not be sent")
	}
}
