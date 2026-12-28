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

data "allquiet_outbound_integration_confluence_pages" "post_mortems" {
  outbound_integration_id = data.allquiet_outbound_integration.confluence.id
  cloud_id                = data.allquiet_outbound_integration_confluence_sites.all.sites[0].id
  space_id                = data.allquiet_outbound_integration_confluence_spaces.operations.spaces[0].id
  search                  = "Post mortems"
}

output "confluence_page_id" {
  value = one([for page in data.allquiet_outbound_integration_confluence_pages.post_mortems.pages : page.id if page.title == "Post mortems"])
}
