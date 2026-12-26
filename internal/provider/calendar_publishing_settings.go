package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

const publicCalendarUrlDescription = " address of the published calendar. Whoever has it can read the on-call calendar. Not set while the calendar is not published."

var calendarPublishingSettingsAttributeTypes = map[string]attr.Type{
	"is_published":                types.BoolType,
	"only_include_tier1":          types.BoolType,
	"public_calendar_url_outlook": types.StringType,
	"public_calendar_url_google":  types.StringType,
}

type CalendarPublishingSettingsModel struct {
	IsPublished              types.Bool   `tfsdk:"is_published"`
	OnlyIncludeTier1         types.Bool   `tfsdk:"only_include_tier1"`
	PublicCalendarUrlOutlook types.String `tfsdk:"public_calendar_url_outlook"`
	PublicCalendarUrlGoogle  types.String `tfsdk:"public_calendar_url_google"`
}

type calendarPublishingSettingsResponse struct {
	IsPublished              *bool   `json:"isPublished"`
	OnlyIncludeTier1         *bool   `json:"onlyIncludeTier1"`
	PublicCalendarUrlOutlook *string `json:"publicCalendarUrlOutlook"`
	PublicCalendarUrlGoogle  *string `json:"publicCalendarUrlGoogle"`
}

type calendarPublishingSettingsRequest struct {
	IsPublished      *bool `json:"isPublished"`
	OnlyIncludeTier1 *bool `json:"onlyIncludeTier1"`
}

func calendarPublishingSettingsSchemaAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Publishing of the on-call calendar. When not set, the settings in All Quiet stay as they are.",
		Optional:            true,
		Computed:            true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: map[string]schema.Attribute{
			"is_published": schema.BoolAttribute{
				MarkdownDescription: "If true, the on-call calendar can be read at an address that needs no sign-in. Setting it to false ends the address; publishing again creates a new one.",
				Optional:            true,
				Computed:            true,
			},
			"only_include_tier1": schema.BoolAttribute{
				MarkdownDescription: "If true, the published calendar holds only the first escalation tier.",
				Optional:            true,
				Computed:            true,
			},
			"public_calendar_url_outlook": schema.StringAttribute{
				MarkdownDescription: "The Outlook" + publicCalendarUrlDescription,
				Computed:            true,
				Sensitive:           true,
			},
			"public_calendar_url_google": schema.StringAttribute{
				MarkdownDescription: "The Google" + publicCalendarUrlDescription,
				Computed:            true,
				Sensitive:           true,
			},
		},
	}
}

func calendarPublishingSettingsDataSourceAttribute() datasourceschema.SingleNestedAttribute {
	return datasourceschema.SingleNestedAttribute{
		MarkdownDescription: "Publishing of the on-call calendar.",
		Computed:            true,
		Attributes: map[string]datasourceschema.Attribute{
			"is_published": datasourceschema.BoolAttribute{
				MarkdownDescription: "Whether the on-call calendar can be read at an address that needs no sign-in.",
				Computed:            true,
			},
			"only_include_tier1": datasourceschema.BoolAttribute{
				MarkdownDescription: "Whether the published calendar holds only the first escalation tier.",
				Computed:            true,
			},
			"public_calendar_url_outlook": datasourceschema.StringAttribute{
				MarkdownDescription: "The Outlook" + publicCalendarUrlDescription,
				Computed:            true,
				Sensitive:           true,
			},
			"public_calendar_url_google": datasourceschema.StringAttribute{
				MarkdownDescription: "The Google" + publicCalendarUrlDescription,
				Computed:            true,
				Sensitive:           true,
			},
		},
	}
}

func mapCalendarPublishingSettingsRequest(ctx context.Context, planned types.Object, diagnostics *diag.Diagnostics) *calendarPublishingSettingsRequest {
	if planned.IsNull() || planned.IsUnknown() {
		return nil
	}

	var settings CalendarPublishingSettingsModel
	diagnostics.Append(planned.As(ctx, &settings, basetypes.ObjectAsOptions{})...)
	return &calendarPublishingSettingsRequest{
		IsPublished:      knownBoolPointer(settings.IsPublished),
		OnlyIncludeTier1: knownBoolPointer(settings.OnlyIncludeTier1),
	}
}

func mapCalendarPublishingSettingsResponseToModel(response *calendarPublishingSettingsResponse) types.Object {
	if response == nil {
		return types.ObjectNull(calendarPublishingSettingsAttributeTypes)
	}

	return types.ObjectValueMust(calendarPublishingSettingsAttributeTypes, map[string]attr.Value{
		"is_published":                types.BoolPointerValue(response.IsPublished),
		"only_include_tier1":          types.BoolPointerValue(response.OnlyIncludeTier1),
		"public_calendar_url_outlook": types.StringPointerValue(response.PublicCalendarUrlOutlook),
		"public_calendar_url_google":  types.StringPointerValue(response.PublicCalendarUrlGoogle),
	})
}
