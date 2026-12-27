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

func TestDateTimeWithFraction_AcceptsAFractionThatIsReturnedUnchanged(t *testing.T) {
	cases := map[string]struct {
		value          string
		fractionDigits int
		refused        bool
	}{
		"whole seconds in UTC":               {"2036-05-06T07:08:09Z", 3, false},
		"one digit":                          {"2036-05-06T07:08:09.5Z", 3, false},
		"as many digits as are returned":     {"2036-05-06T07:08:09.123Z", 3, false},
		"seven digits where seven come back": {"2036-05-06T07:08:09.1234567Z", 7, false},
		"zeros only":                         {"2036-05-06T07:08:09.000Z", 3, true},
		"a zero at the end":                  {"2036-05-06T07:08:09.120Z", 3, true},
		"a zero at the end of four digits":   {"2036-05-06T07:08:09.1230Z", 7, true},
		"more digits than are returned":      {"2036-05-06T07:08:09.1234Z", 3, true},
		"eight digits":                       {"2036-05-06T07:08:09.12345678Z", 7, true},
		"a point without a digit":            {"2036-05-06T07:08:09.Z", 3, true},
		"a comma":                            {"2036-05-06T07:08:09,5Z", 3, true},
		"a fraction that is no number":       {"2036-05-06T07:08:09.1a3Z", 3, true},
		"two points":                         {"2036-05-06T07:08:09.1.3Z", 3, true},
		"an offset":                          {"2036-05-06T08:08:09.5+01:00", 3, true},
		"no Z":                               {"2036-05-06T07:08:09.5", 3, true},
		"a date alone":                       {"2036-05-06", 3, true},
		"a day that does not exist":          {"2036-02-30T07:08:09.5Z", 3, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			response := &validator.StringResponse{}
			DateTimeWithFraction("Not a valid date", tc.fractionDigits).ValidateString(context.Background(), validator.StringRequest{Path: path.Root("start"), ConfigValue: types.StringValue(tc.value)}, response)
			diagnostics := response.Diagnostics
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
			if detail != "Not a valid date. "+DateTimeWithFractionForm(tc.fractionDigits) {
				t.Errorf("the error is not the constant text: %q", detail)
			}
			if strings.Contains(detail, tc.value) {
				t.Errorf("the error repeats the value: %q", detail)
			}
		})
	}
}
