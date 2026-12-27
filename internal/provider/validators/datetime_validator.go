package validators

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

const dateTimeLayout = "2006-01-02T15:04:05Z"

// DateTimeForm is the constant second half of the error for a time in another form.
const DateTimeForm = "Expected a time in UTC in the form YYYY-MM-DDTHH:MM:SSZ, without fractions of a second and without an offset, for example 2035-01-13T22:00:00Z."

type dateTimeValidator struct {
	message string
}

func (v dateTimeValidator) Description(_ context.Context) string {
	return v.message
}

func (v dateTimeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v dateTimeValidator) ValidateString(ctx context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}

	if !isUtcTimeWithWholeSeconds(request.ConfigValue.ValueString()) {
		response.Diagnostics.AddAttributeError(
			request.Path,
			"Invalid Date Format",
			fmt.Sprintf("%s. %s", v.message, DateTimeForm),
		)
	}
}

// time.Parse reads fractions of a second also where the layout has none, and All Quiet stores a time without
// them. A value that differs from what is stored fails the apply after the create, so it is refused here.
func isUtcTimeWithWholeSeconds(value string) bool {
	parsed, err := time.Parse(dateTimeLayout, value)
	return err == nil && parsed.Format(dateTimeLayout) == value
}

func DateTime(message string) dateTimeValidator {
	return dateTimeValidator{
		message: message,
	}
}
