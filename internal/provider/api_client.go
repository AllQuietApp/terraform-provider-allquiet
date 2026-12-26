package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const organizationIdQueryParameter = "organizationId"

type AuthTransport struct {
	APIKey    string
	UserAgent string
	Transport http.RoundTripper
	BasicAuth *BasicAuth
}

type BasicAuth struct {
	Username string
	Password string
}

func (t *AuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {

	if t.BasicAuth != nil {
		req.SetBasicAuth(t.BasicAuth.Username, t.BasicAuth.Password)
	}

	if t.UserAgent != "" {
		req.Header.Set("User-Agent", t.UserAgent)
	}

	req.Header.Add("X-Authorization", t.APIKey)
	return t.Transport.RoundTrip(req)
}

type AllQuietAPIClient struct {
	APIKey         string
	EndpointURL    string
	OrganizationId string
	HTTPClient     *http.Client
}

func NewAllQuietAPIClient(apiKey, endpointURL string, basicAuth *BasicAuth, providerVersion string) *AllQuietAPIClient {
	authTransport := &AuthTransport{
		APIKey:    apiKey,
		UserAgent: providerHTTPUserAgent(providerVersion),
		Transport: http.DefaultTransport,
		BasicAuth: basicAuth,
	}

	return &AllQuietAPIClient{
		APIKey:      apiKey,
		EndpointURL: endpointURL,
		HTTPClient: &http.Client{
			Transport: newThrottledTransport(authTransport),
		},
	}
}

func providerHTTPUserAgent(version string) string {
	if version == "" {
		version = "unknown"
	}
	return "terraform-provider-allquiet/" + version
}

func (c *AllQuietAPIClient) newRequest(ctx context.Context, method, path string, data interface{}) (*http.Request, error) {
	var buf bytes.Buffer
	if data != nil {
		err := json.NewEncoder(&buf).Encode(data)
		if err != nil {
			return nil, err
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, c.EndpointURL+path, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	c.addOrganizationId(req.URL)
	return req, nil
}

// post sends a POST request with the given data as JSON.
func (c *AllQuietAPIClient) addOrganizationId(requestURL *url.URL) {
	if c.OrganizationId == "" {
		return
	}
	for name := range requestURL.Query() {
		if strings.EqualFold(name, organizationIdQueryParameter) {
			return
		}
	}
	parameter := organizationIdQueryParameter + "=" + url.QueryEscape(c.OrganizationId)
	if requestURL.RawQuery != "" {
		parameter = requestURL.RawQuery + "&" + parameter
	}
	requestURL.RawQuery = parameter
}

func (c *AllQuietAPIClient) post(ctx context.Context, path string, data interface{}) (*http.Response, error) {

	tflog.Trace(ctx, "%POST "+path)
	req, err := c.newRequest(ctx, "POST", path, data)
	if err != nil {
		return nil, err
	}

	return c.HTTPClient.Do(req)
}

// post sends a PUT request with the given data as JSON.
func (c *AllQuietAPIClient) put(ctx context.Context, path string, data interface{}) (*http.Response, error) {
	tflog.Trace(ctx, "PUT "+path)
	req, err := c.newRequest(ctx, "PUT", path, data)
	if err != nil {
		return nil, err
	}

	return c.HTTPClient.Do(req)
}

// post sends a POST request with the given data as JSON.
func (c *AllQuietAPIClient) get(ctx context.Context, path string) (*http.Response, error) {

	tflog.Trace(ctx, "GET "+path)

	req, err := c.newRequest(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}

	return c.HTTPClient.Do(req)
}

// post sends a DELETE request with the given data as JSON.
func (c *AllQuietAPIClient) delete(ctx context.Context, path string) (*http.Response, error) {
	tflog.Trace(ctx, "DELETE "+path)
	req, err := c.newRequest(ctx, "DELETE", path, nil)
	if err != nil {
		return nil, err
	}

	return c.HTTPClient.Do(req)
}
