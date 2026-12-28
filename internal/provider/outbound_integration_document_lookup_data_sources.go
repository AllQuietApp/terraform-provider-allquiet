// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	notionPagesPerRequest = 50
	notionPagesMaximum    = 1000
)

const documentLookupNeedsAConnection = " The integration must be connected in the web app first; until then All Quiet refuses the lookup and the error says why. The API key needs the Administrator role in the team of the integration." + lookupRateLimit

func documentLookupIntegrationId(integrationType string) schema.StringAttribute {
	return schema.StringAttribute{
		Required:            true,
		MarkdownDescription: "ID of the `allquiet_outbound_integration` of type " + integrationType + " whose connection is used",
	}
}

func documentLookupSearch(description string) schema.StringAttribute {
	return schema.StringAttribute{Optional: true, MarkdownDescription: description}
}

func documentLookupPath(outboundIntegrationId types.String, lookup string) string {
	return fmt.Sprintf("/outbound-integration/%s/%s", url.PathEscape(outboundIntegrationId.ValueString()), lookup)
}

func addQueryParamWhenSet(path string, key string, value types.String) string {
	if value.IsNull() || value.IsUnknown() || value.ValueString() == "" {
		return path
	}
	return AddQueryParam(path, key, value.ValueString())
}

type ConfluenceSiteModel struct {
	Id   *string `tfsdk:"id" json:"id"`
	Name *string `tfsdk:"name" json:"name"`
	Url  *string `tfsdk:"url" json:"url"`
}

type ConfluenceSitesModel struct {
	OutboundIntegrationId types.String          `tfsdk:"outbound_integration_id"`
	Sites                 []ConfluenceSiteModel `tfsdk:"sites"`
}

type confluenceSitesResponse struct {
	Sites []ConfluenceSiteModel `json:"sites"`
}

func NewOutboundIntegrationConfluenceSitesDataSource() datasource.DataSource {
	return &lookupDataSource[ConfluenceSitesModel]{
		name: "outbound_integration_confluence_sites",
		schema: schema.Schema{
			MarkdownDescription: "The Confluence sites a Confluence integration can write to." + documentLookupNeedsAConnection,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": documentLookupIntegrationId("Confluence"),
				"sites": readOnlyList("List of sites", map[string]schema.Attribute{
					"id":   readOnlyString("The value for `confluence_settings.cloud_id` of `allquiet_outbound_integration`"),
					"name": readOnlyString("Name of the site"),
					"url":  readOnlyString("Address of the site"),
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *ConfluenceSitesModel) error {
			response, err := getJSON[confluenceSitesResponse](ctx, client, documentLookupPath(data.OutboundIntegrationId, "confluence/resources"))
			if err != nil {
				return err
			}
			data.Sites = append([]ConfluenceSiteModel{}, response.Sites...)
			return nil
		},
	}
}

type ConfluenceSpaceModel struct {
	Id   *string `tfsdk:"id" json:"id"`
	Name *string `tfsdk:"name" json:"name"`
}

type ConfluenceSpacesModel struct {
	OutboundIntegrationId types.String           `tfsdk:"outbound_integration_id"`
	CloudId               types.String           `tfsdk:"cloud_id"`
	Search                types.String           `tfsdk:"search"`
	Spaces                []ConfluenceSpaceModel `tfsdk:"spaces"`
	HasMore               types.Bool             `tfsdk:"has_more"`
}

type confluenceSpacesResponse struct {
	Spaces  []ConfluenceSpaceModel `json:"spaces"`
	HasMore bool                   `json:"hasMore"`
}

func NewOutboundIntegrationConfluenceSpacesDataSource() datasource.DataSource {
	return &lookupDataSource[ConfluenceSpacesModel]{
		name: "outbound_integration_confluence_spaces",
		schema: schema.Schema{
			MarkdownDescription: "The spaces of a Confluence site a Confluence integration can write to, sorted by name." + documentLookupNeedsAConnection,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": documentLookupIntegrationId("Confluence"),
				"cloud_id": schema.StringAttribute{
					Required:            true,
					MarkdownDescription: "ID of the Confluence site, from `allquiet_outbound_integration_confluence_sites`",
				},
				"search": documentLookupSearch("Only spaces with a word in their name that starts with this text"),
				"spaces": readOnlyList("List of spaces", map[string]schema.Attribute{
					"id":   readOnlyString("The value for `confluence_settings.space_id` of `allquiet_outbound_integration`"),
					"name": readOnlyString("Name of the space"),
				}),
				"has_more": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the site has more spaces than this list holds. Narrow the list with `search` then."},
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *ConfluenceSpacesModel) error {
			path := AddQueryParam(documentLookupPath(data.OutboundIntegrationId, "confluence/spaces"), "cloudId", data.CloudId.ValueString())
			response, err := getJSON[confluenceSpacesResponse](ctx, client, addQueryParamWhenSet(path, "search", data.Search))
			if err != nil {
				return err
			}
			data.Spaces = append([]ConfluenceSpaceModel{}, response.Spaces...)
			data.HasMore = types.BoolValue(response.HasMore)
			return nil
		},
	}
}

type ConfluencePageModel struct {
	Id    string `tfsdk:"id" json:"id"`
	Title string `tfsdk:"title" json:"title"`
	Level int64  `tfsdk:"level" json:"level"`
}

type ConfluencePagesModel struct {
	OutboundIntegrationId types.String          `tfsdk:"outbound_integration_id"`
	CloudId               types.String          `tfsdk:"cloud_id"`
	SpaceId               types.String          `tfsdk:"space_id"`
	Search                types.String          `tfsdk:"search"`
	Pages                 []ConfluencePageModel `tfsdk:"pages"`
	HasMore               types.Bool            `tfsdk:"has_more"`
}

type confluencePagesResponse struct {
	Pages   []ConfluencePageModel `json:"pages"`
	HasMore bool                  `json:"hasMore"`
}

func NewOutboundIntegrationConfluencePagesDataSource() datasource.DataSource {
	return &lookupDataSource[ConfluencePagesModel]{
		name: "outbound_integration_confluence_pages",
		schema: schema.Schema{
			MarkdownDescription: "The pages of a Confluence space a Confluence integration can write below, as a tree in reading order: every page follows its parent." + documentLookupNeedsAConnection,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": documentLookupIntegrationId("Confluence"),
				"cloud_id": schema.StringAttribute{
					Required:            true,
					MarkdownDescription: "ID of the Confluence site, from `allquiet_outbound_integration_confluence_sites`",
				},
				"space_id": schema.StringAttribute{
					Required:            true,
					MarkdownDescription: "ID of the space, from `allquiet_outbound_integration_confluence_spaces`",
				},
				"search": documentLookupSearch("Only pages that match this text. The parents of a found page are part of the list."),
				"pages": readOnlyList("List of pages", map[string]schema.Attribute{
					"id":    readOnlyString("The value for `confluence_settings.page_id` of `allquiet_outbound_integration`"),
					"title": readOnlyString("Title of the page"),
					"level": schema.Int64Attribute{Computed: true, MarkdownDescription: "How deep the page lies in the tree of the space. A page without a parent in the list has level 0."},
				}),
				"has_more": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the space has more pages than this list holds. Narrow the list with `search` then."},
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *ConfluencePagesModel) error {
			path := AddQueryParam(documentLookupPath(data.OutboundIntegrationId, "confluence/pages"), "cloudId", data.CloudId.ValueString())
			path = AddQueryParam(path, "spaceId", data.SpaceId.ValueString())
			response, err := getJSON[confluencePagesResponse](ctx, client, addQueryParamWhenSet(path, "search", data.Search))
			if err != nil {
				return err
			}
			data.Pages = append([]ConfluencePageModel{}, response.Pages...)
			data.HasMore = types.BoolValue(response.HasMore)
			return nil
		},
	}
}

type NotionPageModel struct {
	Id       *string `tfsdk:"id" json:"id"`
	Title    *string `tfsdk:"title" json:"title"`
	Disabled bool    `tfsdk:"disabled" json:"disabled"`
}

type NotionPagesModel struct {
	OutboundIntegrationId types.String      `tfsdk:"outbound_integration_id"`
	Search                types.String      `tfsdk:"search"`
	Pages                 []NotionPageModel `tfsdk:"pages"`
	HasMore               types.Bool        `tfsdk:"has_more"`
}

type notionPagesResponse struct {
	Items      []NotionPageModel `json:"items"`
	HasMore    bool              `json:"hasMore"`
	NextCursor *string           `json:"nextCursor"`
}

func NewOutboundIntegrationNotionPagesDataSource() datasource.DataSource {
	return &lookupDataSource[NotionPagesModel]{
		name: "outbound_integration_notion_pages",
		schema: schema.Schema{
			MarkdownDescription: "The pages and databases that were shared with a Notion integration in Notion. Reads at most " + strconv.Itoa(notionPagesMaximum) + " entries; `has_more` says whether Notion holds more, narrow the list with `search` then." + documentLookupNeedsAConnection,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": documentLookupIntegrationId("Notion"),
				"search":                  documentLookupSearch("Only entries that match this text"),
				"pages": readOnlyList("List of pages and databases", map[string]schema.Attribute{
					"id":       readOnlyString("The value for `notion_settings.page_id` of `allquiet_outbound_integration`"),
					"title":    readOnlyString("Title of the entry"),
					"disabled": schema.BoolAttribute{Computed: true, MarkdownDescription: "True for an entry that is not a page, such as a database. It cannot be chosen as the page of the integration."},
				}),
				"has_more": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether Notion holds more entries than the " + strconv.Itoa(notionPagesMaximum) + " this data source reads"},
			},
		},
		read: readNotionPages,
	}
}

func readNotionPages(ctx context.Context, client *AllQuietAPIClient, data *NotionPagesModel) error {
	firstPath := AddQueryParam(documentLookupPath(data.OutboundIntegrationId, "notion/pages"), "limit", strconv.Itoa(notionPagesPerRequest))
	firstPath = addQueryParamWhenSet(firstPath, "search", data.Search)

	data.Pages = []NotionPageModel{}
	data.HasMore = types.BoolValue(false)
	path := firstPath
	// A page can be empty although there is more, so the requests are counted as well as the entries.
	for request := 1; ; request++ {
		response, err := getJSON[notionPagesResponse](ctx, client, path)
		if err != nil {
			return err
		}
		data.Pages = append(data.Pages, response.Items...)

		if !response.HasMore {
			return nil
		}
		hasNoCursor := response.NextCursor == nil || *response.NextCursor == ""
		if hasNoCursor || len(data.Pages) >= notionPagesMaximum || request >= notionPagesMaximum/notionPagesPerRequest {
			data.HasMore = types.BoolValue(true)
			return nil
		}
		path = AddQueryParam(firstPath, "cursor", *response.NextCursor)
	}
}

type GoogleDriveFolderModel struct {
	Id   string `tfsdk:"id" json:"id"`
	Name string `tfsdk:"name" json:"name"`
}

type GoogleDriveFoldersModel struct {
	OutboundIntegrationId types.String             `tfsdk:"outbound_integration_id"`
	ParentId              types.String             `tfsdk:"parent_id"`
	Search                types.String             `tfsdk:"search"`
	Folders               []GoogleDriveFolderModel `tfsdk:"folders"`
}

func NewOutboundIntegrationGoogleDriveFoldersDataSource() datasource.DataSource {
	return &lookupDataSource[GoogleDriveFoldersModel]{
		name: "outbound_integration_google_drive_folders",
		schema: schema.Schema{
			MarkdownDescription: "The Google Drive folders a Google Docs or Google Sheets integration can write to." + documentLookupNeedsAConnection,
			Attributes: map[string]schema.Attribute{
				"outbound_integration_id": documentLookupIntegrationId("GoogleDocs or GoogleSheets"),
				"parent_id": schema.StringAttribute{
					Optional:            true,
					MarkdownDescription: "ID of the folder whose folders are listed. Without it, or with `root`, the folders at the top of the drive are listed.",
				},
				"search": documentLookupSearch("Only folders whose name contains this text"),
				"folders": readOnlyList("List of folders", map[string]schema.Attribute{
					"id":   readOnlyString("The value for `google_docs_settings.drive_folder_id` or `google_sheets_settings.drive_folder_id` of `allquiet_outbound_integration`"),
					"name": readOnlyString("Name of the folder"),
				}),
			},
		},
		read: func(ctx context.Context, client *AllQuietAPIClient, data *GoogleDriveFoldersModel) error {
			path := addQueryParamWhenSet(documentLookupPath(data.OutboundIntegrationId, "google-workspace/drive-folders"), "parentId", data.ParentId)
			response, err := getJSON[itemsResponse[GoogleDriveFolderModel]](ctx, client, addQueryParamWhenSet(path, "search", data.Search))
			if err != nil {
				return err
			}
			data.Folders = append([]GoogleDriveFolderModel{}, response.Items...)
			return nil
		},
	}
}
