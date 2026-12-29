package provider

import (
	"net/http"
	"strings"
	"testing"
)

const userListAnswer = `{"users":[
	{"id":"11111111-1111-1111-1111-111111111111","displayName":"Millie Brown Junior","email":"junior@shop.example"},
	{"id":"22222222-2222-2222-2222-222222222222","displayName":"Millie Brown","email":"millie@shop.example","timeZoneId":"Europe/Berlin","emailConfirmed":true,"isProvisioned":true,"provisioningSource":"Terraform"}
],"hasMore":false}`

// The search for one user takes an email or a SCIM external id and answers 400 to a display name alone. The list
// takes a display name and returns every user whose name contains it.
func TestUserDataSource_ByDisplayName_ReadsTheUserWithExactlyThatNameFromTheList(t *testing.T) {
	data, requests, failure := readDocumentLookup[UserDataSourceModel](t, NewUserDataSource(),
		map[string]string{"display_name": "Millie Brown"},
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/user/search/list" {
				http.Error(w, `{"title":"Invalid search request."}`, http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(userListAnswer))
		})
	if failure != "" {
		t.Fatalf("%s (requests %v)", failure, requests)
	}

	expectOneRequest(t, requests, "/user/search/list?displayName=Millie+Brown&limit=100&offset=0")
	if data.Id.ValueString() != "22222222-2222-2222-2222-222222222222" || data.Email.ValueString() != "millie@shop.example" {
		t.Errorf("expected the user with exactly the display name, got %s %s", data.Id, data.Email)
	}
}

func TestUserDataSource_ByDisplayName_FailsWhenNoneOrSeveralUsersHaveTheName(t *testing.T) {
	cases := map[string]struct {
		answer string
		want   string
	}{
		"none":    {`{"users":[{"id":"1","displayName":"Millie Brown Junior"}],"hasMore":false}`, "found no user"},
		"several": {`{"users":[{"id":"1","displayName":"Millie Brown"},{"id":"2","displayName":"Millie Brown"}],"hasMore":false}`, "more than one user"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, failure := readDocumentLookup[UserDataSourceModel](t, NewUserDataSource(),
				map[string]string{"display_name": "Millie Brown"}, answerWith(tc.answer))
			if !strings.Contains(failure, tc.want) {
				t.Errorf("expected an error with %q, got %q", tc.want, failure)
			}
		})
	}
}

func TestUserDataSource_ByEmail_StillAsksTheSearchForOneUser(t *testing.T) {
	_, requests, failure := readDocumentLookup[UserDataSourceModel](t, NewUserDataSource(),
		map[string]string{"email": "millie@shop.example", "display_name": "Millie Brown"},
		answerWith(`{"id":"22222222-2222-2222-2222-222222222222","displayName":"Millie Brown","email":"millie@shop.example"}`))
	if failure != "" {
		t.Fatal(failure)
	}
	expectOneRequest(t, requests, "/user/search?email=millie%40shop.example")
}
