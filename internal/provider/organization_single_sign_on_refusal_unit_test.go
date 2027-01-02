package provider

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflogtest"
)

type singleSignOnAnswers struct {
	submitStatus int
	submitBody   string
	cancelStatus int
	tenant       string
	waiting      string
	readStatus   int
	submitted    []string
}

func (answers *singleSignOnAnswers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	isRequest := strings.HasSuffix(r.URL.Path, "/open-id-connect-tenant-request")
	switch {
	case isRequest && r.Method == http.MethodPost:
		body, _ := io.ReadAll(r.Body)
		answers.submitted = append(answers.submitted, string(body))
		w.WriteHeader(answers.submitStatus)
		_, _ = w.Write([]byte(answers.submitBody))
	case isRequest && r.Method == http.MethodDelete:
		w.WriteHeader(answers.cancelStatus)
	case r.Method == http.MethodGet && answers.readStatus != 0:
		w.WriteHeader(answers.readStatus)
	case isRequest && r.Method == http.MethodGet && answers.waiting != "":
		_, _ = w.Write([]byte(answers.waiting))
	case !isRequest && answers.tenant != "":
		_, _ = w.Write([]byte(answers.tenant))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func singleSignOnAgainst(t *testing.T, answers *singleSignOnAnswers) *OrganizationSingleSignOn {
	t.Helper()
	server := httptest.NewServer(answers)
	t.Cleanup(server.Close)
	return &OrganizationSingleSignOn{client: NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")}
}

func everythingIn(diagnostics diag.Diagnostics) string {
	var text strings.Builder
	for _, diagnostic := range diagnostics {
		text.WriteString(diagnostic.Summary() + "\n" + diagnostic.Detail() + "\n")
	}
	return text.String()
}

func TestSingleSignOnSubmit_ARefusalPutsTheClientSecretIntoNeitherTheDiagnosticNorTheLog(t *testing.T) {
	for name, answers := range map[string]*singleSignOnAnswers{
		"400": {submitStatus: http.StatusBadRequest, submitBody: `{"succeeded":false,"errors":[{"description":"Authority must be a valid HTTP URL."}]}`},
		"403": {submitStatus: http.StatusForbidden, submitBody: `{"succeeded":false,"errors":[{"description":"API key type is not allowed for this endpoint."}]}`},
		"500": {submitStatus: http.StatusInternalServerError, submitBody: `not JSON`},
	} {
		var log bytes.Buffer
		ctx := tflogtest.RootLogger(context.Background(), &log)
		plan := configuredSingleSignOn()
		var diagnostics diag.Diagnostics

		state, _ := singleSignOnAgainst(t, answers).submit(ctx, plan, &diagnostics)

		secret := plan.ClientSecret.ValueString()
		if len(answers.submitted) != 1 || !strings.Contains(answers.submitted[0], secret) {
			t.Fatalf("%s: the test must send the secret it looks for, sent %d requests", name, len(answers.submitted))
		}
		if state != nil || !diagnostics.HasError() {
			t.Fatalf("%s: a refused submit is an error without a state", name)
		}
		if text := everythingIn(diagnostics); strings.Contains(text, secret) || strings.Contains(text, "EXAMPLE_SECRET_key") {
			t.Errorf("%s: a diagnostic holds a secret", name)
		}
		if strings.Contains(log.String(), secret) || strings.Contains(log.String(), "EXAMPLE_SECRET_key") {
			t.Errorf("%s: the log holds a secret", name)
		}
		if log.Len() == 0 {
			t.Errorf("%s: the log of the request was not captured, so the test proves nothing about it", name)
		}
	}
}

func TestSingleSignOnChange_ARefusedSubmitAfterTheCancelSaysThatNothingWaitsAndStoresThat(t *testing.T) {
	answers := &singleSignOnAnswers{
		cancelStatus: http.StatusOK,
		submitStatus: http.StatusBadRequest, submitBody: `{"succeeded":false,"errors":[{"description":"Not like this"}]}`,
	}
	prior := configuredSingleSignOn()
	prior.Request = singleSignOnRequestObject(pendingSingleSignOnRequest())
	plan := prior
	plan.ClientId = types.StringValue("changed-client")
	var diagnostics diag.Diagnostics

	state, _ := singleSignOnAgainst(t, answers).change(context.Background(), prior, plan, &diagnostics)

	text := everythingIn(diagnostics)
	for _, expected := range []string{"Not like this", "no request is waiting now", "apply again"} {
		if !strings.Contains(text, expected) {
			t.Errorf("the diagnostics lack %q: %s", expected, text)
		}
	}
	if state == nil {
		t.Fatal("the state must say what is true now")
	}
	if state.Status.ValueString() != singleSignOnStatusNotWaiting || !state.Request.IsNull() {
		t.Errorf("status %s, request %s", state.Status, state.Request)
	}
	if !state.ClientSecret.IsNull() || state.ClientId.ValueString() != "new-client" {
		t.Errorf("the state keeps the earlier arguments without the secret, so that every next plan submits: %s", state.ClientId)
	}
	if !state.DnsTxtRecords.Equal(prior.DnsTxtRecords) {
		t.Errorf("the TXT values stay: %s", state.DnsTxtRecords)
	}
}

func TestSingleSignOnChange_ARefusedSubmitAfterTheCancelOfARenewalShowsTheTenant(t *testing.T) {
	answers := &singleSignOnAnswers{
		cancelStatus: http.StatusOK,
		submitStatus: http.StatusBadRequest, submitBody: `{"succeeded":false,"errors":[{"description":"Not like this"}]}`,
		tenant: `{"id":"tenant","authority":"https://login.example.com/old","clientId":"old-client","hasClientSecret":true,"domains":["example.com"],"breakGlassEmails":["owner@example.com"],"scopes":["openid"]}`,
	}
	prior := configuredSingleSignOn()
	var diagnostics diag.Diagnostics

	state, _ := singleSignOnAgainst(t, answers).change(context.Background(), prior, prior, &diagnostics)

	if state == nil || state.Status.ValueString() != singleSignOnStatusActive || state.ClientId.ValueString() != "old-client" || !state.ClientSecret.IsNull() || !state.Request.IsNull() {
		t.Errorf("the state must hold the sign-in tenant without a request and without the secret: %+v", state)
	}
	if text := everythingIn(diagnostics); !strings.Contains(text, "no request is waiting now") {
		t.Errorf("diagnostics: %s", text)
	}
}

func TestSingleSignOnChange_ARefusedSubmitWhenNothingWaitedLeavesTheState(t *testing.T) {
	answers := &singleSignOnAnswers{
		cancelStatus: http.StatusNotFound,
		submitStatus: http.StatusBadRequest, submitBody: `{"succeeded":false,"errors":[{"description":"Not like this"}]}`,
	}
	prior := configuredSingleSignOn()
	var diagnostics diag.Diagnostics

	state, _ := singleSignOnAgainst(t, answers).change(context.Background(), prior, prior, &diagnostics)

	if state != nil || !diagnostics.HasError() || strings.Contains(everythingIn(diagnostics), "no request is waiting now") {
		t.Errorf("nothing was cancelled, so nothing changes: %s", everythingIn(diagnostics))
	}
}

const waitingSingleSignOnRequest = `{"id":"request","status":"Pending","authority":"https://login.example.com/new","clientId":"new-client","hasClientSecret":true,"domains":["example.com"],"breakGlassEmails":["owner@example.com"],"scopes":["openid","email"],"createdAt":"2027-01-01T10:00:00Z"`

func submittedSingleSignOn(needsOwnerConfirmation bool) *singleSignOnAnswers {
	if needsOwnerConfirmation {
		return &singleSignOnAnswers{submitStatus: http.StatusOK, submitBody: waitingSingleSignOnRequest + `,"needsOwnerConfirmation":true,"verification":{"automaticApprovalBlockedReason":"The reason that All Quiet gives."}}`}
	}
	return &singleSignOnAnswers{submitStatus: http.StatusOK, submitBody: waitingSingleSignOnRequest + `,"needsOwnerConfirmation":false}`}
}

func TestSingleSignOnSubmit_ARequestThatWaitsForAnOwnerSaysSoInAWarningAndInTheState(t *testing.T) {
	var diagnostics diag.Diagnostics
	state, _ := singleSignOnAgainst(t, submittedSingleSignOn(true)).submit(context.Background(), configuredSingleSignOn(), &diagnostics)

	if state == nil || diagnostics.HasError() {
		t.Fatalf("the request was submitted: %s", everythingIn(diagnostics))
	}
	if diagnostics.WarningsCount() != 1 {
		t.Fatalf("one warning expected: %s", everythingIn(diagnostics))
	}
	for _, expected := range []string{"waits for an Owner", "The reason that All Quiet gives.", `tab "SSO"`, `"Confirm identity provider change"`} {
		if text := everythingIn(diagnostics); !strings.Contains(text, expected) {
			t.Errorf("the warning lacks %q: %s", expected, text)
		}
	}
	if strings.Contains(everythingIn(diagnostics), "active single sign-on") {
		t.Errorf("a request also waits without an active single sign-on, so only All Quiet gives the reason: %s", everythingIn(diagnostics))
	}
	if needs, ok := state.Request.Attributes()["needs_owner_confirmation"].(types.Bool); !ok || !needs.ValueBool() {
		t.Errorf("request: %s", state.Request)
	}
}

func TestSingleSignOnSubmit_ARequestThatNeedsNoOwnerHasNoWarning(t *testing.T) {
	var diagnostics diag.Diagnostics
	state, _ := singleSignOnAgainst(t, submittedSingleSignOn(false)).submit(context.Background(), configuredSingleSignOn(), &diagnostics)

	if state == nil || len(diagnostics) != 0 {
		t.Fatalf("no diagnostic expected: %s", everythingIn(diagnostics))
	}
	if needs, ok := state.Request.Attributes()["needs_owner_confirmation"].(types.Bool); !ok || needs.ValueBool() {
		t.Errorf("request: %s", state.Request)
	}
}

func TestSingleSignOnChange_ARequestThatAllQuietStoredAlthoughTheSubmitFailedIsWhatTheStateAndTheErrorSay(t *testing.T) {
	answers := &singleSignOnAnswers{cancelStatus: http.StatusOK, submitStatus: http.StatusBadGateway, waiting: waitingSingleSignOnRequest + `,"needsOwnerConfirmation":false}`}
	prior := configuredSingleSignOn()
	prior.ClientId = types.StringValue("earlier-client")
	var diagnostics diag.Diagnostics

	state, private := singleSignOnAgainst(t, answers).change(context.Background(), prior, configuredSingleSignOn(), &diagnostics)

	text := everythingIn(diagnostics)
	if !diagnostics.HasError() || strings.Contains(text, "no request is waiting now") || !strings.Contains(text, "a request is waiting in All Quiet") {
		t.Errorf("diagnostics: %s", text)
	}
	if state == nil || state.Status.ValueString() != singleSignOnStatusPending || state.Request.IsNull() || state.ClientId.ValueString() != "new-client" || private == nil {
		t.Errorf("the state must hold the request that waits: %+v", state)
	}
}

func TestSingleSignOnChange_WhenAllQuietCannotBeReadAfterARefusedSubmitTheErrorDoesNotClaimWhatWaits(t *testing.T) {
	answers := &singleSignOnAnswers{cancelStatus: http.StatusOK, submitStatus: http.StatusBadGateway, readStatus: http.StatusBadGateway}
	prior := configuredSingleSignOn()
	var diagnostics diag.Diagnostics

	state, _ := singleSignOnAgainst(t, answers).change(context.Background(), prior, prior, &diagnostics)

	text := everythingIn(diagnostics)
	if state != nil || strings.Contains(text, "no request is waiting now") || !strings.Contains(text, "not known whether a request is waiting") {
		t.Errorf("diagnostics: %s", text)
	}
}
