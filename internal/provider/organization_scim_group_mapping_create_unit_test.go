package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestScimGroupMappingCreate_OnlyAStoredMappingThatDiffersFromThePlanIsInTheWay(t *testing.T) {
	engineeringAsMember := scimGroupMappingEntry{GroupId: engineeringGroup, TeamIds: []string{firstTeam}, TeamRole: pointerTo("Member")}
	planOfEngineering := OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: mappedGroups(
		mappedGroup(strings.ToUpper(engineeringGroup), stringSet(firstTeam), types.StringValue("Member"), types.StringNull()))}
	emptyPlan := OrganizationScimGroupMappingModel{Automatic: noAutomaticMapping(), GroupMappings: noMappedGroups()}
	automaticPlan := OrganizationScimGroupMappingModel{Automatic: automaticMapping(types.StringNull(), types.StringValue("Member"), types.StringNull()), GroupMappings: noMappedGroups()}

	for name, testCase := range map[string]struct {
		stored  scimGroupMappingResponse
		plan    OrganizationScimGroupMappingModel
		isInWay bool
	}{
		"nothing stored":                         {scimGroupMappingResponse{GroupMappings: []scimGroupMappingEntry{}}, planOfEngineering, false},
		"nothing stored, empty texts":            {scimGroupMappingResponse{DefaultTeamRole: pointerTo("")}, planOfEngineering, false},
		"the stored mapping is the plan":         {scimGroupMappingResponse{GroupMappings: []scimGroupMappingEntry{engineeringAsMember}}, planOfEngineering, false},
		"the stored automatic one is the plan":   {scimGroupMappingResponse{AutoMappingEnabled: true, AutoMappingFilter: pointerTo(""), DefaultTeamRole: pointerTo("Member")}, automaticPlan, false},
		"another group is stored":                {scimGroupMappingResponse{GroupMappings: []scimGroupMappingEntry{{GroupId: operationsGroup, OrganizationRole: pointerTo("Owner")}}}, planOfEngineering, true},
		"another role is stored":                 {scimGroupMappingResponse{GroupMappings: []scimGroupMappingEntry{{GroupId: engineeringGroup, TeamIds: []string{firstTeam}, TeamRole: pointerTo("Administrator")}}}, planOfEngineering, true},
		"a mapping is stored, the plan is empty": {scimGroupMappingResponse{GroupMappings: []scimGroupMappingEntry{engineeringAsMember}}, emptyPlan, true},
		"an automatic one is stored":             {scimGroupMappingResponse{AutoMappingEnabled: true, DefaultTeamRole: pointerTo("Member")}, planOfEngineering, true},
	} {
		isInWay, diagnostics := storedScimGroupMappingIsInTheWay(context.Background(), &testCase.stored, testCase.plan)
		if diagnostics.HasError() || isInWay != testCase.isInWay {
			t.Errorf("%s: in the way = %t %s", name, isInWay, diagnostics)
		}
	}
}

type scimGroupMappingAnswers struct {
	stored     string
	saveStatus int
	saveBody   string
	saves      int
}

func (answers *scimGroupMappingAnswers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodPut {
		answers.saves++
		w.WriteHeader(answers.saveStatus)
		_, _ = w.Write([]byte(answers.saveBody))
		return
	}
	_, _ = w.Write([]byte(answers.stored))
}

func scimGroupMappingAgainst(t *testing.T, answers *scimGroupMappingAnswers) *OrganizationScimGroupMapping {
	t.Helper()
	server := httptest.NewServer(answers)
	t.Cleanup(server.Close)
	return &OrganizationScimGroupMapping{client: NewAllQuietAPIClient("EXAMPLE_SECRET_key", server.URL, nil, "test")}
}

func planOfOneScimGroup() OrganizationScimGroupMappingModel {
	return OrganizationScimGroupMappingModel{
		OrganizationId: types.StringValue("organization"), Automatic: noAutomaticMapping(),
		GroupMappings: mappedGroups(mappedGroup(engineeringGroup, types.SetNull(types.StringType), types.StringNull(), types.StringValue("Member"))),
	}
}

func detailsOf(diagnostics diag.Diagnostics) string {
	var text strings.Builder
	for _, diagnostic := range diagnostics {
		text.WriteString(diagnostic.Summary() + "\n" + diagnostic.Detail() + "\n")
	}
	return text.String()
}

func TestScimGroupMappingCreate_AStoredMappingThatDiffersIsNotReplacedAndTheErrorAsksForAnImport(t *testing.T) {
	answers := &scimGroupMappingAnswers{stored: `{"autoMappingEnabled":false,"groupMappings":[{"groupId":"` + operationsGroup + `","teamIds":[],"organizationRole":"Owner"}]}`, saveStatus: http.StatusOK, saveBody: `{}`}
	plan := planOfOneScimGroup()
	var diagnostics diag.Diagnostics

	created := scimGroupMappingAgainst(t, answers).create(context.Background(), &plan, &diagnostics)

	if created || answers.saves != 0 {
		t.Fatalf("a stored mapping must not be replaced by a create, saves: %d", answers.saves)
	}
	text := detailsOf(diagnostics)
	for _, expected := range []string{"terraform import", "organization", "memberships", "no plan"} {
		if !strings.Contains(text, expected) {
			t.Errorf("the diagnostic lacks %q: %s", expected, text)
		}
	}
}

func TestScimGroupMappingCreate_WithoutAStoredMappingTheCreateSaves(t *testing.T) {
	answers := &scimGroupMappingAnswers{stored: `{"autoMappingEnabled":false,"groupMappings":[]}`, saveStatus: http.StatusOK, saveBody: `{"autoMappingEnabled":false,"groupMappings":[],"changes":{"organizationMembershipsAdded":2}}`}
	plan := planOfOneScimGroup()
	var diagnostics diag.Diagnostics

	if created := scimGroupMappingAgainst(t, answers).create(context.Background(), &plan, &diagnostics); !created || answers.saves != 1 {
		t.Errorf("saves: %d, %s", answers.saves, detailsOf(diagnostics))
	}
}

func TestScimGroupMappingSave_AFailureThatIsNoRefusalSaysThatTheMappingMayBePartlyApplied(t *testing.T) {
	for name, testCase := range map[string]struct {
		status      int
		body        string
		mayBeStored bool
	}{
		"500": {http.StatusInternalServerError, `broken`, true},
		"502": {http.StatusBadGateway, ``, true},
		"400": {http.StatusBadRequest, `{"succeeded":false,"errors":[{"description":"Not like this"}]}`, false},
		"403": {http.StatusForbidden, `{"succeeded":false,"errors":[{"description":"Forbidden"}]}`, false},
	} {
		answers := &scimGroupMappingAnswers{saveStatus: testCase.status, saveBody: testCase.body}
		plan := planOfOneScimGroup()
		var diagnostics diag.Diagnostics

		saved := scimGroupMappingAgainst(t, answers).save(context.Background(), &plan, &diagnostics)

		text := detailsOf(diagnostics)
		says := strings.Contains(text, "may be stored and only partly applied") && strings.Contains(text, "terraform apply -replace=") && strings.Contains(text, "no change")
		if saved || says != testCase.mayBeStored {
			t.Errorf("%s: %s", name, text)
		}
	}
}

func TestScimGroupMappingDelete_TheWarningSaysThatALaterCreateWithAnotherMappingNeedsAnImport(t *testing.T) {
	var response resource.DeleteResponse
	(&OrganizationScimGroupMapping{}).Delete(context.Background(), resource.DeleteRequest{}, &response)

	text := detailsOf(response.Diagnostics)
	for _, expected := range []string{"stays in All Quiet", "different mapping is refused", "imported", "-replace"} {
		if !strings.Contains(text, expected) {
			t.Errorf("the warning lacks %q: %s", expected, text)
		}
	}
}
