package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

type routingResponse struct {
	Id                     string                  `json:"id"`
	DisplayName            string                  `json:"displayName"`
	TeamId                 string                  `json:"teamId"`
	SortOrder              *int64                  `json:"sortOrder"`
	Rules                  []routingRule           `json:"rules"`
	TeamConnectionSettings *teamConnectionSettings `json:"teamConnectionSettings"`
}

type routingRule struct {
	DisplayName *string                `json:"displayName"`
	Conditions  *routingRuleConditions `json:"conditions"`
	Actions     *routingRuleActions    `json:"actions"`
	Channels    *routingRuleChannels   `json:"channels"`
}

type routingRuleConditions struct {
	Statuses            *[]string                   `json:"statuses"`
	Severities          *[]string                   `json:"severities"`
	Integrations        *[]string                   `json:"integrations"`
	Services            *[]string                   `json:"services"`
	Intents             *[]string                   `json:"intents"`
	Labels              *[]string                   `json:"labels"`
	LabelsMatchType     *string                     `json:"labelsMatchType"`
	Attributes          []routingRuleAttribute      `json:"attributes"`
	AttributesMatchType *string                     `json:"attributesMatchType"`
	DateRestriction     *routingRuleDateRestriction `json:"dateRestriction"`
	Schedule            *routingRuleSchedule        `json:"schedule"`
}

type routingRuleAttribute struct {
	Name       string  `json:"name"`
	Operator   string  `json:"operator"`
	Value      *string `json:"value"`
	IgnoreCase *bool   `json:"ignoreCase,omitempty"`
}

type routingRuleActions struct {
	AssignToTeams                 *[]string                  `json:"assignToTeams"`
	AssignToTeamsRepeatAlerts     *bool                      `json:"assignToTeamsRepeatAlerts"`
	ChangeSeverity                *string                    `json:"changeSeverity"`
	AddInteraction                *string                    `json:"addInteraction"`
	RuleFlowControl               *string                    `json:"ruleFlowControl"`
	Comment                       *string                    `json:"comment"`
	MessageIsPublic               bool                       `json:"messageIsPublic"`
	DeleteInRelativeInSeconds     *int64                     `json:"deleteInRelativeInSeconds"`
	Discard                       bool                       `json:"discard"`
	DelayActionsInMinutes         *int64                     `json:"delayActionsInMinutes"`
	AffectsServices               *[]string                  `json:"affectsServices"`
	ExcludeFromUptimeCalculation  bool                       `json:"excludeFromUptimeCalculation"`
	ForwardToOutboundIntegrations *[]string                  `json:"forwardToOutboundIntegrations"`
	SetAttributes                 *[]routingRuleSetAttribute `json:"setAttributes"`
	SnoozeForRelativeInMinutes    *int64                     `json:"snoozeForRelativeInMinutes"`
	SnoozeUntilAbsolute           *string                    `json:"snoozeUntilAbsolute"`
	SnoozeUntilWeekdayAbsolute    *string                    `json:"snoozeUntilWeekdayAbsolute"`
}

type routingRuleSetAttribute struct {
	Name           string `json:"name"`
	Value          string `json:"value"`
	IsImage        bool   `json:"isImage"`
	HideInPreviews bool   `json:"hideInPreviews"`
}
type routingRuleChannels struct {
	OutboundIntegrations      *[]string `json:"outboundIntegrations"`
	OutboundIntegrationsMuted bool      `json:"outboundIntegrationsMuted"`
	NotificationChannels      *[]string `json:"notificationChannels"`
	NotificationChannelsMuted bool      `json:"notificationChannelsMuted"`
}

type routingCreateRequest struct {
	DisplayName            string                  `json:"displayName"`
	TeamId                 string                  `json:"teamId"`
	SortOrder              *int64                  `json:"sortOrder,omitempty"`
	Rules                  []routingRule           `json:"rules"`
	TeamConnectionSettings *teamConnectionSettings `json:"teamConnectionSettings"`
}

type routingRuleDateRestriction struct {
	From  *string `json:"from"`
	Until *string `json:"until"`
}

type routingRuleSchedule struct {
	After      *string   `json:"after"`
	Before     *string   `json:"before"`
	DaysOfWeek *[]string `json:"daysOfWeek"`
}

func mapRoutingCreateRequest(plan *RoutingModel) *routingCreateRequest {
	return &routingCreateRequest{
		DisplayName:            plan.DisplayName.ValueString(),
		TeamId:                 plan.TeamId.ValueString(),
		SortOrder:              configuredSortOrder(plan.SortOrder),
		Rules:                  mapRoutingRules(plan.Rules),
		TeamConnectionSettings: MapTeamConnectionSettingsToRequest(plan.TeamConnectionSettings),
	}
}

// All Quiet keeps the stored number when a request has none. Unknown is what Terraform plans for a new routing
// whose configuration leaves the number out.
func configuredSortOrder(sortOrder types.Int64) *int64 {
	if sortOrder.IsUnknown() {
		return nil
	}
	return sortOrder.ValueInt64Pointer()
}

func mapRoutingRules(rules []RoutingRuleModel) []routingRule {
	result := make([]routingRule, len(rules))
	for i, rule := range rules {
		result[i] = routingRule{
			DisplayName: rule.DisplayName.ValueStringPointer(),
			Conditions:  mapRoutingRuleConditions(rule.Conditions),
			Actions:     mapRoutingRuleActions(rule.Actions),
			Channels:    mapRoutingRuleChannels(rule.Channels),
		}
	}
	return result
}

func mapRoutingRuleConditions(conditions *RoutingRuleConditionsModel) *routingRuleConditions {
	if conditions == nil {
		return nil
	}

	return &routingRuleConditions{
		Statuses:            ListToStringArray(conditions.Statuses),
		Severities:          ListToStringArray(conditions.Severities),
		Integrations:        ListToStringArray(conditions.Integrations),
		Services:            ListToStringArray(conditions.Services),
		Intents:             ListToStringArray(conditions.Intents),
		Labels:              ListToStringArray(conditions.Labels),
		LabelsMatchType:     conditions.LabelsMatchType.ValueStringPointer(),
		Attributes:          mapRoutingRuleAttributes(conditions.Attributes),
		AttributesMatchType: conditions.AttributesMatchType.ValueStringPointer(),
		DateRestriction:     mapRoutingRuleDateRestriction(conditions.DateRestriction),
		Schedule:            mapRoutingRuleSchedule(conditions.Schedule),
	}
}

func mapRoutingRuleDateRestriction(dateRestriction *DateRestrictionModel) *routingRuleDateRestriction {
	if dateRestriction == nil {
		return nil
	}

	return &routingRuleDateRestriction{
		From:  dateRestriction.From.ValueStringPointer(),
		Until: dateRestriction.Until.ValueStringPointer(),
	}
}

func mapRoutingRuleSchedule(schedule *ScheduleModel) *routingRuleSchedule {
	if schedule == nil {
		return nil
	}

	return &routingRuleSchedule{
		After:      schedule.After.ValueStringPointer(),
		Before:     schedule.Before.ValueStringPointer(),
		DaysOfWeek: ListToStringArray(schedule.DaysOfWeek),
	}
}

func mapRoutingRuleAttributes(attributes []RoutingRuleConditionsAttributeModel) []routingRuleAttribute {
	result := make([]routingRuleAttribute, len(attributes))
	for i, attribute := range attributes {
		result[i] = routingRuleAttribute{
			Name:       attribute.Name.ValueString(),
			Operator:   attribute.Operator.ValueString(),
			Value:      attribute.Value.ValueStringPointer(),
			IgnoreCase: attribute.IgnoreCase.ValueBoolPointer(),
		}
	}
	return result
}

func mapRoutingRuleActions(actions *RoutingRuleActionsModel) *routingRuleActions {
	if actions == nil {
		return nil
	}
	assignToTeamsRepeatAlerts := actions.AssignToTeamsRepeatAlerts.ValueBool()
	return &routingRuleActions{
		AssignToTeams:                 ListToStringArray(actions.AssignToTeams),
		AssignToTeamsRepeatAlerts:     &assignToTeamsRepeatAlerts,
		ChangeSeverity:                actions.ChangeSeverity.ValueStringPointer(),
		AddInteraction:                actions.AddInteraction.ValueStringPointer(),
		RuleFlowControl:               actions.RuleFlowControl.ValueStringPointer(),
		Comment:                       actions.Comment.ValueStringPointer(),
		MessageIsPublic:               actions.MessageIsPublic.ValueBool(),
		DeleteInRelativeInSeconds:     actions.DeleteInRelativeInSeconds.ValueInt64Pointer(),
		Discard:                       actions.Discard.ValueBool(),
		DelayActionsInMinutes:         actions.DelayActionsInMinutes.ValueInt64Pointer(),
		AffectsServices:               ListToStringArray(actions.AffectsServices),
		ExcludeFromUptimeCalculation:  actions.ExcludeFromUptimeCalculation.ValueBool(),
		ForwardToOutboundIntegrations: ListToStringArray(actions.ForwardToOutboundIntegrations),
		SetAttributes:                 mapRoutingRuleSetAttributes(actions.SetAttributes),
		SnoozeForRelativeInMinutes:    actions.SnoozeForRelativeInMinutes.ValueInt64Pointer(),
		SnoozeUntilAbsolute:           actions.SnoozeUntilAbsolute.ValueStringPointer(),
		SnoozeUntilWeekdayAbsolute:    actions.SnoozeUntilWeekdayAbsolute.ValueStringPointer(),
	}
}

func mapRoutingRuleSetAttributes(attributes []RoutingRuleActionsSetAttributesModel) *[]routingRuleSetAttribute {
	result := make([]routingRuleSetAttribute, len(attributes))
	for i, attribute := range attributes {
		result[i] = routingRuleSetAttribute{
			Name:           attribute.Name.ValueString(),
			Value:          attribute.Value.ValueString(),
			IsImage:        attribute.IsImage.ValueBool(),
			HideInPreviews: attribute.HideInPreviews.ValueBool(),
		}
	}
	return &result
}

func mapRoutingRuleChannels(channels *RoutingRuleChannelsModel) *routingRuleChannels {
	if channels == nil {
		return nil
	}

	return &routingRuleChannels{
		OutboundIntegrations:      ListToStringArray(channels.OutboundIntegrations),
		OutboundIntegrationsMuted: channels.OutboundIntegrationsMuted.ValueBool(),
		NotificationChannels:      ListToStringArray(channels.NotificationChannels),
		NotificationChannelsMuted: channels.NotificationChannelsMuted.ValueBool(),
	}
}

func (c *AllQuietAPIClient) CreateRoutingResource(ctx context.Context, data *RoutingModel) (*routingResponse, error) {
	reqBody := mapRoutingCreateRequest(data)

	url := "/routing"
	httpResp, err := c.post(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if err := ensureCreateSuccess(httpResp, nil); err != nil {
		return nil, err
	}

	var result routingResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) DeleteRoutingResource(ctx context.Context, id string) error {
	url := fmt.Sprintf("/routing/%s", url.PathEscape(id))
	httpResp, err := c.delete(ctx, url)
	if err != nil {
		return err
	}
	defer httpResp.Body.Close()

	if err := ensureDeleteSuccess(httpResp); err != nil {
		return err
	}

	return nil
}

func (c *AllQuietAPIClient) UpdateRoutingResource(ctx context.Context, id string, data *RoutingModel) (*routingResponse, error) {
	reqBody := mapRoutingCreateRequest(data)

	url := fmt.Sprintf("/routing/%s", url.PathEscape(id))
	httpResp, err := c.put(ctx, url, reqBody)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result routingResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AllQuietAPIClient) GetRoutingResource(ctx context.Context, id string) (*routingResponse, error) {
	url := fmt.Sprintf("/routing/%s", url.PathEscape(id))
	httpResp, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return nil, logErrorResponse(httpResp, nil)
	}

	var result routingResponse
	err = json.NewDecoder(httpResp.Body).Decode(&result)
	if err != nil {
		return nil, err
	}

	return &result, nil
}
