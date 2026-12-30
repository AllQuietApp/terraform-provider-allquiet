package provider

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const defaultVerificationTimeout = 30

var verificationTimeoutUnit = time.Minute

var _ resource.Resource = &StatusPageCustomHostVerification{}
var _ resource.ResourceWithImportState = &StatusPageCustomHostVerification{}

func NewStatusPageCustomHostVerification() resource.Resource {
	return &StatusPageCustomHostVerification{}
}

type StatusPageCustomHostVerification struct {
	client *AllQuietAPIClient
}

type StatusPageCustomHostVerificationModel struct {
	Id               types.String `tfsdk:"id"`
	StatusPageId     types.String `tfsdk:"status_page_id"`
	Host             types.String `tfsdk:"host"`
	TimeoutInMinutes types.Int64  `tfsdk:"timeout_in_minutes"`
}

func (r *StatusPageCustomHostVerification) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_status_page_custom_host_verification"
}

func (r *StatusPageCustomHostVerification) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Waits until the custom host of a status page is active. It creates nothing in All Quiet: while it is created, it asks All Quiet to check the DNS records and the certificate again and again. Let it depend on the DNS records you create from `custom_host_settings.dns_records` of `allquiet_status_page`, and let everything that needs the working host depend on it. When the host is no longer active, the next plan creates it again. Destroying it changes nothing in All Quiet.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Id of the status page",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status_page_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Id of the status page",
				Validators:          []validator.String{GuidValidator("Not a valid GUID")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"host": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The custom host to wait for: `custom_host_settings.host` of the status page. Another host waits again.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"timeout_in_minutes": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(defaultVerificationTimeout),
				MarkdownDescription: "How long to wait, from 1 to 1440 minutes. Defaults to 30. New DNS records can take longer than that to be visible; apply again to go on waiting.",
				Validators:          []validator.Int64{int64validator.Between(1, 1440)},
			},
		},
	}
}

func (r *StatusPageCustomHostVerification) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *StatusPageCustomHostVerification) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data StatusPageCustomHostVerificationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.waitUntilActive(ctx, &data); err != nil {
		resp.Diagnostics.AddError("The custom host is not active", err.Error())
		return
	}
	data.Id = data.StatusPageId
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *StatusPageCustomHostVerification) waitUntilActive(ctx context.Context, data *StatusPageCustomHostVerificationModel) error {
	timeout := time.Duration(data.TimeoutInMinutes.ValueInt64()) * verificationTimeoutUnit
	deadline := time.Now().Add(timeout)
	for {
		statusPage, err := r.client.VerifyStatusPageCustomHost(ctx, data.StatusPageId.ValueString())
		if errors.Is(err, errNotFound) {
			return fmt.Errorf("the status page does not exist, or the All Quiet API at this endpoint cannot check a custom host yet: %w", err)
		}
		if err != nil {
			return err
		}

		settings := statusPage.CustomHostSettings
		if settings == nil || settings.Host != data.Host.ValueString() {
			return fmt.Errorf("the status page does not use the host %s but %s", data.Host.ValueString(), describeHost(settings))
		}
		if isActive(settings) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("after %s the host %s is still Pending. Check that these DNS records exist and apply again:\n%s", timeout, settings.Host, describeDnsRecords(settings))
		}
		tflog.Debug(ctx, "the custom host is not active yet")
		if err := pause(ctx, customHostCheckPause); err != nil {
			return err
		}
	}
}

func describeHost(settings *customHostSettingsResponse) string {
	if settings == nil {
		return "no custom host"
	}
	return settings.Host
}

func (r *StatusPageCustomHostVerification) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data StatusPageCustomHostVerificationModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPage, err := getJSON[statusPageResponse](ctx, r.client, "/status-page/"+url.PathEscape(data.StatusPageId.ValueString()))
	if errors.Is(err, errNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read the status page, got error: %s", err))
		return
	}

	settings := statusPage.CustomHostSettings
	isImport := data.Host.IsNull()
	if !isActive(settings) || !isImport && settings.Host != data.Host.ValueString() {
		resp.State.RemoveResource(ctx)
		return
	}
	data.Host = types.StringValue(settings.Host)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *StatusPageCustomHostVerification) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data StatusPageCustomHostVerificationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *StatusPageCustomHostVerification) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}

func (r *StatusPageCustomHostVerification) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("timeout_in_minutes"), int64(defaultVerificationTimeout))...)
}
