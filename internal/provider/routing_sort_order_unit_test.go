package provider

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func routingSortOrderAttribute(t *testing.T) resourceschema.Int64Attribute {
	t.Helper()
	var response resource.SchemaResponse
	NewRouting().Schema(context.Background(), resource.SchemaRequest{}, &response)
	attribute, ok := response.Schema.Attributes["sort_order"].(resourceschema.Int64Attribute)
	if !ok {
		t.Fatalf("sort_order is a %T", response.Schema.Attributes["sort_order"])
	}
	return attribute
}

func TestRoutingRequest_SendsTheSortOrderOnlyWhenConfigured(t *testing.T) {
	cases := map[string]struct {
		sortOrder types.Int64
		wanted    []string
		notWanted []string
	}{
		"a number":                        {types.Int64Value(5), []string{`"sortOrder":5`}, nil},
		"zero is a number":                {types.Int64Value(0), []string{`"sortOrder":0`}, nil},
		"a negative number":               {types.Int64Value(-7), []string{`"sortOrder":-7`}, nil},
		"left out when not configured":    {types.Int64Unknown(), []string{`"displayName"`}, []string{"sortOrder"}},
		"left out when nothing is stored": {types.Int64Null(), []string{`"displayName"`}, []string{"sortOrder"}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			body := requestJSON(t, mapRoutingCreateRequest(&RoutingModel{DisplayName: types.StringValue("Ordered"), SortOrder: tc.sortOrder}))
			assertRequest(t, body, tc.wanted, tc.notWanted)
		})
	}
}

func TestRoutingResponse_ReadsTheSortOrder(t *testing.T) {
	cases := map[string]struct {
		response string
		expected types.Int64
	}{
		"a number":         {`{"id":"1","displayName":"Ordered","teamId":"2","sortOrder":7,"rules":[]}`, types.Int64Value(7)},
		"zero":             {`{"id":"1","displayName":"Ordered","teamId":"2","sortOrder":0,"rules":[]}`, types.Int64Value(0)},
		"no number":        {`{"id":"1","displayName":"Ordered","teamId":"2","rules":[]}`, types.Int64Null()},
		"an explicit null": {`{"id":"1","displayName":"Ordered","teamId":"2","sortOrder":null,"rules":[]}`, types.Int64Null()},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var response routingResponse
			if err := json.Unmarshal([]byte(tc.response), &response); err != nil {
				t.Fatal(err)
			}
			model := RoutingModel{SortOrder: types.Int64Value(99)}

			mapRoutingResponseToModel(context.Background(), &response, &model)

			if !model.SortOrder.Equal(tc.expected) {
				t.Errorf("expected %s, got %s", tc.expected, model.SortOrder)
			}
		})
	}
}

func TestRoutingSortOrder_IsOptionalAndKeptByAllQuiet(t *testing.T) {
	attribute := routingSortOrderAttribute(t)

	if !attribute.Optional || !attribute.Computed || attribute.Required || attribute.Sensitive {
		t.Errorf("expected sort_order to be optional and computed, got optional %t, computed %t, required %t, sensitive %t", attribute.Optional, attribute.Computed, attribute.Required, attribute.Sensitive)
	}
	for _, said := range []string{"lowest", "last", "display name", "same number", "keeps"} {
		if !strings.Contains(attribute.MarkdownDescription, said) {
			t.Errorf("the description of sort_order does not say %q: %s", said, attribute.MarkdownDescription)
		}
	}
}

func TestRoutingSortOrder_ALeftOutNumberPlansWhatIsStored(t *testing.T) {
	existing := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})}
	beingCreated := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{}, nil)}
	cases := map[string]struct {
		state    tfsdk.State
		config   types.Int64
		stored   types.Int64
		planned  types.Int64
		expected types.Int64
	}{
		"left out, a number is stored":        {existing, types.Int64Null(), types.Int64Value(5), types.Int64Unknown(), types.Int64Value(5)},
		"left out, zero is stored":            {existing, types.Int64Null(), types.Int64Value(0), types.Int64Unknown(), types.Int64Value(0)},
		"left out, nothing is stored":         {existing, types.Int64Null(), types.Int64Null(), types.Int64Unknown(), types.Int64Null()},
		"left out of a new routing":           {beingCreated, types.Int64Null(), types.Int64Null(), types.Int64Unknown(), types.Int64Unknown()},
		"configured":                          {existing, types.Int64Value(3), types.Int64Value(5), types.Int64Value(3), types.Int64Value(3)},
		"configured with a value not yet set": {existing, types.Int64Unknown(), types.Int64Value(5), types.Int64Unknown(), types.Int64Unknown()},
	}

	attribute := routingSortOrderAttribute(t)
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			request := planmodifier.Int64Request{Path: path.Root("sort_order"), State: tc.state, ConfigValue: tc.config, StateValue: tc.stored, PlanValue: tc.planned}
			response := planmodifier.Int64Response{PlanValue: request.PlanValue}

			for _, modifier := range attribute.PlanModifiers {
				modifier.PlanModifyInt64(context.Background(), request, &response)
			}

			if !response.PlanValue.Equal(tc.expected) {
				t.Errorf("expected %s to be planned, got %s", tc.expected, response.PlanValue)
			}
		})
	}
}

func TestRoutingSortOrder_AcceptsOnlyTheRangeOfAllQuiet(t *testing.T) {
	cases := map[string]struct {
		sortOrder int64
		refused   bool
	}{
		"the lowest":      {-1_000_000, false},
		"the highest":     {1_000_000, false},
		"zero":            {0, false},
		"below the range": {-1_000_001, true},
		"above the range": {1_000_001, true},
	}

	attribute := routingSortOrderAttribute(t)
	if len(attribute.Validators) == 0 {
		t.Fatal("sort_order has no validator")
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			request := validator.Int64Request{Path: path.Root("sort_order"), ConfigValue: types.Int64Value(tc.sortOrder)}
			var response validator.Int64Response

			for _, check := range attribute.Validators {
				check.ValidateInt64(context.Background(), request, &response)
			}

			if response.Diagnostics.HasError() != tc.refused {
				t.Errorf("expected refused %t, got %s", tc.refused, response.Diagnostics)
			}
		})
	}
}

func TestRoutingDataSource_ShowsTheSortOrder(t *testing.T) {
	var response datasource.SchemaResponse
	NewRoutingDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &response)

	attribute, ok := response.Schema.Attributes["sort_order"].(datasourceschema.Int64Attribute)
	if !ok {
		t.Fatalf("sort_order is a %T", response.Schema.Attributes["sort_order"])
	}
	if !attribute.Computed || attribute.Optional {
		t.Errorf("expected sort_order of the data source to be read-only, got computed %t, optional %t", attribute.Computed, attribute.Optional)
	}
}
