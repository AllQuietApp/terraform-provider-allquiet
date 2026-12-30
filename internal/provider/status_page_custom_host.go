package provider

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const (
	customHostStatusActive     = "Active"
	dnsRecordPurposeSsl        = "SslValidation"
	customHostRecordsMaxChecks = 12
)

var customHostCheckPause = 5 * time.Second

type customHostDnsRecordResponse struct {
	Type    string
	Name    string
	Value   string
	Purpose string
}

type CustomHostDnsRecordModel struct {
	Type    types.String `tfsdk:"type"`
	Name    types.String `tfsdk:"name"`
	Value   types.String `tfsdk:"value"`
	Purpose types.String `tfsdk:"purpose"`
}

var customHostDnsRecordType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"type":    types.StringType,
	"name":    types.StringType,
	"value":   types.StringType,
	"purpose": types.StringType,
}}

func customHostStatusAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "`Pending` until All Quiet found the DNS records and the certificate was issued, then `Active`. It is the result of the last check. Reading the status page does not check again; the resource `allquiet_status_page_custom_host_verification` does.",
		Computed:            true,
	}
}

func customHostCnameTargetAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "Host name the CNAME record of the custom host has to point to",
		Computed:            true,
	}
}

func customHostDnsRecordsAttribute() schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		MarkdownDescription: "The DNS records to create at the DNS provider of the custom host. Select one by its `purpose`, not by its position. `SslValidation` can be listed several times with the same name: put all of its values into one TXT record. A record stays listed after the host became active, although All Quiet no longer needs all of them then, so that Terraform does not remove a DNS record you create from this list. After an import, only the records All Quiet still needs are listed.",
		Computed:            true,
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"type": schema.StringAttribute{
					MarkdownDescription: "`CNAME` or `TXT`",
					Computed:            true,
				},
				"name": schema.StringAttribute{
					MarkdownDescription: "Full name of the record",
					Computed:            true,
				},
				"value": schema.StringAttribute{
					MarkdownDescription: "Value of the record",
					Computed:            true,
				},
				"purpose": schema.StringAttribute{
					MarkdownDescription: "`Routing` (sends visitors to the status page), `OwnershipVerification` (proves that the host is yours) or `SslValidation` (needed to issue the certificate)",
					Computed:            true,
				},
			},
		},
	}
}

func mapDnsRecords(ctx context.Context, records []CustomHostDnsRecordModel) types.List {
	if records == nil {
		return types.ListNull(customHostDnsRecordType)
	}
	list, _ := types.ListValueFrom(ctx, customHostDnsRecordType, records)
	return list
}

func readDnsRecords(ctx context.Context, list types.List) []CustomHostDnsRecordModel {
	if list.IsNull() || list.IsUnknown() {
		return nil
	}
	var records []CustomHostDnsRecordModel
	list.ElementsAs(ctx, &records, false)
	return records
}

// mergeDnsRecords keeps a known record while All Quiet lists none of the same purpose. All Quiet leaves out what an active
// host no longer needs, and a DNS record that is created from the list must not be destroyed for that.
func mergeDnsRecords(known []CustomHostDnsRecordModel, listed *[]customHostDnsRecordResponse) []CustomHostDnsRecordModel {
	if listed == nil {
		return known
	}

	merged := make([]CustomHostDnsRecordModel, 0, len(*listed)+len(known))
	purposes := []string{}
	for _, record := range *listed {
		purposes = append(purposes, record.Purpose)
		merged = append(merged, CustomHostDnsRecordModel{
			Type:    types.StringValue(record.Type),
			Name:    types.StringValue(record.Name),
			Value:   types.StringValue(record.Value),
			Purpose: types.StringValue(record.Purpose),
		})
	}
	for _, record := range known {
		if !slices.Contains(purposes, record.Purpose.ValueString()) {
			merged = append(merged, record)
		}
	}

	order := []string{"Routing", "OwnershipVerification", dnsRecordPurposeSsl}
	slices.SortStableFunc(merged, func(a, b CustomHostDnsRecordModel) int {
		return slices.Index(order, a.Purpose.ValueString()) - slices.Index(order, b.Purpose.ValueString())
	})
	return merged
}

func sameCustomHost(a, b *CustomHostSettings) bool {
	return a != nil && b != nil && !a.Host.IsUnknown() && a.Host.Equal(b.Host)
}

func (c *AllQuietAPIClient) VerifyStatusPageCustomHost(ctx context.Context, id string) (*statusPageResponse, error) {
	return readJSON[statusPageResponse](c.post(ctx, fmt.Sprintf("/status-page/%s/custom-host/verify", url.PathEscape(id)), nil))
}

// waitForDnsRecords checks a new custom host until the records of the certificate are listed, which takes some seconds.
// It returns the last answer: without these records the status page is still usable, so the caller only warns.
func (c *AllQuietAPIClient) waitForDnsRecords(ctx context.Context, response *statusPageResponse) (*statusPageResponse, error) {
	for check := 0; check < customHostRecordsMaxChecks && !hasAllDnsRecords(response); check++ {
		if err := pause(ctx, customHostCheckPause); err != nil {
			return response, err
		}
		verified, err := c.VerifyStatusPageCustomHost(ctx, response.Id)
		if err != nil {
			return response, err
		}
		response = verified
	}
	if !hasAllDnsRecords(response) {
		return response, fmt.Errorf("the records of the certificate are not listed yet")
	}
	return response, nil
}

func hasAllDnsRecords(response *statusPageResponse) bool {
	settings := response.CustomHostSettings
	if settings == nil || settings.DnsRecords == nil || isActive(settings) {
		return true
	}
	return slices.ContainsFunc(*settings.DnsRecords, func(record customHostDnsRecordResponse) bool {
		return record.Purpose == dnsRecordPurposeSsl
	})
}

func isActive(settings *customHostSettingsResponse) bool {
	return settings != nil && settings.Status != nil && *settings.Status == customHostStatusActive
}

func describeDnsRecords(settings *customHostSettingsResponse) string {
	if settings.DnsRecords == nil {
		return ""
	}
	lines := make([]string, 0, len(*settings.DnsRecords))
	for _, record := range *settings.DnsRecords {
		lines = append(lines, fmt.Sprintf("  %s %s -> %s", record.Type, record.Name, record.Value))
	}
	return strings.Join(lines, "\n")
}

func pause(ctx context.Context, duration time.Duration) error {
	tflog.Trace(ctx, "waiting before the next check of the custom host")
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
