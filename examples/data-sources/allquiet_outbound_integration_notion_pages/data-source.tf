# The Notion integration was connected in the web app
data "allquiet_outbound_integration" "notion" {
  display_name = "Notion"
  type         = "Notion"
}

data "allquiet_outbound_integration_notion_pages" "post_mortems" {
  outbound_integration_id = data.allquiet_outbound_integration.notion.id
  search                  = "Post mortems"
}

output "notion_page_id" {
  value = one([for page in data.allquiet_outbound_integration_notion_pages.post_mortems.pages : page.id if page.title == "Post mortems" && !page.disabled])
}
