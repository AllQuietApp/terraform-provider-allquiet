package provider

// What All Quiet reports about the account of a user. The resource and the data sources of users share the texts.
const (
	userAccountStateReaders           = " All Quiet returns it to an API key of the organization that provisioned the user and to the user's own access token; for every other caller it is not set."
	userEmailConfirmedDescription     = "Whether the user has confirmed the email address. A user that Terraform creates starts unconfirmed, and the next refresh shows the confirmation." + userAccountStateReaders
	userIsProvisionedDescription      = "Whether an organization provisioned the user (with Terraform, the Public API or SCIM), as opposed to a user who signed up." + userAccountStateReaders
	userProvisioningSourceDescription = "What provisioned the user, for example `Terraform`. Not set for a user who signed up." + userAccountStateReaders
)
