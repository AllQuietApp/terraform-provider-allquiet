package provider

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func configuredSingleSignOn() OrganizationSingleSignOnModel {
	return OrganizationSingleSignOnModel{
		Id:                    types.StringValue("organization"),
		OrganizationId:        types.StringValue("organization"),
		Authority:             types.StringValue("https://login.example.com/new"),
		ClientId:              types.StringValue("new-client"),
		ClientSecret:          types.StringValue("EXAMPLE_SECRET_new"),
		ClientSecretExpiresAt: types.StringValue("2030-01-01T00:00:00Z"),
		Domains:               stringSet("example.com"),
		BreakGlassEmails:      stringSet("owner@example.com"),
		Scopes:                stringList("openid", "email"),
		Status:                types.StringValue(singleSignOnStatusPending),
		DnsTxtRecords:         stringMap(map[string]string{"example.com": "txt-of-example"}),
		Request:               types.ObjectNull(singleSignOnRequestAttributes),
		ActiveTenant:          types.ObjectNull(singleSignOnTenantAttributes),
	}
}

func pendingSingleSignOnRequest() *singleSignOnRequestResponse {
	return &singleSignOnRequestResponse{
		Id:                    "request",
		Status:                "Pending",
		Authority:             "https://login.example.com/new",
		ClientId:              "new-client",
		HasClientSecret:       pointerTo(true),
		ClientSecretExpiresAt: pointerTo("2030-01-01T00:00:00.0000000Z"),
		Domains:               []string{"example.com"},
		BreakGlassEmails:      []string{"owner@example.com"},
		Scopes:                []string{"openid", "email"},
		ExpiresAt:             pointerTo("2027-01-15T10:00:00Z"),
		CreatedAt:             pointerTo("2027-01-01T10:00:00.123Z"),
		Verification: &singleSignOnVerificationResponse{
			Domains: []singleSignOnDomainVerification{{Domain: "example.com", TxtRecordValue: pointerTo("txt-of-example")}},
		},
	}
}

func activeSingleSignOnTenant() *singleSignOnTenantResponse {
	return &singleSignOnTenantResponse{
		Id:               "tenant",
		Authority:        "https://login.example.com/old",
		ClientId:         "old-client",
		HasClientSecret:  pointerTo(true),
		Domains:          []string{"example.com"},
		BreakGlassEmails: []string{"owner@example.com"},
		Scopes:           []string{"openid"},
		RequestedAt:      pointerTo("2026-06-01T08:00:00Z"),
		ApprovedAt:       pointerTo("2026-06-01T08:01:00Z"),
	}
}

func TestSingleSignOnRead_AWaitingRequestIsWhatTheStateHolds(t *testing.T) {
	prior := configuredSingleSignOn()
	state, outcome := singleSignOnAfterRead(context.Background(), prior, &singleSignOnOfOrganization{Request: pendingSingleSignOnRequest()}, "")

	if outcome != singleSignOnWaits {
		t.Fatalf("outcome %v", outcome)
	}
	if state.Status.ValueString() != singleSignOnStatusPending {
		t.Errorf("status %s", state.Status)
	}
	if !state.ClientSecret.Equal(prior.ClientSecret) {
		t.Error("the secret of the configuration must stay in the state")
	}
	if !state.ClientSecretExpiresAt.Equal(prior.ClientSecretExpiresAt) {
		t.Errorf("the same moment in another spelling must keep the configured spelling, got %s", state.ClientSecretExpiresAt)
	}
	if !state.DnsTxtRecords.Equal(prior.DnsTxtRecords) {
		t.Errorf("TXT values %s", state.DnsTxtRecords)
	}
	if state.Request.IsNull() || !state.ActiveTenant.IsNull() {
		t.Errorf("request %s, active tenant %s", state.Request, state.ActiveTenant)
	}
}

func TestSingleSignOnRead_WhileAChangeWaitsTheArgumentsAreTheRequestedOnesAndTheTenantShowsWhatIsActive(t *testing.T) {
	prior := configuredSingleSignOn()
	state, outcome := singleSignOnAfterRead(context.Background(), prior,
		&singleSignOnOfOrganization{Request: pendingSingleSignOnRequest(), Tenant: activeSingleSignOnTenant()}, "")

	if outcome != singleSignOnWaits {
		t.Fatalf("outcome %v", outcome)
	}
	if state.Authority.ValueString() != "https://login.example.com/new" || state.ClientId.ValueString() != "new-client" {
		t.Errorf("the arguments must be the requested ones: %s %s", state.Authority, state.ClientId)
	}
	if state.Status.ValueString() != singleSignOnStatusPending {
		t.Errorf("status %s", state.Status)
	}
	active := state.ActiveTenant.Attributes()
	if active["authority"].(types.String).ValueString() != "https://login.example.com/old" || active["client_id"].(types.String).ValueString() != "old-client" {
		t.Errorf("the active tenant must show what All Quiet uses: %s", state.ActiveTenant)
	}
}

func TestSingleSignOnRead_AnApprovedRequestLeavesTheStateAsConfigured(t *testing.T) {
	prior := configuredSingleSignOn()
	tenant := activeSingleSignOnTenant()
	tenant.Authority, tenant.ClientId, tenant.Scopes = "https://login.example.com/new", "new-client", []string{"openid", "email"}
	tenant.ClientSecretExpiresAt = pointerTo("2030-01-01T00:00:00Z")
	tenant.RequestedAt = pointerTo("2027-01-01T10:00:00.1230000Z")

	state, outcome := singleSignOnAfterRead(context.Background(), prior, &singleSignOnOfOrganization{Tenant: tenant}, "2027-01-01T10:00:00.123456Z")

	if outcome != singleSignOnIsActive {
		t.Fatalf("outcome %v", outcome)
	}
	if state.Status.ValueString() != singleSignOnStatusActive || !state.Request.IsNull() {
		t.Errorf("status %s, request %s", state.Status, state.Request)
	}
	if !state.ClientSecret.Equal(prior.ClientSecret) {
		t.Error("the secret must stay")
	}
	if !state.DnsTxtRecords.Equal(prior.DnsTxtRecords) {
		t.Errorf("the TXT values of the domains must stay, All Quiet no longer reports them: %s", state.DnsTxtRecords)
	}
	for name, pair := range map[string][2]attr.Value{
		"authority": {state.Authority, prior.Authority}, "client_id": {state.ClientId, prior.ClientId},
		"domains": {state.Domains, prior.Domains}, "scopes": {state.Scopes, prior.Scopes},
		"break_glass_emails": {state.BreakGlassEmails, prior.BreakGlassEmails},
	} {
		if !pair[0].Equal(pair[1]) {
			t.Errorf("%s: %s instead of %s", name, pair[0], pair[1])
		}
	}
}

func TestSingleSignOnRead_ARequestThatEndedWithoutApprovalShowsTheTenantAndAsksForTheSecretAgain(t *testing.T) {
	prior := configuredSingleSignOn()
	tenant := activeSingleSignOnTenant()
	tenant.Authority, tenant.ClientId, tenant.Scopes = "https://login.example.com/new", "new-client", []string{"openid", "email"}

	state, outcome := singleSignOnAfterRead(context.Background(), prior, &singleSignOnOfOrganization{Tenant: tenant}, "2027-01-01T10:00:00.123Z")

	if outcome != singleSignOnRequestEndedWithoutApproval {
		t.Fatalf("outcome %v", outcome)
	}
	if !state.ClientSecret.IsNull() {
		t.Error("only the secret may differ, and All Quiet never returns it: the state must lose it so that the next plan submits again")
	}
	if state.Status.ValueString() != singleSignOnStatusActive {
		t.Errorf("status %s", state.Status)
	}
}

func TestSingleSignOnRead_WithoutRequestAndTenantTheResourceIsGone(t *testing.T) {
	_, outcome := singleSignOnAfterRead(context.Background(), configuredSingleSignOn(), &singleSignOnOfOrganization{}, "2027-01-01T10:00:00Z")
	if outcome != singleSignOnIsGone {
		t.Fatalf("outcome %v", outcome)
	}
}

func TestSingleSignOnRead_ASecretThatAllQuietNoLongerHoldsLeavesTheState(t *testing.T) {
	tenant := activeSingleSignOnTenant()
	tenant.HasClientSecret = pointerTo(false)
	state, _ := singleSignOnAfterRead(context.Background(), configuredSingleSignOn(), &singleSignOnOfOrganization{Tenant: tenant}, "")
	if !state.ClientSecret.IsNull() {
		t.Error("the secret must leave the state")
	}
}

func TestSingleSignOnDomain_OnlyTheSpellingAllQuietStoresIsAccepted(t *testing.T) {
	for domain, accepted := range map[string]bool{
		"example.com": true, "sub.example-one.com": true,
		"Example.com": false, " example.com": false, "example.com,example.org": false, "https://example.com": false, "example": false, "": false,
	} {
		response := validator.StringResponse{}
		singleSignOnDomainValidator{}.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(domain)}, &response)
		if response.Diagnostics.HasError() == accepted {
			t.Errorf("%q: accepted %t expected, diagnostics %v", domain, accepted, response.Diagnostics)
		}
	}
}

func TestSingleSignOnScopes_MustHoldOpenidOncePerScopeWithoutWhitespace(t *testing.T) {
	for name, testCase := range map[string]struct {
		scopes   types.List
		accepted bool
	}{
		"openid and more":   {stringList("openid", "email"), true},
		"without openid":    {stringList("email"), false},
		"two in one entry":  {stringList("openid email"), false},
		"twice":             {stringList("openid", "email", "Email"), false},
		"not known yet":     {types.ListUnknown(types.StringType), true},
		"1000 characters":   {stringList("openid", strings.Repeat("a", 993)), true},
		"1001 characters":   {stringList("openid", strings.Repeat("a", 994)), false},
		"one not known yet": {types.ListValueMust(types.StringType, []attr.Value{types.StringUnknown()}), true},
	} {
		response := validator.ListResponse{}
		singleSignOnScopesValidator{}.ValidateList(context.Background(), validator.ListRequest{ConfigValue: testCase.scopes}, &response)
		if response.Diagnostics.HasError() == testCase.accepted {
			t.Errorf("%s: accepted %t expected, diagnostics %v", name, testCase.accepted, response.Diagnostics)
		}
	}
}

func TestSingleSignOnTxtRecords_ThePlanKeepsOnlyAValueThatTheWaitingRequestShowsForTheSameAuthority(t *testing.T) {
	stored := stringMap(map[string]string{"example.com": "txt-of-example", "example.net": "txt-of-net"})
	unknown := types.MapUnknown(types.StringType)
	waiting := func(values map[string]string) *singleSignOnRequestResponse {
		request := pendingSingleSignOnRequest()
		request.Verification.Domains = nil
		for domain, value := range values {
			request.Verification.Domains = append(request.Verification.Domains, singleSignOnDomainVerification{Domain: domain, TxtRecordValue: pointerTo(value)})
		}
		return request
	}
	planned := func(values map[string]attr.Value) types.Map { return types.MapValueMust(types.StringType, values) }
	sameAuthority := types.StringValue("https://login.example.com/new")
	for name, testCase := range map[string]struct {
		authority      types.String
		plannedDomains types.Set
		stored         types.Map
		waiting        *singleSignOnRequestResponse
		expected       types.Map
	}{
		"a domain stays, one is new, one left": {
			sameAuthority, stringSet("example.com", "example.org"), stored, waiting(map[string]string{"example.com": "txt-of-example", "example.net": "txt-of-net"}),
			planned(map[string]attr.Value{"example.com": types.StringValue("txt-of-example"), "example.org": types.StringUnknown()}),
		},
		"All Quiet shows another value": {
			sameAuthority, stringSet("example.com"), stored, waiting(map[string]string{"example.com": "another"}),
			planned(map[string]attr.Value{"example.com": types.StringUnknown()}),
		},
		"the waiting request lacks the domain": {
			sameAuthority, stringSet("example.com"), stored, waiting(map[string]string{"example.net": "txt-of-net"}),
			planned(map[string]attr.Value{"example.com": types.StringUnknown()}),
		},
		"no request waits":      {sameAuthority, stringSet("example.com"), stored, nil, unknown},
		"domains not known yet": {sameAuthority, types.SetUnknown(types.StringType), stored, waiting(map[string]string{"example.com": "txt-of-example"}), unknown},
		"nothing stored":        {sameAuthority, stringSet("example.com"), types.MapNull(types.StringType), waiting(map[string]string{"example.com": "txt-of-example"}), unknown},
		"the same authority in another spelling of scheme, host and last slash": {
			types.StringValue("HTTPS://Login.Example.com/new/"), stringSet("example.com"), stored, waiting(map[string]string{"example.com": "txt-of-example"}),
			planned(map[string]attr.Value{"example.com": types.StringValue("txt-of-example")}),
		},
		"another path":             {types.StringValue("https://login.example.com/other"), stringSet("example.com"), stored, waiting(map[string]string{"example.com": "txt-of-example"}), unknown},
		"another case in the path": {types.StringValue("https://login.example.com/New"), stringSet("example.com"), stored, waiting(map[string]string{"example.com": "txt-of-example"}), unknown},
		"another host":             {types.StringValue("https://other.example.com/new"), stringSet("example.com"), stored, waiting(map[string]string{"example.com": "txt-of-example"}), unknown},
		"two slashes more":         {types.StringValue("https://login.example.com/new//"), stringSet("example.com"), stored, waiting(map[string]string{"example.com": "txt-of-example"}), unknown},
		"authority not known yet":  {types.StringUnknown(), stringSet("example.com"), stored, waiting(map[string]string{"example.com": "txt-of-example"}), unknown},
	} {
		if planned := plannedTxtRecords(testCase.authority, testCase.plannedDomains, testCase.stored, testCase.waiting); !planned.Equal(testCase.expected) {
			t.Errorf("%s: planned %s", name, planned)
		}
	}
}

func TestSingleSignOnLimits_ThePlanRefusesMoreDomainsOrBreakGlassAddressesThanAllQuietAccepts(t *testing.T) {
	var schemaResponse resource.SchemaResponse
	(&OrganizationSingleSignOn{}).Schema(context.Background(), resource.SchemaRequest{}, &schemaResponse)
	for attribute, testCase := range map[string]struct {
		limit int
		value func(i int) string
	}{
		"domains":            {50, func(i int) string { return fmt.Sprintf("d%d.example.com", i) }},
		"break_glass_emails": {20, func(i int) string { return fmt.Sprintf("user%d@example.com", i) }},
	} {
		refused := func(size int) bool {
			values := make([]string, size)
			for i := range values {
				values[i] = testCase.value(i)
			}
			response := validator.SetResponse{}
			for _, setValidator := range schemaResponse.Schema.Attributes[attribute].(schema.SetAttribute).Validators {
				setValidator.ValidateSet(context.Background(), validator.SetRequest{ConfigValue: stringSet(values...)}, &response)
			}
			return response.Diagnostics.HasError()
		}
		if refused(testCase.limit) || !refused(testCase.limit+1) {
			t.Errorf("%s: the limit is %d", attribute, testCase.limit)
		}
	}
}

func TestSingleSignOnAuthority_TwoTextsAreTheSameOnlyInTheSpellingsAllQuietIgnores(t *testing.T) {
	for name, testCase := range map[string]struct {
		one, other string
		isSame     bool
	}{
		"identical":                 {"https://login.example.com/a%20b?x=1", "https://login.example.com/a%20b?x=1", true},
		"host case and last slash":  {"https://Login.example.com/tenant/", "https://login.example.com/tenant", true},
		"an escaped character":      {"https://Login.example.com/a%20b", "https://login.example.com/a%20b", false},
		"a query":                   {"https://Login.example.com/tenant?x=1", "https://login.example.com/tenant?x=1", false},
		"a user name":               {"https://user@Login.example.com/tenant", "https://user@login.example.com/tenant", false},
		"a fragment":                {"https://Login.example.com/tenant#a", "https://login.example.com/tenant#a", false},
		"a backslash":               {"https://Login.example.com\\tenant", "https://login.example.com\\tenant", false},
		"a dot segment":             {"https://Login.example.com/a/./b", "https://login.example.com/a/./b", false},
		"a dot segment in only one": {"https://login.example.com/a/../a/", "https://login.example.com/a/../a", false},
		"another path":              {"https://login.example.com/one", "https://login.example.com/two", false},
	} {
		if isSameAuthority(testCase.one, testCase.other) != testCase.isSame || isSameAuthority(testCase.other, testCase.one) != testCase.isSame {
			t.Errorf("%s: the same = %t expected", name, testCase.isSame)
		}
	}
}

func TestSingleSignOnRead_ARequestThatStartedToWaitForAnOwnerAfterTheApplyIsSaidOnce(t *testing.T) {
	request := func(needsOwnerConfirmation bool) *singleSignOnRequestResponse {
		waiting := pendingSingleSignOnRequest()
		waiting.NeedsOwnerConfirmation = needsOwnerConfirmation
		return waiting
	}
	stored := func(needsOwnerConfirmation bool) types.Object {
		return singleSignOnRequestObject(request(needsOwnerConfirmation))
	}
	none := types.ObjectNull(singleSignOnRequestAttributes)
	for name, testCase := range map[string]struct {
		prior    types.Object
		now      *singleSignOnRequestResponse
		expected bool
	}{
		"turned to true":          {stored(false), request(true), true},
		"was true already":        {stored(true), request(true), false},
		"still false":             {stored(false), request(false), false},
		"no request now":          {stored(false), nil, false},
		"no request in the state": {none, request(true), false},
	} {
		if startedToWaitForOwner(testCase.prior, testCase.now) != testCase.expected {
			t.Errorf("%s: warning = %t expected", name, testCase.expected)
		}
	}
}
