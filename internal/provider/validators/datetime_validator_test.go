package validators

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func validateDateTime(value types.String) *validator.StringResponse {
	response := &validator.StringResponse{}
	DateTime("Not a valid date").ValidateString(context.Background(), validator.StringRequest{Path: path.Root("start"), ConfigValue: value}, response)
	return response
}

func TestDateTime_AcceptsOnlyUtcTimesWithWholeSeconds(t *testing.T) {
	cases := map[string]struct {
		value   string
		refused bool
	}{
		"whole seconds in UTC":       {"2036-05-06T07:08:09Z", false},
		"fractions of a second":      {"2036-05-06T07:08:09.000Z", true},
		"one digit after the second": {"2036-05-06T07:08:09.5Z", true},
		"an offset":                  {"2036-05-06T08:08:09+01:00", true},
		"no Z":                       {"2036-05-06T07:08:09", true},
		"a date alone":               {"2036-05-06", true},
		"a space instead of the T":   {"2036-05-06 07:08:09Z", true},
		"a day that does not exist":  {"2036-02-30T07:08:09Z", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			diagnostics := validateDateTime(types.StringValue(tc.value)).Diagnostics
			if !tc.refused {
				if diagnostics.HasError() {
					t.Fatalf("expected %q to be accepted, got %v", tc.value, diagnostics)
				}
				return
			}
			if diagnostics.ErrorsCount() != 1 {
				t.Fatalf("expected %q to be refused with one error, got %v", tc.value, diagnostics)
			}
			detail := diagnostics.Errors()[0].Detail()
			if detail != "Not a valid date. "+DateTimeForm {
				t.Errorf("the error is not the constant text: %q", detail)
			}
			if strings.Contains(detail, tc.value) {
				t.Errorf("the error repeats the value: %q", detail)
			}
		})
	}
}

func TestDateTime_LeavesNullAndUnknownAlone(t *testing.T) {
	for name, value := range map[string]types.String{"null": types.StringNull(), "unknown": types.StringUnknown()} {
		t.Run(name, func(t *testing.T) {
			if diagnostics := validateDateTime(value).Diagnostics; diagnostics.HasError() {
				t.Fatalf("unexpected error: %v", diagnostics)
			}
		})
	}
}
