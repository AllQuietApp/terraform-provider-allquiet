package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var errStatusPageImagesNotSupported = errors.New("the All Quiet API at this endpoint does not support images of a status page yet. Leave out `logo`, `logo_dark_mode` and `favicon` until it does")

type StatusPageImageModel struct {
	Source     types.String `tfsdk:"source"`
	SourceHash types.String `tfsdk:"source_hash"`
	Url        types.String `tfsdk:"url"`
}

type statusPageImage struct {
	attribute string
	route     string
	model     func(data *StatusPageModel) **StatusPageImageModel
	url       func(response *statusPageResponse) *string
}

var statusPageImages = []statusPageImage{
	{
		attribute: "logo",
		route:     "logo",
		model:     func(data *StatusPageModel) **StatusPageImageModel { return &data.Logo },
		url:       func(response *statusPageResponse) *string { return response.PublicLogoUrl },
	},
	{
		attribute: "logo_dark_mode",
		route:     "logo-dark-mode",
		model:     func(data *StatusPageModel) **StatusPageImageModel { return &data.LogoDarkMode },
		url:       func(response *statusPageResponse) *string { return response.PublicLogoDarkModeUrl },
	},
	{
		attribute: "favicon",
		route:     "favicon",
		model:     func(data *StatusPageModel) **StatusPageImageModel { return &data.Favicon },
		url:       func(response *statusPageResponse) *string { return response.PublicFaviconUrl },
	},
}

func statusPageImageAttribute(what string) resourceschema.SingleNestedAttribute {
	return resourceschema.SingleNestedAttribute{
		MarkdownDescription: what + " All Quiet accepts PNG, JPEG, GIF, WebP and SVG without scripts. Terraform uploads the file again when its content changes and when the image was replaced or removed in the web app. Removing the argument removes the image that Terraform uploaded. An image of a status page that never had the argument is left as it is.",
		Optional:            true,
		Attributes: map[string]resourceschema.Attribute{
			"source": resourceschema.StringAttribute{
				MarkdownDescription: "Path of the local image file, for example `\"${path.module}/logo.svg\"`",
				Required:            true,
			},
			"source_hash": resourceschema.StringAttribute{
				MarkdownDescription: "SHA-256 of the file that was uploaded",
				Computed:            true,
			},
			"url": resourceschema.StringAttribute{
				MarkdownDescription: "Public URL of the image. It changes with every upload.",
				Computed:            true,
			},
		},
	}
}

func statusPageImageDataSourceAttribute(what string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: what + " Not set when the status page has none.",
		Computed:            true,
		Attributes: map[string]schema.Attribute{
			"source":      readOnlyString("Always empty, because All Quiet does not know the file on your computer."),
			"source_hash": readOnlyString("Always empty, because All Quiet does not know the file on your computer."),
			"url":         readOnlyString("Public URL of the image"),
		},
	}
}

func planStatusPageImages(plan, state *StatusPageModel) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, image := range statusPageImages {
		planned := *image.model(plan)
		if planned == nil {
			continue
		}
		planned.SourceHash = types.StringUnknown()
		planned.Url = types.StringUnknown()
		if planned.Source.IsUnknown() {
			continue
		}

		_, hash, err := readImage(planned.Source.ValueString())
		if err != nil {
			diags.AddAttributeError(path.Root(image.attribute).AtName("source"), "Unable to read the image", err.Error())
			continue
		}
		planned.SourceHash = types.StringValue(hash)
		if state == nil {
			continue
		}
		if stored := *image.model(state); stored != nil && stored.SourceHash.ValueString() == hash {
			planned.Url = stored.Url
		}
	}
	return diags
}

func hasImageToUpload(plan *StatusPageModel) bool {
	for _, image := range statusPageImages {
		if planned := *image.model(plan); planned != nil && planned.Url.IsUnknown() {
			return true
		}
	}
	return false
}

// saveStatusPageImages uploads and removes what the plan changed. Afterwards data holds what All Quiet stores, also when
// one of the images failed.
func saveStatusPageImages(ctx context.Context, client *AllQuietAPIClient, id string, data, state *StatusPageModel) diag.Diagnostics {
	var diags diag.Diagnostics
	for _, image := range statusPageImages {
		planned := image.model(data)
		var stored *StatusPageImageModel
		if state != nil {
			stored = *image.model(state)
		}

		var err error
		switch {
		case *planned != nil && (*planned).Url.IsUnknown():
			err = uploadStatusPageImage(ctx, client, id, image, *planned)
		case *planned == nil && stored != nil:
			err = client.DeleteStatusPageImage(ctx, id, image.route)
		}
		if err != nil {
			*planned = stored
			diags.AddAttributeError(path.Root(image.attribute), "Client Error", fmt.Sprintf("Unable to change %s of the status page, got error: %s", image.attribute, err))
		}
	}
	return diags
}

func uploadStatusPageImage(ctx context.Context, client *AllQuietAPIClient, id string, image statusPageImage, planned *StatusPageImageModel) error {
	content, hash, err := readImage(planned.Source.ValueString())
	if err != nil {
		return err
	}
	if !planned.SourceHash.IsUnknown() && planned.SourceHash.ValueString() != hash {
		return fmt.Errorf("the file %s changed after the plan was made. Plan again", planned.Source.ValueString())
	}

	response, err := client.UploadStatusPageImage(ctx, id, image.route, filepath.Base(planned.Source.ValueString()), content)
	if err != nil {
		return err
	}
	planned.SourceHash = types.StringValue(hash)
	planned.Url = types.StringPointerValue(image.url(response))
	return nil
}

// refreshStatusPageImages forgets the hash of an image that was replaced or removed outside of Terraform, so that the
// next plan uploads the file again.
func refreshStatusPageImages(response *statusPageResponse, data *StatusPageModel) {
	for _, image := range statusPageImages {
		stored := *image.model(data)
		if stored == nil {
			continue
		}
		current := types.StringPointerValue(image.url(response))
		if !current.Equal(stored.Url) {
			stored.SourceHash = types.StringNull()
			stored.Url = current
		}
	}
}

func mapStatusPageResponseToDataSourceModel(ctx context.Context, response *statusPageResponse, data *StatusPageModel) {
	mapStatusPageResponseToModel(ctx, response, data)
	for _, image := range statusPageImages {
		if url := image.url(response); url != nil {
			*image.model(data) = &StatusPageImageModel{Url: types.StringValue(*url)}
		}
	}
}

func readImage(source string) (content []byte, hash string, err error) {
	content, err = os.ReadFile(source)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(content)
	return content, hex.EncodeToString(sum[:]), nil
}

func (c *AllQuietAPIClient) UploadStatusPageImage(ctx context.Context, id, image, fileName string, content []byte) (*statusPageResponse, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(content); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.EndpointURL+statusPageImagePath(id, image), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	c.addOrganizationId(req.URL)

	response, err := readJSON[statusPageResponse](c.HTTPClient.Do(req))
	return response, imageError(err)
}

func (c *AllQuietAPIClient) DeleteStatusPageImage(ctx context.Context, id, image string) error {
	resp, err := c.delete(ctx, statusPageImagePath(id, image))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return imageError(errNotFound)
	}
	return ensureDeleteSuccess(resp)
}

func statusPageImagePath(id, image string) string {
	return fmt.Sprintf("/status-page/%s/%s", url.PathEscape(id), image)
}

func imageError(err error) error {
	if errors.Is(err, errNotFound) {
		return errStatusPageImagesNotSupported
	}
	return err
}
