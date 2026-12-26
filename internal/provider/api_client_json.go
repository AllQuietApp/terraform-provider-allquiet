package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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

	var result T
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

func getJSON[T any](ctx context.Context, client *AllQuietAPIClient, path string) (*T, error) {
	return readJSON[T](client.get(ctx, path))
}
