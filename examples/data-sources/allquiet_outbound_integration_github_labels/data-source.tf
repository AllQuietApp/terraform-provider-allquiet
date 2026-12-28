# A GitHub integration that was connected in the web app
data "allquiet_outbound_integration" "github" {
  display_name = "GitHub"
  type         = "GitHub"
}

# Read the labels of a GitHub repository
data "allquiet_outbound_integration_github_labels" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.github.id
  repository_full_name    = "example/shop"
}

output "github_label_names" {
  value = data.allquiet_outbound_integration_github_labels.shop.labels[*].name
}
