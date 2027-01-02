package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const singleSignOnScopesMaxLength = 1000

const (
	singleSignOnStatusPending    = "Pending"
	singleSignOnStatusActive     = "Active"
	singleSignOnStatusNotWaiting = "NotWaiting"
)

type OrganizationSingleSignOnModel struct {
	Id                    types.String `tfsdk:"id"`
	OrganizationId        types.String `tfsdk:"organization_id"`
	Authority             types.String `tfsdk:"authority"`
	ClientId              types.String `tfsdk:"client_id"`
	ClientSecret          types.String `tfsdk:"client_secret"`
	ClientSecretExpiresAt types.String `tfsdk:"client_secret_expires_at"`
	Domains               types.Set    `tfsdk:"domains"`
	BreakGlassEmails      types.Set    `tfsdk:"break_glass_emails"`
	Scopes                types.List   `tfsdk:"scopes"`
	Status                types.String `tfsdk:"status"`
	DnsTxtRecords         types.Map    `tfsdk:"dns_txt_records"`
	Request               types.Object `tfsdk:"request"`
	ActiveTenant          types.Object `tfsdk:"active_tenant"`
}

var singleSignOnRequestAttributes = map[string]attr.Type{
	"id":                                     types.StringType,
	"created_at":                             types.StringType,
	"expires_at":                             types.StringType,
	"verified_domains":                       types.SetType{ElemType: types.StringType},
	"break_glass_email_states":               types.MapType{ElemType: types.StringType},
	"all_domains_verified":                   types.BoolType,
	"all_break_glass_emails_verified":        types.BoolType,
	"has_break_glass_owner_or_billable_user": types.BoolType,
	"is_ready_for_automatic_approval":        types.BoolType,
	"automatic_approval_blocked_reason":      types.StringType,
	"needs_owner_confirmation":               types.BoolType,
	"owner_confirmed_at":                     types.StringType,
}

var singleSignOnTenantAttributes = map[string]attr.Type{
	"id":                       types.StringType,
	"display_name":             types.StringType,
	"authority":                types.StringType,
	"client_id":                types.StringType,
	"client_secret_expires_at": types.StringType,
	"domains":                  types.SetType{ElemType: types.StringType},
	"break_glass_emails":       types.SetType{ElemType: types.StringType},
	"scopes":                   types.ListType{ElemType: types.StringType},
	"requested_at":             types.StringType,
	"approved_at":              types.StringType,
}

type singleSignOnReadOutcome int

const (
	singleSignOnIsGone singleSignOnReadOutcome = iota
	singleSignOnWaits
	singleSignOnIsActive
	singleSignOnRequestEndedWithoutApproval
)

// The arguments in the state are what was asked for last: those of the request while one waits, otherwise those of
// the sign-in tenant. requestCreatedAt is the creation time of the request this resource submitted last. All Quiet
// reports no request that ended, but a tenant carries the creation time of the request it was approved from.
func singleSignOnAfterRead(ctx context.Context, prior OrganizationSingleSignOnModel, remote *singleSignOnOfOrganization, requestCreatedAt string) (OrganizationSingleSignOnModel, singleSignOnReadOutcome) {
	state := prior
	state.ActiveTenant = singleSignOnTenantObject(remote.Tenant)

	if request := remote.Request; request != nil {
		state.Authority = types.StringValue(request.Authority)
		state.ClientId = types.StringValue(request.ClientId)
		state.ClientSecret = credentialAfterRead(prior.ClientSecret, request.HasClientSecret)
		state.ClientSecretExpiresAt = sameMomentKeepsItsSpelling(prior.ClientSecretExpiresAt, request.ClientSecretExpiresAt)
		state.Domains = stringSetOf(request.Domains)
		state.BreakGlassEmails = stringSetOf(request.BreakGlassEmails)
		state.Scopes = stringListOf(request.Scopes)
		state.Status = types.StringValue(singleSignOnStatusPending)
		state.Request = singleSignOnRequestObject(request)
		state.DnsTxtRecords = txtRecordsOf(request, prior.DnsTxtRecords)
		return state, singleSignOnWaits
	}

	tenant := remote.Tenant
	if tenant == nil {
		return state, singleSignOnIsGone
	}

	state.Authority = types.StringValue(tenant.Authority)
	state.ClientId = types.StringValue(tenant.ClientId)
	state.ClientSecret = credentialAfterRead(prior.ClientSecret, tenant.HasClientSecret)
	state.ClientSecretExpiresAt = sameMomentKeepsItsSpelling(prior.ClientSecretExpiresAt, tenant.ClientSecretExpiresAt)
	state.Domains = stringSetOf(tenant.Domains)
	state.BreakGlassEmails = stringSetOf(tenant.BreakGlassEmails)
	state.Scopes = stringListOf(tenant.Scopes)
	state.Status = types.StringValue(singleSignOnStatusActive)
	state.Request = types.ObjectNull(singleSignOnRequestAttributes)
	state.DnsTxtRecords = txtRecordsOfDomains(prior.DnsTxtRecords, tenant.Domains)

	if requestCreatedAt != "" && (tenant.RequestedAt == nil || !isSameMoment(requestCreatedAt, *tenant.RequestedAt)) {
		state.ClientSecret = types.StringNull()
		return state, singleSignOnRequestEndedWithoutApproval
	}
	return state, singleSignOnIsActive
}

func singleSignOnRequestObject(request *singleSignOnRequestResponse) types.Object {
	verification := request.Verification
	if verification == nil {
		verification = &singleSignOnVerificationResponse{}
	}
	verifiedDomains := []string{}
	for _, domain := range verification.Domains {
		if domain.VerifiedAt != nil {
			verifiedDomains = append(verifiedDomains, domain.Domain)
		}
	}
	states := map[string]attr.Value{}
	for _, email := range verification.BreakGlassEmails {
		states[email.Email] = types.StringValue(email.Status)
	}
	return types.ObjectValueMust(singleSignOnRequestAttributes, map[string]attr.Value{
		"id":                                     types.StringValue(request.Id),
		"created_at":                             types.StringPointerValue(request.CreatedAt),
		"expires_at":                             types.StringPointerValue(request.ExpiresAt),
		"verified_domains":                       stringSetOf(verifiedDomains),
		"break_glass_email_states":               types.MapValueMust(types.StringType, states),
		"all_domains_verified":                   types.BoolValue(verification.AllDomainsVerified),
		"all_break_glass_emails_verified":        types.BoolValue(verification.AllBreakGlassEmailsVerified),
		"has_break_glass_owner_or_billable_user": types.BoolValue(verification.HasBreakGlassOwnerOrBillableUser),
		"is_ready_for_automatic_approval":        types.BoolValue(verification.IsReadyForAutomaticApproval),
		"automatic_approval_blocked_reason":      types.StringPointerValue(verification.AutomaticApprovalBlockedReason),
		"needs_owner_confirmation":               types.BoolValue(request.NeedsOwnerConfirmation),
		"owner_confirmed_at":                     types.StringPointerValue(request.OwnerConfirmedAt),
	})
}

func singleSignOnTenantObject(tenant *singleSignOnTenantResponse) types.Object {
	if tenant == nil {
		return types.ObjectNull(singleSignOnTenantAttributes)
	}
	return types.ObjectValueMust(singleSignOnTenantAttributes, map[string]attr.Value{
		"id":                       types.StringValue(tenant.Id),
		"display_name":             types.StringPointerValue(tenant.DisplayName),
		"authority":                types.StringValue(tenant.Authority),
		"client_id":                types.StringValue(tenant.ClientId),
		"client_secret_expires_at": types.StringPointerValue(tenant.ClientSecretExpiresAt),
		"domains":                  stringSetOf(tenant.Domains),
		"break_glass_emails":       stringSetOf(tenant.BreakGlassEmails),
		"scopes":                   stringListOf(tenant.Scopes),
		"requested_at":             types.StringPointerValue(tenant.RequestedAt),
		"approved_at":              types.StringPointerValue(tenant.ApprovedAt),
	})
}

// A value that All Quiet does not report yet keeps the stored one.
func txtRecordsOf(request *singleSignOnRequestResponse, prior types.Map) types.Map {
	records := map[string]attr.Value{}
	if request.Verification != nil {
		for _, domain := range request.Verification.Domains {
			if domain.TxtRecordValue != nil {
				records[domain.Domain] = types.StringValue(*domain.TxtRecordValue)
				continue
			}
			if stored, found := prior.Elements()[domain.Domain]; found {
				records[domain.Domain] = stored
			}
		}
	}
	return types.MapValueMust(types.StringType, records)
}

// The TXT values are reported only with a request. Once it is approved, the state keeps those of the domains that
// are left, so that DNS records made from them stay.
func txtRecordsOfDomains(prior types.Map, domains []string) types.Map {
	if prior.IsNull() || prior.IsUnknown() {
		return types.MapNull(types.StringType)
	}
	records := map[string]attr.Value{}
	for _, domain := range domains {
		if stored, found := prior.Elements()[domain]; found {
			records[domain] = stored
		}
	}
	return types.MapValueMust(types.StringType, records)
}

// A request that follows the waiting one keeps the TXT value of a domain when it names the same identity provider;
// another authority gives an unproven domain a new value. All Quiet also removes the value of a domain that nothing
// uses any more, so a stored value is planned only when the waiting request still shows it.
func plannedTxtRecords(plannedAuthority types.String, plannedDomains types.Set, stored types.Map, waiting *singleSignOnRequestResponse) types.Map {
	if plannedDomains.IsUnknown() || stored.IsNull() || stored.IsUnknown() || waiting == nil || waiting.Verification == nil {
		return types.MapUnknown(types.StringType)
	}
	if plannedAuthority.IsUnknown() || !isSameAuthority(plannedAuthority.ValueString(), waiting.Authority) {
		return types.MapUnknown(types.StringType)
	}
	current := map[string]string{}
	for _, domain := range waiting.Verification.Domains {
		if domain.TxtRecordValue != nil {
			current[domain.Domain] = *domain.TxtRecordValue
		}
	}
	records := map[string]attr.Value{}
	for _, element := range plannedDomains.Elements() {
		domain, ok := element.(types.String)
		if !ok || domain.IsUnknown() {
			return types.MapUnknown(types.StringType)
		}
		records[domain.ValueString()] = types.StringUnknown()
		kept, isStored := stored.Elements()[domain.ValueString()].(types.String)
		if value, isCurrent := current[domain.ValueString()]; isStored && isCurrent && kept.ValueString() == value {
			records[domain.ValueString()] = kept
		}
	}
	return types.MapValueMust(types.StringType, records)
}

// All Quiet takes two authorities as the same when they differ only in the case of scheme and host and in one
// trailing slash. Two different texts are compared that way only when neither holds a character that could move the
// border between host and path.
func isSameAuthority(one, other string) bool {
	if one == other {
		return true
	}
	for _, authority := range []string{one, other} {
		if strings.ContainsAny(authority, `?#\%@`) || strings.Contains(authority, "/.") {
			return false
		}
	}
	return withoutSpellingOfAuthority(one) == withoutSpellingOfAuthority(other)
}

func withoutSpellingOfAuthority(authority string) string {
	scheme, rest, found := strings.Cut(authority, "://")
	if !found {
		return authority
	}
	host, path := rest, ""
	if slash := strings.Index(rest, "/"); slash >= 0 {
		host, path = rest[:slash], rest[slash:]
	}
	return strings.ToLower(scheme) + "://" + strings.ToLower(host) + strings.TrimSuffix(path, "/")
}

// After a change cancelled the waiting request and All Quiet refused the new one: the sign-in tenant when there is
// one, otherwise the earlier arguments with nothing waiting. Without the secret, every next plan submits again.
func singleSignOnAfterRefusedChange(ctx context.Context, prior OrganizationSingleSignOnModel, tenant *singleSignOnTenantResponse) OrganizationSingleSignOnModel {
	state, _ := singleSignOnAfterRead(ctx, prior, &singleSignOnOfOrganization{Tenant: tenant}, "")
	if tenant == nil {
		state.Status = types.StringValue(singleSignOnStatusNotWaiting)
		state.Request = types.ObjectNull(singleSignOnRequestAttributes)
	}
	state.ClientSecret = types.StringNull()
	return state
}

func stringSetOf(values []string) types.Set {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.SetValueMust(types.StringType, elements)
}

func stringListOf(values []string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}

func sameMomentKeepsItsSpelling(prior types.String, returned *string) types.String {
	if returned == nil {
		return types.StringNull()
	}
	if !prior.IsNull() && !prior.IsUnknown() && isSameMoment(prior.ValueString(), *returned) {
		return prior
	}
	return types.StringValue(*returned)
}

// The answer to a submitted request holds its creation time more exactly than All Quiet stores it.
func isSameMoment(one, other string) bool {
	first, err := time.Parse(time.RFC3339Nano, one)
	if err != nil {
		return false
	}
	second, err := time.Parse(time.RFC3339Nano, other)
	if err != nil {
		return false
	}
	return first.Truncate(time.Millisecond).Equal(second.Truncate(time.Millisecond))
}

var singleSignOnDomainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

type singleSignOnDomainValidator struct{}

func (singleSignOnDomainValidator) Description(context.Context) string {
	return "must be one domain in lower case, such as example.com"
}

func (v singleSignOnDomainValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v singleSignOnDomainValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !singleSignOnDomainPattern.MatchString(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Not a domain", "A domain "+v.Description(ctx)+". All Quiet stores domains in lower case, and another spelling would show as a change in every plan.")
	}
}

type singleSignOnScopesValidator struct{}

func (singleSignOnScopesValidator) Description(context.Context) string {
	return "must hold openid, one scope per entry, each scope once"
}

func (v singleSignOnScopesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (singleSignOnScopesValidator) ValidateList(_ context.Context, req validator.ListRequest, resp *validator.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	seen := map[string]bool{}
	hasOpenid, allKnown := false, true
	for _, element := range req.ConfigValue.Elements() {
		scope, ok := element.(types.String)
		if !ok || scope.IsUnknown() || scope.IsNull() {
			allKnown = false
			continue
		}
		value := scope.ValueString()
		if value == "" || strings.ContainsAny(value, " \t\r\n") {
			resp.Diagnostics.AddAttributeError(req.Path, "Not a scope", "A scope must not be empty and must not contain whitespace. Write one scope per entry.")
			return
		}
		if seen[strings.ToLower(value)] {
			resp.Diagnostics.AddAttributeError(req.Path, "A scope is listed twice", "Every scope may be listed once. All Quiet compares scopes without regard to case.")
			return
		}
		seen[strings.ToLower(value)] = true
		hasOpenid = hasOpenid || value == "openid"
	}
	if length := len(seen) - 1; allKnown && length >= 0 {
		for scope := range seen {
			length += len(scope)
		}
		if length > singleSignOnScopesMaxLength {
			resp.Diagnostics.AddAttributeError(req.Path, "Too many scopes", fmt.Sprintf("The scopes, joined by spaces, may have at most %d characters.", singleSignOnScopesMaxLength))
			return
		}
	}
	if allKnown && !hasOpenid {
		resp.Diagnostics.AddAttributeError(req.Path, "The scope openid is missing", "The scopes are the complete list that All Quiet sends to the identity provider and must contain openid.")
	}
}

// All Quiet can decide at the approval step, after the submit, that a request waits for an Owner.
func startedToWaitForOwner(prior types.Object, request *singleSignOnRequestResponse) bool {
	if request == nil || !request.NeedsOwnerConfirmation || prior.IsNull() || prior.IsUnknown() {
		return false
	}
	waitedBefore, ok := prior.Attributes()["needs_owner_confirmation"].(types.Bool)
	return ok && !waitedBefore.IsNull() && !waitedBefore.ValueBool()
}
