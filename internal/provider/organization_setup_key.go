package provider

import (
	"errors"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

const setupKeyNote = "**Needs an API key of the whole organization.** All Quiet accepts an API key of the organization, or of its root organization, that is not restricted to teams and, when it has scopes, has the scope for single sign-on and SCIM setup. A key that is restricted to teams is refused, and so is a personal access token: All Quiet refuses those on every request of this provider."

const setupKeyNeededDetail = "All Quiet refused the API key of this provider. Single sign-on and SCIM are set up with an API key of the organization, or of its root organization, that is not restricted to teams and, when it has scopes, has the scope for single sign-on and SCIM setup."

const personalAccessTokenDetail = " The key of this provider is a personal access token. All Quiet refuses a personal access token on every request that this provider sends: use an API key of the organization."

// What All Quiet answers to any request of this provider that carries a personal access token.
const personalAccessTokenAnswer = "Personal access tokens cannot set the provision flag"

var errSetupKeyNeeded = errors.New("an API key of the whole organization is needed")

type setupKeyNeededError struct{ answer error }

func (e setupKeyNeededError) Error() string        { return e.answer.Error() }
func (e setupKeyNeededError) Is(target error) bool { return target == errSetupKeyNeeded }

func setupKeyNeeded(answer error) error { return setupKeyNeededError{answer: answer} }

func setupJSON[T any](resp *http.Response, err error) (*T, error) {
	refused := err == nil && resp.StatusCode == http.StatusForbidden
	result, err := readJSON[T](resp, err)
	if refused {
		return nil, setupKeyNeeded(err)
	}
	return result, err
}

func setupErrorDetail(err error) string {
	if !errors.Is(err, errSetupKeyNeeded) {
		return err.Error()
	}
	detail := setupKeyNeededDetail
	if strings.Contains(err.Error(), personalAccessTokenAnswer) {
		detail += personalAccessTokenDetail
	}
	return detail + "\n\nAll Quiet answered:\n" + err.Error()
}

func addSetupError(diagnostics *diag.Diagnostics, summary string, err error) {
	diagnostics.AddError(summary, setupErrorDetail(err))
}
