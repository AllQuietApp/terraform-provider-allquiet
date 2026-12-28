# The Confluence integration was connected in the web app
data "allquiet_outbound_integration" "confluence" {
  display_name = "Confluence"
  type         = "Confluence"
}

data "allquiet_outbound_integration_confluence_sites" "all" {
  outbound_integration_id = data.allquiet_outbound_integration.confluence.id
}

data "allquiet_outbound_integration_confluence_spaces" "operations" {
  outbound_integration_id = data.allquiet_outbound_integration.confluence.id
  cloud_id                = data.allquiet_outbound_integration_confluence_sites.all.sites[0].id
  search                  = "Operations"
}

output "confluence_space_id" {
  value = one([for space in data.allquiet_outbound_integration_confluence_spaces.operations.spaces : space.id if space.name == "Operations"])
}
