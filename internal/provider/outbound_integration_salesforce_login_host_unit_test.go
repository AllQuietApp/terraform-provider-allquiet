package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestSalesforceLoginHostRequest_SendsTheConfiguredHostAndNoneWhenLeftOut(t *testing.T) {
	cases := map[string]struct {
		loginHost types.String
		wanted    string
	}{
		"the host of the configuration": {types.StringValue("example.my.salesforce.com"), `"loginHost":"example.my.salesforce.com"`},
		"left out of a new integration": {types.StringUnknown(), `"loginHost":null`},
		"left out and none stored":      {types.StringNull(), `"loginHost":null`},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{SalesforceSettings: &SalesforceSettings{LoginHost: tc.loginHost}}))
			assertRequest(t, body, []string{tc.wanted}, nil)
		})
	}

	without := requestJSON(t, mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{}))
	assertRequest(t, without, nil, []string{"loginHost", "salesforceSettings"})
}

func salesforceAnswer(loginHost string) string {
	return `{"id":"0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31","displayName":"Salesforce","teamId":"7a2c9e4b-6d1f-4b3a-9c58-1f0e3d5b7a92","type":"Salesforce","salesforceSettings":{"loginHost":` + loginHost + `}}`
}

func TestSalesforceLoginHostRead_TheStateHoldsTheStoredHost(t *testing.T) {
	read := func(answer string, state *OutboundIntegrationModel) *OutboundIntegrationModel {
		var response outboundIntegrationResponse
		if err := json.Unmarshal([]byte(answer), &response); err != nil {
			t.Fatal(err)
		}
		mapOutboundIntegrationResponseToState(context.Background(), &response, state)
		return state
	}
	managed := func(loginHost types.String) *OutboundIntegrationModel {
		return &OutboundIntegrationModel{DisplayName: types.StringValue("Salesforce"), SalesforceSettings: &SalesforceSettings{LoginHost: loginHost}}
	}

	changedElsewhere := read(salesforceAnswer(`"test.salesforce.com"`), managed(types.StringValue("example.my.salesforce.com")))
	if got := changedElsewhere.SalesforceSettings.LoginHost.ValueString(); got != "test.salesforce.com" {
		t.Errorf("expected the stored host, got %s", got)
	}

	leftOut := read(salesforceAnswer(`"test.salesforce.com"`), managed(types.StringUnknown()))
	if got := leftOut.SalesforceSettings.LoginHost.ValueString(); got != "test.salesforce.com" {
		t.Errorf("expected the stored host for a configuration that leaves it out, got %s", got)
	}

	none := read(salesforceAnswer(`null`), managed(types.StringUnknown()))
	if !none.SalesforceSettings.LoginHost.IsNull() {
		t.Errorf("expected no host while All Quiet stores none, got %s", none.SalesforceSettings.LoginHost)
	}

	imported := read(salesforceAnswer(`"example.my.salesforce.com"`), &OutboundIntegrationModel{Id: types.StringValue("0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31")})
	if imported.SalesforceSettings == nil || imported.SalesforceSettings.LoginHost.ValueString() != "example.my.salesforce.com" {
		t.Error("expected the stored host after an import")
	}

	withoutBlock := read(salesforceAnswer(`"example.my.salesforce.com"`), &OutboundIntegrationModel{DisplayName: types.StringValue("Salesforce")})
	if withoutBlock.SalesforceSettings != nil {
		t.Error("expected no settings in the state of a configuration without the block")
	}
}

func salesforceLoginHostAttribute(t *testing.T) resourceschema.StringAttribute {
	t.Helper()
	var schema resource.SchemaResponse
	NewOutboundIntegration().Schema(context.Background(), resource.SchemaRequest{}, &schema)
	settings, isBlock := schema.Schema.Attributes["salesforce_settings"].(resourceschema.SingleNestedAttribute)
	if !isBlock {
		t.Fatal("expected the block salesforce_settings")
	}
	loginHost, isString := settings.Attributes["login_host"].(resourceschema.StringAttribute)
	if !isString {
		t.Fatal("expected salesforce_settings.login_host")
	}
	return loginHost
}

// All Quiet reduces a URL to its host, writes the host in lower case and stores the My Domain host for a content
// host. The plan refuses what All Quiet would store differently, so the state never differs from the configuration.
func TestSalesforceLoginHost_ThePlanRefusesWhatAllQuietWouldStoreDifferently(t *testing.T) {
	loginHost := salesforceLoginHostAttribute(t)
	if !loginHost.Optional || loginHost.Computed || len(loginHost.PlanModifiers) != 0 || loginHost.Sensitive {
		t.Error("expected login_host to be optional, not computed, without plan modifiers and not sensitive")
	}

	cases := map[string]struct {
		host   string
		reason string
	}{
		"the default host":                {"login.salesforce.com", ""},
		"the sandbox host":                {"test.salesforce.com", ""},
		"a My Domain host":                {"example.my.salesforce.com", ""},
		"a My Domain host of a sandbox":   {"example--qa.sandbox.my.salesforce.com", ""},
		"a host All Quiet refuses itself": {"salesforce.example.com", ""},
		"a URL":                           {"https://example.my.salesforce.com", "host name in lower case"},
		"a host with a path":              {"example.my.salesforce.com/setup", "host name in lower case"},
		"upper case":                      {"Example.my.salesforce.com", "host name in lower case"},
		"spaces around the host":          {" example.my.salesforce.com ", "host name in lower case"},
		"a dot at the end":                {"example.my.salesforce.com.", "host name in lower case"},
		"a port":                          {"example.my.salesforce.com:443", "host name in lower case"},
		"no host":                         {"", "host name in lower case"},
		"a content host":                  {"example.file.force.com", "example.my.salesforce.com"},
		"a content host of a sandbox":     {"example--qa.sandbox.file.force.com", "example--qa.sandbox.my.salesforce.com"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var response validator.StringResponse
			for _, check := range loginHost.Validators {
				check.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(tc.host)}, &response)
			}

			if tc.reason == "" {
				if response.Diagnostics.HasError() {
					t.Fatalf("expected %q to pass, got %v", tc.host, response.Diagnostics)
				}
				return
			}
			if !response.Diagnostics.HasError() {
				t.Fatalf("expected %q to be refused", tc.host)
			}
			if detail := response.Diagnostics[0].Detail(); !strings.Contains(detail, tc.reason) {
				t.Errorf("expected the refusal to hold %q, got %s", tc.reason, detail)
			}
		})
	}
}

// The plan lets through only what All Quiet stores as it is. Should All Quiet store another host all the same, the
// apply says so instead of leaving it to Terraform, which would report a bug of the provider. The state holds what
// All Quiet stored.
func TestSalesforceLoginHostApply_SendsTheHostAndReportsOneThatAllQuietStoresDifferently(t *testing.T) {
	cases := map[string]struct {
		stored string
		state  string
		wanted string
	}{
		"stored as configured": {`"example.my.salesforce.com"`, "example.my.salesforce.com", ""},
		"stored differently":   {`"other.my.salesforce.com"`, "other.my.salesforce.com", "All Quiet stored the Salesforce login host other.my.salesforce.com instead of example.my.salesforce.com"},
		"not stored":           {`null`, "", "All Quiet stored no Salesforce login host instead of example.my.salesforce.com"},
		"not stored by an API that is older than the provider": {`null`, "", "The All Quiet API at this endpoint may be older than this version of the provider and not support salesforce_settings.login_host yet. Leave out login_host until it does"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client, requests := startOutboundIntegrationApiForSalesforce(t, salesforceAnswer(tc.stored))
			plan := func() *OutboundIntegrationModel {
				return &OutboundIntegrationModel{
					Id:                 types.StringValue("0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31"),
					SalesforceSettings: &SalesforceSettings{LoginHost: types.StringValue("example.my.salesforce.com")},
				}
			}

			created, err := client.CreateOutboundIntegrationResource(context.Background(), plan())
			if err != nil {
				t.Fatal(err)
			}
			updated, err := client.UpdateOutboundIntegrationResource(context.Background(), plan().Id.ValueString(), plan(), plan())
			if err != nil {
				t.Fatal(err)
			}

			if len(*requests) != 2 || !strings.HasPrefix((*requests)[0], "POST ") || !strings.HasPrefix((*requests)[1], "PUT ") {
				t.Fatalf("expected a POST and a PUT, got %v", *requests)
			}
			for _, request := range *requests {
				assertRequest(t, request, []string{`"loginHost":"example.my.salesforce.com"`}, nil)
			}
			for request, response := range map[string]*outboundIntegrationResponse{"create": created, "update": updated} {
				planned := plan()
				err := ensureSalesforceLoginHostWasStoredAsConfigured(planned, response)
				if tc.wanted == "" && err != nil {
					t.Errorf("%s: expected no error, got %v", request, err)
				}
				if tc.wanted != "" && (err == nil || !strings.Contains(err.Error(), tc.wanted)) {
					t.Errorf("%s: expected %q, got %v", request, tc.wanted, err)
				}

				mapOutboundIntegrationResponseToModel(context.Background(), response, planned)
				if got := planned.SalesforceSettings.LoginHost.ValueString(); got != tc.state {
					t.Errorf("%s: expected the state to hold what All Quiet stored, got %q", request, got)
				}
			}
		})
	}

	withoutSettings := `{"id":"0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31","displayName":"Salesforce","teamId":"7a2c9e4b-6d1f-4b3a-9c58-1f0e3d5b7a92","type":"Salesforce"}`
	for name, configured := range map[string]types.String{"configured": types.StringValue("example.my.salesforce.com"), "left out": types.StringUnknown()} {
		t.Run("an answer without Salesforce settings, the host "+name, func(t *testing.T) {
			var answer outboundIntegrationResponse
			if err := json.Unmarshal([]byte(withoutSettings), &answer); err != nil {
				t.Fatal(err)
			}
			planned := &OutboundIntegrationModel{SalesforceSettings: &SalesforceSettings{LoginHost: configured, CaseCreateOrigin: types.StringValue("Web")}}

			err := ensureSalesforceLoginHostWasStoredAsConfigured(planned, &answer)
			wanted := "All Quiet stored no Salesforce login host instead of example.my.salesforce.com. The All Quiet API at this endpoint may be older than this version of the provider"
			if configured.IsUnknown() && err != nil {
				t.Errorf("expected no error for a configuration that leaves the host out, got %v", err)
			}
			if !configured.IsUnknown() && (err == nil || !strings.Contains(err.Error(), wanted)) {
				t.Errorf("expected %q, got %v", wanted, err)
			}

			mapOutboundIntegrationResponseToModel(context.Background(), &answer, planned)
			if planned.SalesforceSettings == nil || !planned.SalesforceSettings.LoginHost.IsNull() {
				t.Errorf("expected the state to hold no login host, got %v", planned.SalesforceSettings)
			}
			if planned.SalesforceSettings != nil && planned.SalesforceSettings.CaseCreateOrigin.ValueString() != "Web" {
				t.Error("expected the other settings of the plan to stay in the state")
			}
		})
	}

	cleared := &OutboundIntegrationModel{SalesforceSettings: &SalesforceSettings{LoginHost: types.StringNull()}}
	var withoutHost outboundIntegrationResponse
	if err := json.Unmarshal([]byte(salesforceAnswer(`null`)), &withoutHost); err != nil {
		t.Fatal(err)
	}
	if err := ensureSalesforceLoginHostWasStoredAsConfigured(cleared, &withoutHost); err != nil {
		t.Errorf("expected no error after the host was cleared, got %v", err)
	}
	if body := requestJSON(t, mapOutboundIntegrationCreateRequest(cleared)); !strings.Contains(body, `"loginHost":null`) {
		t.Errorf("expected the request to clear the host, got %s", body)
	}

	leftOut := &OutboundIntegrationModel{SalesforceSettings: &SalesforceSettings{LoginHost: types.StringUnknown()}}
	var kept outboundIntegrationResponse
	if err := json.Unmarshal([]byte(salesforceAnswer(`"test.salesforce.com"`)), &kept); err != nil {
		t.Fatal(err)
	}
	if err := ensureSalesforceLoginHostWasStoredAsConfigured(leftOut, &kept); err != nil {
		t.Errorf("expected no error for a configuration that leaves the host out, got %v", err)
	}
}

// startOutboundIntegrationApiForSalesforce answers every request with the given integration and records the method
// and the body of each.
func startOutboundIntegrationApiForSalesforce(t *testing.T, answer string) (*AllQuietAPIClient, *[]string) {
	t.Helper()
	requests := &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		*requests = append(*requests, r.Method+" "+string(body))
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	return NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test"), requests
}

func TestSalesforcePackageStatusDataSource_ReadsEveryFieldAllQuietReturns(t *testing.T) {
	id := types.StringValue(ticketLookupTestIntegrationId)

	ready := SalesforcePackageStatusModel{OutboundIntegrationId: id}
	requests := readTicketLookup(t, NewOutboundIntegrationSalesforcePackageStatusDataSource(), &ready, map[string]string{
		ticketLookupTestPath("salesforce/package-status"): `{"installed":true,"provisioned":true,"error":null,"wrongPackage":false,"updateAvailable":true,
"installedPackageName":"All Quiet","installedPackageVersionLabel":"1.4","expectedPackageName":"All Quiet","packageInstallUrl":"https://example.my.salesforce.com/packaging/installPackage.apexp?p0=04t000000000001"}`,
	})
	if len(requests) != 1 || requests[0] != ticketLookupTestPath("salesforce/package-status") {
		t.Errorf("expected one request for the package status, got %v", requests)
	}
	if !ready.Installed.ValueBool() || !ready.Provisioned.ValueBool() || ready.WrongPackage.ValueBool() || !ready.UpdateAvailable.ValueBool() {
		t.Errorf("unexpected flags %+v", ready)
	}
	if !ready.Error.IsNull() {
		t.Errorf("expected no error, got %s", ready.Error)
	}
	if ready.InstalledPackageName.ValueString() != "All Quiet" || ready.InstalledPackageVersionLabel.ValueString() != "1.4" || ready.ExpectedPackageName.ValueString() != "All Quiet" {
		t.Errorf("unexpected package %+v", ready)
	}
	if ready.PackageInstallUrl.ValueString() != "https://example.my.salesforce.com/packaging/installPackage.apexp?p0=04t000000000001" {
		t.Errorf("unexpected install URL %s", ready.PackageInstallUrl)
	}
	if ready.OutboundIntegrationId.ValueString() != ticketLookupTestIntegrationId {
		t.Error("expected the id of the integration to stay")
	}

	missing := SalesforcePackageStatusModel{OutboundIntegrationId: id}
	readTicketLookup(t, NewOutboundIntegrationSalesforcePackageStatusDataSource(), &missing, map[string]string{
		ticketLookupTestPath("salesforce/package-status"): `{"installed":false,"provisioned":false,"error":"The package is not installed.","wrongPackage":true,"updateAvailable":false,
"installedPackageName":null,"installedPackageVersionLabel":null,"expectedPackageName":"All Quiet","packageInstallUrl":null}`,
	})
	if missing.Installed.ValueBool() || missing.Provisioned.ValueBool() || !missing.WrongPackage.ValueBool() || missing.UpdateAvailable.ValueBool() {
		t.Errorf("unexpected flags %+v", missing)
	}
	if missing.Error.ValueString() != "The package is not installed." || !missing.InstalledPackageName.IsNull() || !missing.InstalledPackageVersionLabel.IsNull() || !missing.PackageInstallUrl.IsNull() {
		t.Errorf("unexpected package %+v", missing)
	}
}

func TestSalesforcePackageStatusDataSource_ShowsTheReasonOfAnIntegrationThatIsNotConnected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"succeeded":false,"errors":[{"description":"No Salesforce access token found."}]}`))
	}))
	defer server.Close()

	source := NewOutboundIntegrationSalesforcePackageStatusDataSource()
	lookup, ok := source.(*lookupDataSource[SalesforcePackageStatusModel])
	if !ok {
		t.Fatal("unexpected type of the data source")
	}
	lookup.client = NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")

	var schema datasource.SchemaResponse
	source.Schema(context.Background(), datasource.SchemaRequest{}, &schema)
	err := lookup.read(context.Background(), lookup.client, &SalesforcePackageStatusModel{OutboundIntegrationId: types.StringValue(ticketLookupTestIntegrationId)})

	if err == nil || !strings.Contains(err.Error(), "No Salesforce access token found.") {
		t.Fatalf("expected the reason of All Quiet, got %v", err)
	}
	if !strings.Contains(schema.Schema.MarkdownDescription, "connected to Salesforce") {
		t.Error("expected the description to say that the integration must be connected")
	}
}

func planOfSalesforceIntegration(t *testing.T, client *AllQuietAPIClient, stored *OutboundIntegrationModel, planned *OutboundIntegrationModel) resource.ModifyPlanResponse {
	t.Helper()
	ctx := context.Background()
	managed := &OutboundIntegration{client: client}
	var schema resource.SchemaResponse
	managed.Schema(ctx, resource.SchemaRequest{}, &schema)

	state := tfsdk.State{Schema: schema.Schema}
	plan := tfsdk.Plan{Schema: schema.Schema}
	if stored == nil {
		state.Raw = tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)
	} else if diagnostics := state.Set(ctx, stored); diagnostics.HasError() {
		t.Fatalf("the state does not fit the schema: %v", diagnostics)
	}
	if diagnostics := plan.Set(ctx, planned); diagnostics.HasError() {
		t.Fatalf("the plan does not fit the schema: %v", diagnostics)
	}

	response := resource.ModifyPlanResponse{Plan: plan}
	managed.ModifyPlan(ctx, resource.ModifyPlanRequest{State: state, Plan: plan, Config: tfsdk.Config{Schema: schema.Schema, Raw: plan.Raw}}, &response)
	return response
}

// The state holds salesforce_settings only while the configuration has the block. The plan that adds the block
// therefore cannot show a stored login host as a value that goes, so it asks All Quiet and warns.
func TestSalesforceLoginHostPlan_AddingTheBlockWithoutAHostWarnsThatAStoredHostIsReset(t *testing.T) {
	integration := func(settings *SalesforceSettings) *OutboundIntegrationModel {
		return &OutboundIntegrationModel{
			Id:                 types.StringValue("0d6f5a9c-3b1e-4c2a-8f47-5e9d2b7a6c31"),
			DisplayName:        types.StringValue("Salesforce"),
			TeamId:             types.StringValue("7a2c9e4b-6d1f-4b3a-9c58-1f0e3d5b7a92"),
			Type:               types.StringValue("Salesforce"),
			SalesforceSettings: settings,
		}
	}
	block := func(loginHost types.String) *SalesforceSettings {
		return &SalesforceSettings{
			LoginHost: loginHost, CaseCreateOrigin: types.StringValue("Web"),
			ResolveStatusNames: types.ListNull(types.StringType), UnresolveStatusNames: types.ListNull(types.StringType),
			SeverityCriticalPriorityNames: types.ListNull(types.StringType), SeverityWarningPriorityNames: types.ListNull(types.StringType),
			SeverityMinorPriorityNames: types.ListNull(types.StringType), HideInPreviewsFieldNames: types.ListNull(types.StringType),
			CreateCaseStatusNames: types.ListNull(types.StringType), CreateCaseStatusNamesResolved: types.ListNull(types.StringType),
			CreateCasePriorityNames: types.ListNull(types.StringType), CreateCaseRecordTypeIds: types.ListNull(types.StringType),
		}
	}
	stored := `"test.salesforce.com"`

	cases := map[string]struct {
		state    *OutboundIntegrationModel
		plan     *OutboundIntegrationModel
		answer   string
		wanted   []string
		requests int
	}{
		"the block is added without a host and All Quiet stores one": {integration(nil), integration(block(types.StringNull())), salesforceAnswer(stored),
			[]string{"All Quiet stores the login host test.salesforce.com", "resets", "web app", "does not show", "set login_host to test.salesforce.com"}, 1},
		"the block is added without a host and All Quiet stores none": {integration(nil), integration(block(types.StringNull())), salesforceAnswer(`null`), nil, 1},
		"the block is added with a host":                              {integration(nil), integration(block(types.StringValue("login.salesforce.com"))), salesforceAnswer(stored), nil, 0},
		"the state has the block, so the plan shows the host going":   {integration(block(types.StringValue("test.salesforce.com"))), integration(block(types.StringNull())), salesforceAnswer(stored), nil, 0},
		"no block in the configuration":                               {integration(nil), integration(nil), salesforceAnswer(stored), nil, 0},
		"a new integration":                                           {nil, integration(block(types.StringNull())), salesforceAnswer(stored), nil, 0},
		"All Quiet cannot be asked": {integration(nil), integration(block(types.StringNull())), "",
			[]string{"If All Quiet stores a login host", "resets", "web app", "does not show", "set login_host"}, 1},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if r.Method != http.MethodGet {
					t.Errorf("expected the plan to read only, got %s", r.Method)
				}
				if tc.answer == "" {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				_, _ = w.Write([]byte(tc.answer))
			}))
			defer server.Close()

			response := planOfSalesforceIntegration(t, NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test"), tc.state, tc.plan)

			if response.Diagnostics.HasError() {
				t.Fatalf("expected no error, got %v", response.Diagnostics)
			}
			var warnings []string
			for _, diagnostic := range response.Diagnostics.Warnings() {
				if strings.Contains(diagnostic.Summary(), "login host") {
					warnings = append(warnings, diagnostic.Summary()+"\n"+diagnostic.Detail())
				}
			}
			if requests != tc.requests {
				t.Errorf("expected %d requests to All Quiet, got %d", tc.requests, requests)
			}
			if tc.wanted == nil {
				if len(warnings) != 0 {
					t.Fatalf("expected no warning about the login host, got %v", warnings)
				}
				return
			}
			if len(warnings) != 1 {
				t.Fatalf("expected one warning about the login host, got %d", len(warnings))
			}
			for _, wanted := range tc.wanted {
				if !strings.Contains(warnings[0], wanted) {
					t.Errorf("expected the warning to hold %q, got %s", wanted, warnings[0])
				}
			}
		})
	}
}
