package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

var errNotFound = errors.New("not found")

func readJSON[T any](resp *http.Response, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.Join(errNotFound, logErrorResponse(resp, nil))
	}
	if !isCreateSuccessStatus(resp.StatusCode) {
		return nil, logErrorResponse(resp, nil)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if err := refusalInSuccessfulAnswer(resp, body); err != nil {
		return nil, err
	}

	var result T
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// All Quiet can answer a refusal with a success status. Read into the expected type, such an answer would be an
// empty result.
func refusalInSuccessfulAnswer(resp *http.Response, body []byte) error {
	var envelope struct {
		Succeeded *bool                           `json:"succeeded"`
		Errors    []badRequestResultErrorResponse `json:"errors"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Succeeded == nil || *envelope.Succeeded {
		return nil
	}

	reasons := make([]string, 0, len(envelope.Errors))
	for _, reason := range envelope.Errors {
		if reason.Field == "" {
			reasons = append(reasons, reason.Description)
			continue
		}
		reasons = append(reasons, reason.Field+": "+reason.Description)
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "All Quiet gave no reason")
	}
	return fmt.Errorf("%s %s: refused by All Quiet\n%s", resp.Request.Method, resp.Request.URL.RequestURI(), strings.Join(reasons, "\n"))
}

func getJSON[T any](ctx context.Context, client *AllQuietAPIClient, path string) (*T, error) {
	return readJSON[T](client.get(ctx, path))
}
