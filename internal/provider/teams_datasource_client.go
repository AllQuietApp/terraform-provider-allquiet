package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func getTeamsUrl(teamsDataSource *TeamsDataSourceModel) string {
	url := "/team/search/list"
	if teamsDataSource.DisplayName.ValueStringPointer() != nil {
		url = AddQueryParam(url, "displayName", teamsDataSource.DisplayName.ValueString())
	}
	url = addQueryParamPerElement(url, "organizationIds", teamsDataSource.OrganizationIds)
	url = addQueryParamPerElement(url, "labels", teamsDataSource.Labels)
	if teamsDataSource.Role.ValueStringPointer() != nil {
		url = AddQueryParam(url, "role", teamsDataSource.Role.ValueString())
	}

	return url
}

// addQueryParamPerElement repeats the parameter once per element, which is how All Quiet reads a list.
func addQueryParamPerElement(url string, name string, list types.List) string {
	values := ListToStringArray(list)
	if values == nil {
		return url
	}
	for _, value := range *values {
		url = AddQueryParam(url, name, value)
	}
	return url
}
