// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ConfluenceSettings struct {
	CloudId types.String `tfsdk:"cloud_id"`
	SpaceId types.String `tfsdk:"space_id"`
	PageId  types.String `tfsdk:"page_id"`
}

type confluenceSettings struct {
	CloudId *string `json:"cloudId"`
	SpaceId *string `json:"spaceId"`
	PageId  *string `json:"pageId"`
}

type NotionSettings struct {
	PageId types.String `tfsdk:"page_id"`
}

type notionSettings struct {
	PageId *string `json:"pageId"`
}

// Google Docs and Google Sheets hold the same settings.
type DriveFolderSettings struct {
	DriveFolderId types.String `tfsdk:"drive_folder_id"`
}

type driveFolderSettings struct {
	DriveFolderId *string `json:"driveFolderId"`
}

const documentSettingsWithoutTheBlock = " Without this block Terraform leaves the settings as they are in All Quiet; removing the block does not reset them, an empty block does. An import reads the settings into the state, so the first plan after it shows what your configuration changes or removes; without the block that plan removes them from the state only."

func confluenceSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Where a Confluence integration creates its pages. Only applicable when type is 'Confluence'. The integration is connected to Confluence in the web app; the data sources `allquiet_outbound_integration_confluence_sites`, `allquiet_outbound_integration_confluence_spaces` and `allquiet_outbound_integration_confluence_pages` list what a connected integration can write to." + documentSettingsWithoutTheBlock,
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"cloud_id": schema.StringAttribute{
				MarkdownDescription: "The id of the Confluence site.",
				Optional:            true,
			},
			"space_id": schema.StringAttribute{
				MarkdownDescription: "The id of the space in that site.",
				Optional:            true,
			},
			"page_id": schema.StringAttribute{
				MarkdownDescription: "The id of the page below which the pages are created.",
				Optional:            true,
			},
		},
	}
}

func notionSettingsSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Where a Notion integration creates its pages. Only applicable when type is 'Notion'. The integration is connected to Notion in the web app; the data source `allquiet_outbound_integration_notion_pages` lists the pages a connected integration can write to." + documentSettingsWithoutTheBlock,
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"page_id": schema.StringAttribute{
				MarkdownDescription: "The id of the Notion page below which the pages are created, as a UUID with hyphens, for example `7d0f3c1e-5b7a-4c7e-9a43-1f2e3d4c5b6a`.",
				Optional:            true,
				Validators:          []validator.String{GuidValidator("page_id must be a valid UUID")},
			},
		},
	}
}

func googleDriveFolderSettingsSchema(product string, integrationType string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Where a " + product + " integration creates its files. Only applicable when type is '" + integrationType + "'. The integration is connected to a Google account in the web app; the data source `allquiet_outbound_integration_google_drive_folders` lists the folders a connected integration can write to." + documentSettingsWithoutTheBlock,
		Optional:            true,
		Attributes: map[string]schema.Attribute{
			"drive_folder_id": schema.StringAttribute{
				MarkdownDescription: "The id of the Google Drive folder the files are created in.",
				Optional:            true,
			},
		},
	}
}

func mapConfluenceSettingsToRequest(settings *ConfluenceSettings) *confluenceSettings {
	if settings == nil {
		return nil
	}
	return &confluenceSettings{
		CloudId: knownStringPointer(settings.CloudId),
		SpaceId: knownStringPointer(settings.SpaceId),
		PageId:  knownStringPointer(settings.PageId),
	}
}

func mapNotionSettingsToRequest(settings *NotionSettings) *notionSettings {
	if settings == nil {
		return nil
	}
	return &notionSettings{PageId: knownStringPointer(settings.PageId)}
}

func mapGoogleDriveFolderSettingsToRequest(settings *DriveFolderSettings) *driveFolderSettings {
	if settings == nil {
		return nil
	}
	return &driveFolderSettings{DriveFolderId: knownStringPointer(settings.DriveFolderId)}
}

// The state holds a block only while the configuration does: All Quiet returns the settings of every
// integration of the type, also of one whose configuration never set them.
func mapConfluenceSettingsResponseToModel(settings *confluenceSettings, prior *ConfluenceSettings) *ConfluenceSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &ConfluenceSettings{
		CloudId: types.StringPointerValue(settings.CloudId),
		SpaceId: types.StringPointerValue(settings.SpaceId),
		PageId:  types.StringPointerValue(settings.PageId),
	}
}

func mapNotionSettingsResponseToModel(settings *notionSettings, prior *NotionSettings) *NotionSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &NotionSettings{PageId: spellingAsConfigured(settings.PageId, prior.PageId)}
}

func mapGoogleDriveFolderSettingsResponseToModel(settings *driveFolderSettings, prior *DriveFolderSettings) *DriveFolderSettings {
	if settings == nil || prior == nil {
		return prior
	}
	return &DriveFolderSettings{DriveFolderId: types.StringPointerValue(settings.DriveFolderId)}
}

func mapDocumentSettingsResponseToModel(response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	data.ConfluenceSettings = mapConfluenceSettingsResponseToModel(response.ConfluenceSettings, data.ConfluenceSettings)
	data.NotionSettings = mapNotionSettingsResponseToModel(response.NotionSettings, data.NotionSettings)
	data.GoogleDocsSettings = mapGoogleDriveFolderSettingsResponseToModel(response.GoogleDocsSettings, data.GoogleDocsSettings)
	data.GoogleSheetsSettings = mapGoogleDriveFolderSettingsResponseToModel(response.GoogleSheetsSettings, data.GoogleSheetsSettings)
}

// A data source has no configuration, so it shows the settings All Quiet returns.
func showReturnedDocumentSettings(response *outboundIntegrationResponse, data *OutboundIntegrationModel) {
	if response.ConfluenceSettings != nil {
		data.ConfluenceSettings = &ConfluenceSettings{}
	}
	if response.NotionSettings != nil {
		data.NotionSettings = &NotionSettings{}
	}
	if response.GoogleDocsSettings != nil {
		data.GoogleDocsSettings = &DriveFolderSettings{}
	}
	if response.GoogleSheetsSettings != nil {
		data.GoogleSheetsSettings = &DriveFolderSettings{}
	}
}

// All Quiet returns a UUID in lower case and the name of a GitHub repository as GitHub spells it.
func spellingAsConfigured(returned *string, prior types.String) types.String {
	if returned != nil && !prior.IsNull() && !prior.IsUnknown() && strings.EqualFold(prior.ValueString(), *returned) {
		return prior
	}
	return types.StringPointerValue(returned)
}
