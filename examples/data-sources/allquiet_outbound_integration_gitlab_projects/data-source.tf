# A GitLab integration that was connected in the web app
data "allquiet_outbound_integration" "gitlab" {
  display_name = "GitLab"
  type         = "GitLab"
}

# Read the GitLab projects whose name matches "shop"
data "allquiet_outbound_integration_gitlab_projects" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.gitlab.id
  search                  = "shop"
}

output "gitlab_project_id" {
  value = one([for project in data.allquiet_outbound_integration_gitlab_projects.shop.projects : project.id if project.path_with_namespace == "example/shop"])
}
