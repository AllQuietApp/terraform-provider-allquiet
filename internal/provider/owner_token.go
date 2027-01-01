package provider

import (
	"errors"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

const ownerTokenNote = "**Needs the personal access token of an Owner.** All Quiet accepts only the personal access token of a user who is Owner of the organization. The token must not be restricted to teams and, when it has scopes, needs the scope for single sign-on and SCIM setup. An organization API key is refused. Configure a provider with such a token as `api_key`, for example under an `alias`, and use it for this resource with `provider = allquiet.<alias>`."

const ownerTokenNeededDetail = "All Quiet refused the request. Single sign-on and SCIM are set up only with the personal access token of a user who is Owner of the organization. The token must not be restricted to teams and, when it has scopes, needs the scope for single sign-on and SCIM setup. An organization API key is refused. Configure a provider with such a token as api_key, for example under an alias, and use it for this resource."

var errOwnerTokenNeeded = errors.New("the personal access token of an Owner is needed")

func ownerTokenJSON[T any](resp *http.Response, err error) (*T, error) {
	refused := err == nil && resp.StatusCode == http.StatusForbidden
	result, err := readJSON[T](resp, err)
	if refused {
		return nil, ownerTokenNeeded(err)
	}
	return result, err
}

type ownerTokenNeededError struct{ answer error }

func (e ownerTokenNeededError) Error() string        { return e.answer.Error() }
func (e ownerTokenNeededError) Is(target error) bool { return target == errOwnerTokenNeeded }

func ownerTokenNeeded(answer error) error { return ownerTokenNeededError{answer: answer} }

func addOwnerTokenError(diagnostics *diag.Diagnostics, summary string, err error) {
	if errors.Is(err, errOwnerTokenNeeded) {
		diagnostics.AddError(summary, ownerTokenNeededDetail+"\n\nAll Quiet answered:\n"+err.Error())
		return
	}
	diagnostics.AddError(summary, err.Error())
}
