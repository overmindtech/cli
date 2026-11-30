package adapters_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/overmindtech/cli/go/sdp-go"
)

// assertAttributesRedacted fails when a planted secret value is in the item
// attributes, or when a key or name that redaction must keep is gone.
func assertAttributesRedacted(t *testing.T, item *sdp.Item, secrets, kept []string) {
	t.Helper()

	attrsJSON, err := json.Marshal(item.GetAttributes().GetAttrStruct().AsMap())
	if err != nil {
		t.Fatalf("marshal attributes: %v", err)
	}
	for _, secret := range secrets {
		if strings.Contains(string(attrsJSON), secret) {
			t.Errorf("plaintext value %q leaked in attributes: %s", secret, attrsJSON)
		}
	}
	for _, name := range kept {
		if !strings.Contains(string(attrsJSON), name) {
			t.Errorf("expected %q to remain in attributes: %s", name, attrsJSON)
		}
	}
}
