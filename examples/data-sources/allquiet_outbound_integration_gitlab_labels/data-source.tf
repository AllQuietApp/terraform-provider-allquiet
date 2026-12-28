# A GitLab integration that was connected in the web app
data "allquiet_outbound_integration" "gitlab" {
  display_name = "GitLab"
  type         = "GitLab"
}

# Read the labels of a GitLab project
data "allquiet_outbound_integration_gitlab_labels" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.gitlab.id
  project_id              = 123456
}

output "gitlab_label_names" {
  value = data.allquiet_outbound_integration_gitlab_labels.shop.labels[*].name
}
