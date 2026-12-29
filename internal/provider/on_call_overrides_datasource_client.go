package provider

type onCallOverridesDataSourceResponse struct {
	OnCallOverrides []onCallOverrideDataSourceResponse `json:"onCallOverrides"`
}

type onCallOverrideDataSourceResponse struct {
	Id                 string    `json:"id"`
	UserId             string    `json:"userId"`
	TeamId             *string   `json:"teamId"`
	EscalationTier     *int64    `json:"escalationTier"`
	Type               string    `json:"type"`
	Start              string    `json:"start"`
	End                string    `json:"end"`
	ReplacementUserIds *[]string `json:"replacementUserIds"`
}

func getOnCallOverridesUrl(onCallOverridesDataSource *OnCallOverridesDataSourceModel) string {
	return addOptionalQueryParamsInOrder("/on-call-override/search/list",
		queryParameter{"userId", onCallOverridesDataSource.UserId},
		queryParameter{"teamId", onCallOverridesDataSource.TeamId},
		queryParameter{"notEndedBefore", onCallOverridesDataSource.NotEndedBefore},
		queryParameter{"startsBefore", onCallOverridesDataSource.StartsBefore},
	)
}
