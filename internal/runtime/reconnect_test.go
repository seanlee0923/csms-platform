package runtime

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// OCPP-J: a Charging Station that reconnects does not send BootNotification
// again. Its messages must be accepted both by the Runtime it was connected to
// and by one that never saw it boot, such as another Pod or a restarted one.
func TestReconnectedStationWorksWithoutBootNotification(t *testing.T) {
	first := httptest.NewServer(newTestServer(t).Handler())
	defer first.Close()
	other := httptest.NewServer(newTestServer(t).Handler())
	defer other.Close()

	tests := []struct {
		version string
		boot    any
		status  any
	}{
		{"ocpp1.6", map[string]any{"chargePointVendor": "vendor", "chargePointModel": "model"}, map[string]any{"connectorId": 1, "errorCode": "NoError", "status": "Available"}},
		{"ocpp2.0.1", map[string]any{"reason": "PowerUp", "chargingStation": map[string]any{"vendorName": "vendor", "model": "model"}}, map[string]any{"timestamp": time.Now().UTC().Format(time.RFC3339), "connectorStatus": "Available", "evseId": 1, "connectorId": 1}},
		{"ocpp2.1", map[string]any{"reason": "PowerUp", "chargingStation": map[string]any{"vendorName": "vendor", "model": "model"}}, map[string]any{"timestamp": time.Now().UTC().Format(time.RFC3339), "connectorStatus": "Available", "evseId": 1, "connectorId": 1}},
	}
	for i, test := range tests {
		identity := []string{"station-16", "station-201", "station-21"}[i]
		dial := func(t *testing.T, serverURL string) *websocket.Conn {
			t.Helper()
			dialer := websocket.Dialer{Subprotocols: []string{test.version}}
			// The Runtime may not have released the previous session yet.
			deadline := time.Now().Add(2 * time.Second)
			for {
				connection, _, err := dialer.Dial(wsURL(serverURL)+"/"+identity, nil)
				if err == nil {
					return connection
				}
				if time.Now().After(deadline) {
					t.Fatal(err)
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		t.Run(test.version, func(t *testing.T) {
			connection := dial(t, first.URL)
			if boot := call(t, connection, "1", "BootNotification", test.boot); boot["status"] != "Accepted" {
				t.Fatalf("boot = %#v", boot)
			}
			connection.Close()

			for name, serverURL := range map[string]string{"same runtime": first.URL, "another runtime": other.URL} {
				t.Run(name, func(t *testing.T) {
					connection := dial(t, serverURL)
					defer connection.Close()
					call(t, connection, "2", "Heartbeat", map[string]any{})
					call(t, connection, "3", "StatusNotification", test.status)
				})
			}
		})
	}
}
