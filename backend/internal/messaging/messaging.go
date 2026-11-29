// Package messaging sends postpartum follow-up messages to mothers and reads
// their replies [BFR-FUP-03]. A Channel is chosen in configuration: the
// in-app simulator for demonstrations and tests, or the WhatsApp Business
// Cloud API; and, for mothers enrolled for calls, Twilio voice calls or the
// call simulator (twilio.go).
package messaging

import (
	"context"
	"errors"

	"pehli-saans/backend/internal/ward"
)

// Channel delivers one outbound message and returns the provider's ID for
// it, which later delivery receipts refer to.
type Channel interface {
	Name() string
	Send(ctx context.Context, m ward.Outbound) (providerID string, err error)
}

// Simulator "delivers" instantly. The app shows the conversation on a
// simulated phone and the mother's replies are posted back through the API.
type Simulator struct{}

func (Simulator) Name() string { return "simulator" }

func (Simulator) Send(_ context.Context, m ward.Outbound) (string, error) {
	if m.To == "" || m.Message.Text == "" {
		return "", errors.New("empty recipient or message")
	}
	return "sim." + m.Message.ID, nil
}
