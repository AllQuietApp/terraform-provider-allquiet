package provider

// What All Quiet shows of the personal settings of a user: the phone number, the time zone, the incident notification
// settings, the calendar publishing settings and the weekly report setting. The data sources of users share the texts.
const (
	userPersonalSettingsReaders        = " Empty when All Quiet does not show the personal settings of this user to the API key: it shows them to a personal access token of the user and to an organization API key, not to the personal access token of another user."
	userPersonalSettingsOfTeamMembers  = " An organization API key that is limited to teams gets them only for the members of its teams."
	userPhoneNumberReadDescription     = "Phone number of the user." + userPersonalSettingsReaders + userPersonalSettingsOfTeamMembers + " For such a key the phone number is masked."
	userTimeZoneReadDescription        = "The timezone id of the user." + userPersonalSettingsReaders + userPersonalSettingsOfTeamMembers
	userTimeZoneInDirectoryDescription = "The timezone id of the user." + userPersonalSettingsReaders

	userManagedWithDescription                             = " Manage it with an organization-wide API key, or change an existing user with the personal access token of that user. All Quiet refuses changes from every other key."
	userIncidentNotificationSettingsManagedWithDescription = " Manage it with an organization-wide API key or with the personal access token of the user. All Quiet refuses every other key."
)
