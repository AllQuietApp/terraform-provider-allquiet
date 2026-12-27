package validators

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

const dateTimeLayout = "2006-01-02T15:04:05Z"

// DateTimeForm is the constant second half of the error for a time that needs whole seconds.
const DateTimeForm = "Expected a time in UTC in the form YYYY-MM-DDTHH:MM:SSZ, without fractions of a second and without an offset, for example 2035-01-13T22:00:00Z."

// DateTimeWithFractionForm is the constant second half of the error for a time that may have a fraction of a second.
func DateTimeWithFractionForm(fractionDigits int) string {
	return fmt.Sprintf("Expected a time in UTC in the form YYYY-MM-DDTHH:MM:SSZ, without an offset, for example 2035-01-13T22:00:00Z. A fraction of a second is accepted with at most %d digits and without a zero at its end, for example 2035-01-13T22:00:00.5Z.", fractionDigits)
}

type dateTimeValidator struct {
	message        string
	fractionDigits int
}

func (v dateTimeValidator) Description(_ context.Context) string {
	return v.message
}

func (v dateTimeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v dateTimeValidator) form() string {
	if v.fractionDigits == 0 {
		return DateTimeForm
	}
	return DateTimeWithFractionForm(v.fractionDigits)
}

func (v dateTimeValidator) ValidateString(ctx context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}

	if !isUtcTime(request.ConfigValue.ValueString(), v.fractionDigits) {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid Date Format",
			fmt.Sprintf("%s. %s", v.message, v.form()),
		)
	}
}

// All Quiet returns the fraction of a second without the zeros at its end and with a limited number of digits.
// A time that it returns differently from the configuration fails the apply after the create, and every
// further apply deletes and creates the resource again, so such a time is refused here.
func isUtcTime(value string, fractionDigits int) bool {
	withoutZone, isUtc := strings.CutSuffix(value, "Z")
	if !isUtc {
		return false
	}

	wholeSeconds, fraction, hasFraction := strings.Cut(withoutZone, ".")
	if hasFraction && !isFractionReturnedUnchanged(fraction, fractionDigits) {
		return false
	}

	return isUtcTimeWithWholeSeconds(wholeSeconds + "Z")
}

func isFractionReturnedUnchanged(fraction string, fractionDigits int) bool {
	if fraction == "" || len(fraction) > fractionDigits || strings.HasSuffix(fraction, "0") {
		return false
	}

	for _, digit := range fraction {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// time.Parse reads a fraction of a second, after a point or a comma, also where the layout has none, so the
// value has to equal what the layout writes for it.
func isUtcTimeWithWholeSeconds(value string) bool {
	parsed, err := time.Parse(dateTimeLayout, value)
	return err == nil && parsed.Format(dateTimeLayout) == value
}

// DateTime accepts a time in UTC with whole seconds.
func DateTime(message string) dateTimeValidator {
	return dateTimeValidator{
		message: message,
	}
}

// DateTimeWithFraction accepts a time in UTC with whole seconds or with a fraction of a second that All Quiet
// returns as it was written: at most fractionDigits digits, the last of them not a zero.
func DateTimeWithFraction(message string, fractionDigits int) dateTimeValidator {
	return dateTimeValidator{
		message:        message,
		fractionDigits: fractionDigits,
	}
}
