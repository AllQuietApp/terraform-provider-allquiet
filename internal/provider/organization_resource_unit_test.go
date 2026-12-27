package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	testRootOrganizationId = "55555555-5555-5555-5555-555555555555"
	testSubOrganizationId  = "66666666-6666-6666-6666-666666666666"
)

func TestIsRootOrganization(t *testing.T) {
	cases := map[string]struct {
		rootOrganizationId types.String
		want               bool
	}{
		"root organization":                     {types.StringNull(), true},
		"root organization with an empty value": {types.StringValue(""), true},
		"sub-organization":                      {types.StringValue(testRootOrganizationId), false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := isRootOrganization(tc.rootOrganizationId); got != tc.want {
				t.Errorf("got %t, want %t", got, tc.want)
			}
		})
	}
}

func deleteOrganizationInState(t *testing.T, stored OrganizationModel) (resource.DeleteResponse, []string) {
	t.Helper()
	ctx := context.Background()
	var received []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = append(received, r.Method+" "+r.URL.Path)
	}))
	defer server.Close()
	organization := &Organization{client: NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")}

	var schemaResponse resource.SchemaResponse
	organization.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
	state := tfsdk.State{Schema: schemaResponse.Schema}
	if diagnostics := state.Set(ctx, &stored); diagnostics.HasError() {
		t.Fatal(diagnostics)
	}

	response := resource.DeleteResponse{State: state}
	organization.Delete(ctx, resource.DeleteRequest{State: state}, &response)
	return response, received
}

func TestOrganizationDelete_RefusesTheRootOrganizationBeforeAnyRequest(t *testing.T) {
	response, received := deleteOrganizationInState(t, OrganizationModel{
		Id:                 types.StringValue(testRootOrganizationId),
		DisplayName:        types.StringValue("Root organization"),
		RootOrganizationId: types.StringNull(),
	})

	if len(received) != 0 {
		t.Errorf("expected no request, got %v", received)
	}
	if response.Diagnostics.ErrorsCount() != 1 {
		t.Fatalf("expected one error, got %v", response.Diagnostics)
	}
	if detail := response.Diagnostics.Errors()[0].Detail(); !strings.Contains(detail, "terraform state rm") {
		t.Errorf("the error does not say how to stop managing the organization: %s", detail)
	}
}

func TestOrganizationDelete_DeletesASubOrganization(t *testing.T) {
	response, received := deleteOrganizationInState(t, OrganizationModel{
		Id:                 types.StringValue(testSubOrganizationId),
		DisplayName:        types.StringValue("Sub-organization"),
		RootOrganizationId: types.StringValue(testRootOrganizationId),
	})

	if response.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", response.Diagnostics)
	}
	if len(received) != 1 || received[0] != "DELETE /organizations/"+testSubOrganizationId {
		t.Errorf("expected the organization to be deleted, got %v", received)
	}
}
