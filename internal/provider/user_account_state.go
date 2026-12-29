package provider

// What All Quiet reports about the account of a user. The resource and the data sources of users share the texts.
const (
	userAccountStateReaders           = " Empty when All Quiet does not show the account state of this user to the API key: it shows it to an organization-wide API key of the organization that provisioned the user and to a personal access token of the user, not for a user who is only a member of the organization."
	userEmailConfirmedDescription     = "Whether the user has confirmed the email address. A user that Terraform creates starts unconfirmed, and the next refresh shows the confirmation." + userAccountStateReaders
	userIsProvisionedDescription      = "Whether an organization provisioned the user (with Terraform, the Public API or SCIM), as opposed to a user who signed up." + userAccountStateReaders
	userProvisioningSourceDescription = "What provisioned the user, for example `Terraform`. Not set for a user who signed up." + userAccountStateReaders
)
