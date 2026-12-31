# A Salesforce integration that was connected in the web app
data "allquiet_outbound_integration" "salesforce" {
  display_name = "Salesforce"
  type         = "Salesforce"
}

# Ask Salesforce whether the All Quiet package is installed and its webhook is set up
data "allquiet_outbound_integration_salesforce_package_status" "package" {
  outbound_integration_id = data.allquiet_outbound_integration.salesforce.id
}

output "salesforce_package_is_ready" {
  value = (
    data.allquiet_outbound_integration_salesforce_package_status.package.installed &&
    data.allquiet_outbound_integration_salesforce_package_status.package.provisioned &&
    !data.allquiet_outbound_integration_salesforce_package_status.package.wrong_package
  )
}

# Where an administrator of the Salesforce organization installs the package
output "salesforce_package_install_url" {
  value = data.allquiet_outbound_integration_salesforce_package_status.package.package_install_url
}
