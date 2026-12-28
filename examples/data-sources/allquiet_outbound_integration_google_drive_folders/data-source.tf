# The Google Docs integration was connected in the web app
data "allquiet_outbound_integration" "google_docs" {
  display_name = "Google Docs"
  type         = "GoogleDocs"
}

# The folders at the top of the drive
data "allquiet_outbound_integration_google_drive_folders" "top" {
  outbound_integration_id = data.allquiet_outbound_integration.google_docs.id
}

# The folders below one of them
data "allquiet_outbound_integration_google_drive_folders" "post_mortems" {
  outbound_integration_id = data.allquiet_outbound_integration.google_docs.id
  parent_id               = data.allquiet_outbound_integration_google_drive_folders.top.folders[0].id
  search                  = "Post mortems"
}

output "google_drive_folder_id" {
  value = one([for folder in data.allquiet_outbound_integration_google_drive_folders.post_mortems.folders : folder.id if folder.name == "Post mortems"])
}
