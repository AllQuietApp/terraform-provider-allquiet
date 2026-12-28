# A GitHub integration that was connected in the web app
data "allquiet_outbound_integration" "github" {
  display_name = "GitHub"
  type         = "GitHub"
}

# Read the repositories of the GitHub App installation whose name matches "shop"
data "allquiet_outbound_integration_github_repositories" "shop" {
  outbound_integration_id = data.allquiet_outbound_integration.github.id
  search                  = "shop"
}

output "github_repository_id" {
  value = one([for repository in data.allquiet_outbound_integration_github_repositories.shop.repositories : repository.id if repository.full_name == "example/shop"])
}
