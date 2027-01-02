package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const singleSignOnRequestCreatedAtKey = "request_created_at"

var withoutWhitespaceAround = regexp.MustCompile(`^\S(.*\S)?$`)

var _ resource.Resource = &OrganizationSingleSignOn{}
var _ resource.ResourceWithImportState = &OrganizationSingleSignOn{}
var _ resource.ResourceWithModifyPlan = &OrganizationSingleSignOn{}

func NewOrganizationSingleSignOn() resource.Resource {
	return &OrganizationSingleSignOn{}
}

type OrganizationSingleSignOn struct {
	client *AllQuietAPIClient
}

func (r *OrganizationSingleSignOn) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_single_sign_on"
}

func (r *OrganizationSingleSignOn) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The single sign-on of an organization through OpenID Connect.\n\n" + setupKeyNote + "\n\n" +
			"**An apply submits a request and ends.** All Quiet approves the request by itself once every domain is proven with a DNS TXT record and the break-glass users have confirmed their email addresses. That can take minutes or days, so the apply does not wait: `status` is `Pending` until the request is approved and `Active` from then on, and every plan reads it again. Create the TXT records from `dns_txt_records`, at the domain itself. A request that is not approved within 14 days expires; the next plan then shows the resource as to be created again.\n\n" +
			"**A change is a new request.** While a request waits, a changed argument cancels it and submits a new one in the same apply. A domain that is not proven yet keeps its TXT value when the new request names the same `authority`, and gets a new one when the `authority` changes: DNS records that this configuration makes from `dns_txt_records` follow in the same apply, and records published by hand must be replaced. A proven domain keeps its value and its proof. Once a domain of the organization is proven, every later change through Terraform, also of a scope, a break-glass address or the client id, and also before single sign-on is active, submits a request that waits for an Owner, unless an active single sign-on already uses that `authority` (see below). When All Quiet refuses the new request, the earlier one is already cancelled and no request is waiting: the error says so, the state shows it, and the next apply submits again. Once the sign-in tenant is active, a changed argument submits a request that renews it: the arguments of this resource are what was asked for, and `active_tenant` shows what All Quiet uses for sign-in until the request is approved. A renewal whose domains are still proven is approved within about a minute.\n\n" +
			"**When a request waits for an Owner.** All Quiet does not approve every request of an API key by itself, because whoever controls the identity provider decides who signs in for the domains. A request waits for an Owner of the organization when it moves an active single sign-on to another identity provider (a changed `authority`), and when one of its domains was already proven at the moment of the submit and no active single sign-on uses that `authority`, for example when single sign-on is set up again after a request was cancelled or expired. The request then waits until an Owner confirms it in All Quiet on the tab \"SSO\" of the organization with the button \"Confirm identity provider\". `request.needs_owner_confirmation` is true until then, sign-in stays as it is, and a later plan shows no change. The apply warns when All Quiet says so in its answer to the submit. A request can also start to wait after the apply, when All Quiet checks it for approval: that apply showed no warning, and the next plan or refresh shows the warning once. Read `request.needs_owner_confirmation` or `request.automatic_approval_blocked_reason` after a refresh to know. A first setup whose TXT records are published after the submit needs no Owner. A key can change the client id, the client secret and its expiry at the same identity provider without a person.\n\n" +
			"**The client secret is never read back.** A secret that was changed outside Terraform does not show in a plan. Import the resource with the id of the organization. After an import the secret is empty in the state, and the next apply submits the configuration as a request unless `lifecycle.ignore_changes` lists `client_secret`.\n\n" +
			"**Destroy.** While only a request waits, destroying the resource cancels the request. An active sign-in tenant cannot be ended through the API: destroying the resource then removes it from the state, cancels a waiting renewal, and leaves the tenant in All Quiet, with a warning. Users who were invited as break-glass users stay members of the organization.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id of the organization",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"organization_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Id of the organization. An organization has one single sign-on, so declare this resource once per organization.",
				Validators:          []validator.String{GuidValidator("Not a valid GUID")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"authority": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The issuer URL of the identity provider. All Quiet reads the discovery document from `/.well-known/openid-configuration` below it when the request is submitted.",
				Validators:          []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^https?://\S+$`), "must be a URL without whitespace")},
			},
			"client_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The client id of the application that is registered for All Quiet at the identity provider.",
				Validators:          []validator.String{stringvalidator.RegexMatches(withoutWhitespaceAround, "must not start or end with whitespace")},
			},
			"client_secret": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				MarkdownDescription: "The client secret of that application. All Quiet never returns it: the state holds the value of your configuration, and a change outside Terraform is not detected.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"client_secret_expires_at": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "When the client secret expires at the identity provider, as a date and time in UTC such as `2030-01-01T00:00:00Z`. All Quiet reminds the organization before that day.",
				Validators:          []validator.String{DateTimeValidator("Not a valid date and time")},
			},
			"domains": schema.SetAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The email domains whose users sign in through the identity provider, in lower case, at most 50. Each one must be proven with the TXT record from `dns_txt_records`.",
				Validators: []validator.Set{
					setvalidator.SizeBetween(1, 50),
					setvalidator.ValueStringsAre(singleSignOnDomainValidator{}),
				},
			},
			"break_glass_emails": schema.SetAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Email addresses of users who can still sign in with a password when the identity provider fails, at least one and at most 20. Each address must use one of `domains`. Submitting the request invites the addresses that are not members of the organization yet, in the name of the billing user of the organization. The request is approved automatically only when every address is confirmed and at least one of them is an Owner or the billing user of the organization.",
				Validators: []validator.Set{
					setvalidator.SizeBetween(1, 20),
					setvalidator.ValueStringsAre(stringvalidator.RegexMatches(regexp.MustCompile(`^\S+@\S+$`), "must be an email address without whitespace")),
				},
			},
			"scopes": schema.ListAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The complete list of scopes that All Quiet asks the identity provider for, one scope per entry. It must contain `openid`. Joined by spaces, the scopes may have at most 1000 characters.",
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
					singleSignOnScopesValidator{},
				},
			},
			"status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "`Pending` while a request waits for approval, also when it is to renew an active sign-in tenant. `Active` when the sign-in tenant uses the arguments of this resource. `NotWaiting` after a change that All Quiet refused when there is no sign-in tenant: the earlier request is cancelled and none waits.",
			},
			"dns_txt_records": schema.MapAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The value of the DNS TXT record that proves a domain, by domain. Create each record at the domain itself. A domain keeps its value from the waiting request to the one that replaces it when both name the same `authority`; such a plan shows only the value of a new domain as known after the apply. A changed `authority` gives every domain that is not proven yet a new value, so that plan shows all values as known after the apply. So does a plan without a waiting request, because All Quiet removes the value of a domain that nothing uses any more. All Quiet reports the values only while a request waits; once it is approved, the state keeps the values of the domains that the sign-in tenant uses. After an import of an active sign-in tenant the map is empty.",
			},
			"request": schema.SingleNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The request that waits for approval. Null when none waits.",
				Attributes: map[string]schema.Attribute{
					"id":         schema.StringAttribute{Computed: true, MarkdownDescription: "Id of the request"},
					"created_at": schema.StringAttribute{Computed: true, MarkdownDescription: "When the request was submitted"},
					"expires_at": schema.StringAttribute{Computed: true, MarkdownDescription: "When the request expires if it is not approved by then"},
					"verified_domains": schema.SetAttribute{
						Computed: true, ElementType: types.StringType,
						MarkdownDescription: "The domains whose TXT record All Quiet has found",
					},
					"break_glass_email_states": schema.MapAttribute{
						Computed: true, ElementType: types.StringType,
						MarkdownDescription: "The state of each break-glass address: `InvitePending`, `AwaitingEmailConfirmation` or `Verified`",
					},
					"all_domains_verified":                   schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether every domain is proven"},
					"all_break_glass_emails_verified":        schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether every break-glass address is confirmed"},
					"has_break_glass_owner_or_billable_user": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether a break-glass address belongs to an Owner or to the billing user of the organization"},
					"is_ready_for_automatic_approval":        schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether All Quiet approves the request at its next check"},
					"automatic_approval_blocked_reason":      schema.StringAttribute{Computed: true, MarkdownDescription: "Why All Quiet does not approve the request by itself, if it said so"},
					"needs_owner_confirmation":               schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the request waits for an Owner of the organization to confirm it in All Quiet. See \"When a request waits for an Owner\" above."},
					"owner_confirmed_at":                     schema.StringAttribute{Computed: true, MarkdownDescription: "When an Owner confirmed the request"},
				},
			},
			"active_tenant": schema.SingleNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The sign-in tenant that All Quiet uses now. Null until the first request is approved. While a request to renew it waits, it differs from the arguments of this resource.",
				Attributes: map[string]schema.Attribute{
					"id":                       schema.StringAttribute{Computed: true, MarkdownDescription: "Id of the sign-in tenant"},
					"display_name":             schema.StringAttribute{Computed: true, MarkdownDescription: "Name of the sign-in tenant"},
					"authority":                schema.StringAttribute{Computed: true, MarkdownDescription: "The issuer URL in use"},
					"client_id":                schema.StringAttribute{Computed: true, MarkdownDescription: "The client id in use"},
					"client_secret_expires_at": schema.StringAttribute{Computed: true, MarkdownDescription: "When the client secret in use expires"},
					"domains":                  schema.SetAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "The domains in use"},
					"break_glass_emails":       schema.SetAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "The break-glass addresses in use"},
					"scopes":                   schema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "The scopes in use"},
					"requested_at":             schema.StringAttribute{Computed: true, MarkdownDescription: "When the request was submitted that the tenant was approved from"},
					"approved_at":              schema.StringAttribute{Computed: true, MarkdownDescription: "When that request was approved"},
				},
			},
		},
	}
}

func (r *OrganizationSingleSignOn) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*AllQuietAPIClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *AllQuietAPIClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *OrganizationSingleSignOn) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var stored, planned OrganizationSingleSignOnModel
	resp.Diagnostics.Append(req.State.Get(ctx, &stored)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() || !planned.DnsTxtRecords.IsUnknown() || r.client == nil || stored.DnsTxtRecords.IsNull() {
		return
	}
	var waiting *singleSignOnRequestResponse
	if remote, err := r.client.ReadSingleSignOn(ctx, stored.OrganizationId.ValueString()); err == nil {
		waiting = remote.Request
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("dns_txt_records"), plannedTxtRecords(planned.Authority, planned.Domains, stored.DnsTxtRecords, waiting))...)
}

func (r *OrganizationSingleSignOn) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OrganizationSingleSignOnModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	state, createdAt := r.submit(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, singleSignOnRequestCreatedAtKey, createdAt)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *OrganizationSingleSignOn) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var prior, plan OrganizationSingleSignOnModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	state, createdAt := r.change(ctx, prior, plan, &resp.Diagnostics)
	if state == nil {
		return
	}
	if createdAt != nil {
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, singleSignOnRequestCreatedAtKey, createdAt)...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

const singleSignOnWaitsForOwnerSummary = "The single sign-on request waits for an Owner"

const singleSignOnWaitsForOwnerDetail = "All Quiet does not approve this request by itself. An Owner of the organization confirms it in All Quiet: on the tab \"SSO\" of the organization, with the button \"Confirm identity provider\". Until then `request.needs_owner_confirmation` is true and sign-in stays as it is."

func singleSignOnWaitsForOwnerWarning(request *singleSignOnRequestResponse) string {
	if request.Verification == nil || request.Verification.AutomaticApprovalBlockedReason == nil {
		return singleSignOnWaitsForOwnerDetail
	}
	return singleSignOnWaitsForOwnerDetail + "\n\nAll Quiet gives this reason:\n" + *request.Verification.AutomaticApprovalBlockedReason
}

const singleSignOnRequestWaitsAfterAllSummary = "The submit failed, but a request is waiting in All Quiet"

const singleSignOnRequestWaitsAfterAllDetail = "The request that waited was cancelled for this change, and the submit of the new one ended with the error above. All Quiet holds a waiting request nevertheless, and the state now shows it. Run a plan: it lists what differs from the configuration, and the next apply submits again if anything does."

const singleSignOnNotKnownWhatWaitsSummary = "It is not known whether a request is waiting now"

const singleSignOnNotKnownWhatWaitsDetail = "The request that waited was cancelled for this change, the submit of the new one ended with the error above, and All Quiet could not be read afterwards. The state is unchanged. Run a plan: it reads what All Quiet holds."

const noSingleSignOnRequestWaitsSummary = "No single sign-on request is waiting now"

const noSingleSignOnRequestWaitsDetail = "The request that waited was cancelled for this change, and All Quiet refused the new one, so no request is waiting now. The state shows that. Correct the configuration and apply again, or apply the earlier configuration again to submit the earlier request once more."

// With an error and a state, the state is what is true after a refused change.
func (r *OrganizationSingleSignOn) change(ctx context.Context, prior, plan OrganizationSingleSignOnModel, diagnostics *diag.Diagnostics) (*OrganizationSingleSignOnModel, []byte) {
	organizationId := plan.OrganizationId.ValueString()
	cancelled, err := r.client.CancelSingleSignOnRequest(ctx, organizationId)
	if err != nil {
		addSetupError(diagnostics, "The waiting single sign-on request could not be cancelled", err)
		return nil, nil
	}
	state, private := r.submit(ctx, plan, diagnostics)
	if state != nil || !cancelled {
		return state, private
	}

	remote, err := r.client.ReadSingleSignOn(ctx, organizationId)
	if err != nil {
		diagnostics.AddError(singleSignOnNotKnownWhatWaitsSummary, singleSignOnNotKnownWhatWaitsDetail)
		return nil, nil
	}
	if remote.Request != nil {
		diagnostics.AddError(singleSignOnRequestWaitsAfterAllSummary, singleSignOnRequestWaitsAfterAllDetail)
		waiting, _ := singleSignOnAfterRead(ctx, prior, remote, "")
		createdAt := ""
		if remote.Request.CreatedAt != nil {
			createdAt = *remote.Request.CreatedAt
		}
		private, _ := json.Marshal(createdAt)
		return &waiting, private
	}
	diagnostics.AddError(noSingleSignOnRequestWaitsSummary, noSingleSignOnRequestWaitsDetail)
	afterRefusal := singleSignOnAfterRefusedChange(ctx, prior, remote.Tenant)
	return &afterRefusal, nil
}

// The state keeps the arguments of the plan: what All Quiet answers may be spelled differently, and Terraform
// refuses a result that differs from the plan.
func (r *OrganizationSingleSignOn) submit(ctx context.Context, plan OrganizationSingleSignOnModel, diagnostics *diag.Diagnostics) (*OrganizationSingleSignOnModel, []byte) {
	organizationId := plan.OrganizationId.ValueString()
	body := singleSignOnRequestBody{
		Authority:             plan.Authority.ValueString(),
		ClientId:              plan.ClientId.ValueString(),
		ClientSecret:          plan.ClientSecret.ValueString(),
		ClientSecretExpiresAt: knownStringPointer(plan.ClientSecretExpiresAt),
		Domains:               []string{},
		BreakGlassEmails:      []string{},
		Scopes:                []string{},
	}
	diagnostics.Append(plan.Domains.ElementsAs(ctx, &body.Domains, false)...)
	diagnostics.Append(plan.BreakGlassEmails.ElementsAs(ctx, &body.BreakGlassEmails, false)...)
	diagnostics.Append(plan.Scopes.ElementsAs(ctx, &body.Scopes, false)...)
	if diagnostics.HasError() {
		return nil, nil
	}

	request, err := r.client.SubmitSingleSignOnRequest(ctx, organizationId, &body)
	if err != nil {
		addSetupError(diagnostics, "The single sign-on request was not submitted", err)
		return nil, nil
	}
	remote, err := r.client.ReadSingleSignOn(ctx, organizationId)
	if err != nil {
		addSetupError(diagnostics, "The single sign-on of the organization could not be read", err)
		return nil, nil
	}
	if remote.Request == nil {
		remote.Request = request
	}

	if remote.Request.NeedsOwnerConfirmation {
		diagnostics.AddWarning(singleSignOnWaitsForOwnerSummary, singleSignOnWaitsForOwnerWarning(remote.Request))
	}

	state, _ := singleSignOnAfterRead(ctx, plan, remote, "")
	state.Id = plan.OrganizationId
	state.Authority = plan.Authority
	state.ClientId = plan.ClientId
	state.ClientSecret = plan.ClientSecret
	state.ClientSecretExpiresAt = plan.ClientSecretExpiresAt
	state.Domains = plan.Domains
	state.BreakGlassEmails = plan.BreakGlassEmails
	state.Scopes = plan.Scopes

	createdAt := ""
	if request.CreatedAt != nil {
		createdAt = *request.CreatedAt
	}
	private, err := json.Marshal(createdAt)
	if err != nil {
		diagnostics.AddError("The single sign-on request could not be recorded", err.Error())
		return nil, nil
	}
	return &state, private
}

func (r *OrganizationSingleSignOn) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var prior OrganizationSingleSignOnModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	private, diagnostics := req.Private.GetKey(ctx, singleSignOnRequestCreatedAtKey)
	resp.Diagnostics.Append(diagnostics...)
	requestCreatedAt := ""
	if len(private) > 0 {
		_ = json.Unmarshal(private, &requestCreatedAt)
	}

	remote, err := r.client.ReadSingleSignOn(ctx, prior.OrganizationId.ValueString())
	if err != nil {
		addSetupError(&resp.Diagnostics, "The single sign-on of the organization could not be read", err)
		return
	}

	state, outcome := singleSignOnAfterRead(ctx, prior, remote, requestCreatedAt)
	switch outcome {
	case singleSignOnIsGone:
		resp.Diagnostics.AddWarning(
			"The single sign-on request is no longer waiting",
			"All Quiet holds neither a waiting request nor a sign-in tenant for this organization: the request expired, was cancelled or was rejected. The next apply submits it again.",
		)
		resp.State.RemoveResource(ctx)
		return
	case singleSignOnRequestEndedWithoutApproval:
		resp.Diagnostics.AddWarning(
			"The single sign-on request ended without approval",
			"The request that this resource submitted is no longer waiting, and the sign-in tenant was not made from it: the request expired, was cancelled or was rejected. The arguments in the state are now those of the sign-in tenant, and the next apply submits the configuration again.",
		)
	case singleSignOnWaits:
		if startedToWaitForOwner(prior.Request, remote.Request) {
			resp.Diagnostics.AddWarning(singleSignOnWaitsForOwnerSummary, singleSignOnWaitsForOwnerWarning(remote.Request))
		}
		if remote.Request.CreatedAt != nil {
			if private, err := json.Marshal(*remote.Request.CreatedAt); err == nil {
				resp.Diagnostics.Append(resp.Private.SetKey(ctx, singleSignOnRequestCreatedAtKey, private)...)
			}
		}
	}
	state.Id = prior.OrganizationId
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *OrganizationSingleSignOn) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state OrganizationSingleSignOnModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	organizationId := state.OrganizationId.ValueString()
	cancelled, err := r.client.CancelSingleSignOnRequest(ctx, organizationId)
	if err != nil {
		addSetupError(&resp.Diagnostics, "The waiting single sign-on request could not be cancelled", err)
		return
	}
	remote, err := r.client.ReadSingleSignOn(ctx, organizationId)
	if err != nil {
		addSetupError(&resp.Diagnostics, "The single sign-on of the organization could not be read", err)
		return
	}
	if remote.Tenant == nil {
		return
	}
	whatHappened := "The resource left the state."
	if cancelled {
		whatHappened = "The resource left the state, and the request that waited to renew the sign-in tenant was cancelled."
	}
	resp.Diagnostics.AddWarning(
		"The sign-in tenant stays in All Quiet",
		whatHappened+" The sign-in tenant itself cannot be ended through the API: the users of its domains still sign in through the identity provider.",
	)
}

func (r *OrganizationSingleSignOn) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), req.ID)...)
}
