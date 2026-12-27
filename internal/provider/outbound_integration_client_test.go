package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func describeBoolPointer(value *bool) string {
	if value == nil {
		return "null"
	}
	return fmt.Sprintf("%t", *value)
}

func TestMapOutboundIntegrationCreateRequest_SendsForwardingFlagsOnlyWhenConfigured(t *testing.T) {
	cases := map[string]struct {
		planned types.Bool
		want    string
	}{
		"left out when not configured": {types.BoolUnknown(), "null"},
		"left out when null":           {types.BoolNull(), "null"},
		"sent when true":               {types.BoolValue(true), "true"},
		"sent when false":              {types.BoolValue(false), "false"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			request := mapOutboundIntegrationCreateRequest(&OutboundIntegrationModel{
				TriggersOnlyOnForwarded:     tc.planned,
				SkipUpdatingAfterForwarding: tc.planned,
			})

			if got := describeBoolPointer(request.TriggersOnlyOnForwarded); got != tc.want {
				t.Errorf("triggersOnlyOnForwarded: got %s, want %s", got, tc.want)
			}
			if got := describeBoolPointer(request.SkipUpdatingAfterForwarding); got != tc.want {
				t.Errorf("skipUpdatingAfterForwarding: got %s, want %s", got, tc.want)
			}
		})
	}
}
