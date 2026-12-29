package provider

import (
	"context"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func timeAttribute(t *testing.T, r frameworkresource.Resource, names []string) schema.StringAttribute {
	t.Helper()

	response := &frameworkresource.SchemaResponse{}
	r.Schema(context.Background(), frameworkresource.SchemaRequest{}, response)

	attributes := response.Schema.Attributes
	for _, name := range names[:len(names)-1] {
		switch nested := attributes[name].(type) {
		case schema.ListNestedAttribute:
			attributes = nested.NestedObject.Attributes
		case schema.SingleNestedAttribute:
			attributes = nested.Attributes
		default:
			t.Fatalf("%q has no nested attributes", name)
		}
	}

	attribute, isString := attributes[names[len(names)-1]].(schema.StringAttribute)
	if !isString {
		t.Fatalf("%v is no string attribute", names)
	}
	return attribute
}

func isRefusedByTheSchema(attribute schema.StringAttribute, value string) bool {
	response := &validator.StringResponse{}
	for _, check := range attribute.Validators {
		check.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("time"), ConfigValue: types.StringValue(value)}, response)
	}
	return response.Diagnostics.HasError()
}

func TestTimeAttributes_AcceptWhatAppliesAndRefuseWhatFailsTheApply(t *testing.T) {
	const wholeSeconds = "2036-05-06T07:08:09Z"
	const zerosOnly = "2036-05-06T07:08:09.000Z"
	const zeroAtTheEnd = "2036-05-06T07:08:09.120Z"
	const oneDigit = "2036-05-06T07:08:09.5Z"
	const threeDigits = "2036-05-06T07:08:09.123Z"
	const fourDigits = "2036-05-06T07:08:09.1234Z"
	const sevenDigits = "2036-05-06T07:08:09.1234567Z"
	const eightDigits = "2036-05-06T07:08:09.12345678Z"

	startAndEnd := [][]string{{"start"}, {"end"}}
	cases := map[string]struct {
		resource   frameworkresource.Resource
		attributes [][]string
		accepted   []string
		refused    []string
	}{
		"allquiet_service_maintenance": {
			resource:   NewServiceMaintenance(),
			attributes: startAndEnd,
			accepted:   []string{wholeSeconds},
			refused:    []string{zerosOnly, zeroAtTheEnd, oneDigit, threeDigits},
		},
		"allquiet_integration_maintenance_window": {
			resource:   NewIntegrationMaintenanceWindow(),
			attributes: startAndEnd,
			accepted:   []string{wholeSeconds, oneDigit, threeDigits, fourDigits, sevenDigits},
			refused:    []string{zerosOnly, zeroAtTheEnd, eightDigits},
		},
		"allquiet_team_maintenance_window": {
			resource:   NewTeamMaintenanceWindow(),
			attributes: startAndEnd,
			accepted:   []string{wholeSeconds, oneDigit, threeDigits, fourDigits, sevenDigits},
			refused:    []string{zerosOnly, zeroAtTheEnd, eightDigits},
		},
		"allquiet_on_call_override": {
			resource:   NewOnCallOverride(),
			attributes: startAndEnd,
			accepted:   []string{wholeSeconds, oneDigit, threeDigits, fourDigits, sevenDigits},
			refused:    []string{zerosOnly, zeroAtTheEnd, eightDigits},
		},
		"allquiet_routing": {
			resource: NewRouting(),
			attributes: [][]string{
				{"rules", "conditions", "date_restriction", "from"},
				{"rules", "conditions", "date_restriction", "until"},
			},
			accepted: []string{wholeSeconds, oneDigit, threeDigits},
			refused:  []string{zerosOnly, zeroAtTheEnd, fourDigits, sevenDigits},
		},
	}

	for resourceType, tc := range cases {
		for _, names := range tc.attributes {
			attribute := timeAttribute(t, tc.resource, names)
			name := names[len(names)-1]
			for _, value := range tc.accepted {
				if isRefusedByTheSchema(attribute, value) {
					t.Errorf("%s.%s refuses %q, which applies", resourceType, name, value)
				}
			}
			for _, value := range tc.refused {
				if !isRefusedByTheSchema(attribute, value) {
					t.Errorf("%s.%s accepts %q, which fails the apply", resourceType, name, value)
				}
			}
		}
	}
}

var wholeSecondsInAnExample = regexp.MustCompile(`(T\d\d:\d\d:\d\d)Z"`)

func withAFractionOfASecond(t *testing.T, example string) string {
	t.Helper()

	config := wholeSecondsInAnExample.ReplaceAllString(example, `${1}.5Z"`)
	if config == example {
		t.Fatal("the example holds no time")
	}
	return config
}

func TestAccTimeAttributes_AFractionTheApiReturnsUnchangedApplies(t *testing.T) {
	examples := map[string]func() string{
		"allquiet_integration_maintenance_window": testAccIntegrationMaintenanceWindowResourceExample,
		"allquiet_on_call_override":               testAccOnCallOverrideResourceExample,
		"allquiet_routing":                        testAccRoutingResourceExample,
	}

	for resourceType, example := range examples {
		t.Run(resourceType, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { testAccPreCheck(t) },
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{Config: withAFractionOfASecond(t, example())},
				},
			})
		})
	}
}
