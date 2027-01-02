package provider

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

type singleSignOnRequestBody struct {
	Authority             string   `json:"authority"`
	ClientId              string   `json:"clientId"`
	ClientSecret          string   `json:"clientSecret"`
	ClientSecretExpiresAt *string  `json:"clientSecretExpiresAt"`
	Domains               []string `json:"domains"`
	BreakGlassEmails      []string `json:"breakGlassEmails"`
	Scopes                []string `json:"scopes"`
}

type singleSignOnRequestResponse struct {
	Id                     string                            `json:"id"`
	Status                 string                            `json:"status"`
	Authority              string                            `json:"authority"`
	ClientId               string                            `json:"clientId"`
	HasClientSecret        *bool                             `json:"hasClientSecret"`
	ClientSecretExpiresAt  *string                           `json:"clientSecretExpiresAt"`
	Domains                []string                          `json:"domains"`
	BreakGlassEmails       []string                          `json:"breakGlassEmails"`
	Scopes                 []string                          `json:"scopes"`
	ExpiresAt              *string                           `json:"expiresAt"`
	CreatedAt              *string                           `json:"createdAt"`
	NeedsOwnerConfirmation bool                              `json:"needsOwnerConfirmation"`
	OwnerConfirmedAt       *string                           `json:"ownerConfirmedAt"`
	Verification           *singleSignOnVerificationResponse `json:"verification"`
}

type singleSignOnVerificationResponse struct {
	Domains                          []singleSignOnDomainVerification     `json:"domains"`
	BreakGlassEmails                 []singleSignOnBreakGlassVerification `json:"breakGlassEmails"`
	AllDomainsVerified               bool                                 `json:"allDomainsVerified"`
	AllBreakGlassEmailsVerified      bool                                 `json:"allBreakGlassEmailsVerified"`
	HasBreakGlassOwnerOrBillableUser bool                                 `json:"hasBreakGlassOwnerOrBillableUser"`
	IsReadyForAutomaticApproval      bool                                 `json:"isReadyForAutomaticApproval"`
	AutomaticApprovalBlockedReason   *string                              `json:"automaticApprovalBlockedReason"`
}

type singleSignOnDomainVerification struct {
	Domain         string  `json:"domain"`
	TxtRecordValue *string `json:"txtRecordValue"`
	VerifiedAt     *string `json:"verifiedAt"`
}

type singleSignOnBreakGlassVerification struct {
	Email  string `json:"email"`
	Status string `json:"status"`
}

type singleSignOnTenantResponse struct {
	Id                    string   `json:"id"`
	DisplayName           *string  `json:"displayName"`
	Authority             string   `json:"authority"`
	ClientId              string   `json:"clientId"`
	HasClientSecret       *bool    `json:"hasClientSecret"`
	ClientSecretExpiresAt *string  `json:"clientSecretExpiresAt"`
	Domains               []string `json:"domains"`
	BreakGlassEmails      []string `json:"breakGlassEmails"`
	Scopes                []string `json:"scopes"`
	RequestedAt           *string  `json:"requestedAt"`
	ApprovedAt            *string  `json:"approvedAt"`
}

// What All Quiet holds for the single sign-on of an organization: a request that waits for approval, a sign-in
// tenant, both while a changed configuration waits, or neither.
type singleSignOnOfOrganization struct {
	Request *singleSignOnRequestResponse
	Tenant  *singleSignOnTenantResponse
}

func singleSignOnRequestPath(organizationId string) string {
	return "/organizations/" + url.PathEscape(organizationId) + "/open-id-connect-tenant-request"
}

func singleSignOnTenantPath(organizationId string) string {
	return "/organizations/" + url.PathEscape(organizationId) + "/open-id-connect-tenant"
}

func (c *AllQuietAPIClient) SubmitSingleSignOnRequest(ctx context.Context, organizationId string, body *singleSignOnRequestBody) (*singleSignOnRequestResponse, error) {
	return setupJSON[singleSignOnRequestResponse](c.post(ctx, singleSignOnRequestPath(organizationId), body))
}

func (c *AllQuietAPIClient) ReadSingleSignOn(ctx context.Context, organizationId string) (*singleSignOnOfOrganization, error) {
	request, err := setupJSON[singleSignOnRequestResponse](c.get(ctx, singleSignOnRequestPath(organizationId)))
	if err != nil && !errors.Is(err, errNotFound) {
		return nil, err
	}
	tenant, err := setupJSON[singleSignOnTenantResponse](c.get(ctx, singleSignOnTenantPath(organizationId)))
	if err != nil && !errors.Is(err, errNotFound) {
		return nil, err
	}
	return &singleSignOnOfOrganization{Request: request, Tenant: tenant}, nil
}

// Answers false when no request was waiting.
func (c *AllQuietAPIClient) CancelSingleSignOnRequest(ctx context.Context, organizationId string) (bool, error) {
	resp, err := c.delete(ctx, singleSignOnRequestPath(organizationId))
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode == http.StatusForbidden {
		return false, setupKeyNeeded(logErrorResponse(resp, nil))
	}
	if !isDeleteSuccessStatus(resp.StatusCode) {
		return false, logErrorResponse(resp, nil)
	}
	return true, nil
}
