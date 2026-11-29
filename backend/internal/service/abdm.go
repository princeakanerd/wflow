package service

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"pehli-saans/backend/internal/abdm"
	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/ward"
)

// ABDM exchange as a Health Information Provider [BFR-ABD-03..05]: linking
// encounters as care contexts, consent notifications, and encrypted
// transfers of the ABDM-profiled record. Callbacks only record what the
// gateway said; RunABDM, in the sweeper, makes every call.

// WithABDM attaches the ABDM gateway; nil leaves ABDM off.
func (app *Service) WithABDM(g *abdm.Gateway) *Service {
	app.abdm = g
	return app
}

// ABDMEnabled reports whether the gateway is configured.
func (app *Service) ABDMEnabled() bool { return app.abdm != nil }

// VerifyABDMCallback checks the gateway's signature on a callback.
func (app *Service) VerifyABDMCallback(ctx context.Context, authorization string) error {
	if app.abdm == nil {
		return fault.New(404, "ABDM_DISABLED", "ABDM is not configured.")
	}
	if err := app.abdm.VerifyCallback(ctx, authorization); err != nil {
		return fault.New(401, "INVALID_SIGNATURE", "The gateway's token did not verify.")
	}
	return nil
}

// LinkCareContext queues linking an encounter to the mother's ABHA.
func (app *Service) LinkCareContext(ctx context.Context, actor ward.Actor, encounterID string) (map[string]any, error) {
	if app.abdm == nil {
		return nil, fault.Conflict("ABDM_DISABLED", "ABDM is not configured on this server.")
	}
	var link ward.CareContextLink
	err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		l, err := s.RequestCareContextLink(actor, encounterID, s.Now(app.clock()))
		if err == nil {
			link = *l
		}
		return err == nil, err
	})
	return map[string]any{"link": link}, err
}

// ABDMStatus summarises links, consents and transfers for staff.
func (app *Service) ABDMStatus(ctx context.Context) (map[string]any, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"asOf": now, "enabled": app.abdm != nil, "links": []any{}, "consents": []any{}, "requests": []any{}}
	if s.ABDM != nil {
		links := make([]map[string]any, 0, len(s.ABDM.Links))
		for _, l := range s.ABDM.Links {
			links = append(links, map[string]any{"encounterId": l.EncounterID, "careContext": l.Reference, "status": l.Status, "error": l.Error})
		}
		requests := make([]map[string]any, 0, len(s.ABDM.Requests))
		for _, r := range s.ABDM.Requests {
			requests = append(requests, map[string]any{"transactionId": r.TransactionID, "consentId": r.ConsentID, "status": r.Status, "reason": r.Reason})
		}
		consents := make([]map[string]any, 0, len(s.ABDM.Consents))
		for _, c := range s.ABDM.Consents {
			consents = append(consents, map[string]any{"id": c.ID, "status": c.Status, "careContexts": c.CareContexts, "dataEraseAt": c.EraseAt})
		}
		out["links"], out["consents"], out["requests"] = links, consents, requests
	}
	return out, nil
}

type gatewayResponse struct {
	RequestID string `json:"requestId"`
}

type gatewayError struct {
	Code    any    `json:"code"`
	Message string `json:"message"`
}

func (e *gatewayError) text() string {
	if e == nil {
		return ""
	}
	return fmt.Sprint(e.Code, " ", e.Message)
}

// ABDMLinkToken applies the on-generate-token callback.
func (app *Service) ABDMLinkToken(ctx context.Context, body []byte) error {
	var in struct {
		LinkToken string          `json:"linkToken"`
		Response  gatewayResponse `json:"response"`
		Error     *gatewayError   `json:"error"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return fault.Invalid("INVALID_CALLBACK", "Unreadable callback.")
	}
	return app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		return s.LinkTokenIssued(in.Response.RequestID, in.LinkToken, in.Error.text(), s.Now(app.clock())), nil
	})
}

// ABDMLinked applies the on-carecontext callback.
func (app *Service) ABDMLinked(ctx context.Context, body []byte) error {
	var in struct {
		Response gatewayResponse `json:"response"`
		Error    *gatewayError   `json:"error"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return fault.Invalid("INVALID_CALLBACK", "Unreadable callback.")
	}
	return app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		return s.CareContextLinked(in.Response.RequestID, in.Error.text(), s.Now(app.clock())), nil
	})
}

// ABDMConsentNotify applies a consent notification for this HIP.
func (app *Service) ABDMConsentNotify(ctx context.Context, requestID string, body []byte) error {
	var in struct {
		Notification struct {
			ConsentID     string `json:"consentId"`
			Status        string `json:"status"`
			ConsentDetail *struct {
				HIP struct {
					ID string `json:"id"`
				} `json:"hip"`
				CareContexts []struct {
					CareContextReference string `json:"careContextReference"`
				} `json:"careContexts"`
				HITypes    []string `json:"hiTypes"`
				Permission struct {
					DateRange struct {
						From time.Time `json:"from"`
						To   time.Time `json:"to"`
					} `json:"dateRange"`
					DataEraseAt time.Time `json:"dataEraseAt"`
				} `json:"permission"`
			} `json:"consentDetail"`
		} `json:"notification"`
	}
	if err := json.Unmarshal(body, &in); err != nil || in.Notification.ConsentID == "" {
		return fault.Invalid("INVALID_CALLBACK", "Unreadable consent notification.")
	}
	n := ward.ConsentNotice{ConsentID: in.Notification.ConsentID, Status: in.Notification.Status, RequestID: requestID}
	if d := in.Notification.ConsentDetail; d != nil {
		if d.HIP.ID != "" && d.HIP.ID != app.abdm.HIPID {
			return fault.Invalid("WRONG_HIP", "The consent is for another facility.")
		}
		for _, c := range d.CareContexts {
			n.CareContexts = append(n.CareContexts, c.CareContextReference)
		}
		n.HITypes, n.From, n.To, n.EraseAt = d.HITypes, d.Permission.DateRange.From, d.Permission.DateRange.To, d.Permission.DataEraseAt
	}
	return app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		s.ConsentNotified(n, s.Now(app.clock()))
		return true, nil
	})
}

// ABDMHIRequest applies a health-information request.
func (app *Service) ABDMHIRequest(ctx context.Context, requestID string, body []byte) error {
	var in struct {
		TransactionID string `json:"transactionId"`
		HIRequest     struct {
			Consent struct {
				ID string `json:"id"`
			} `json:"consent"`
			DateRange struct {
				From time.Time `json:"from"`
				To   time.Time `json:"to"`
			} `json:"dateRange"`
			DataPushURL string `json:"dataPushUrl"`
			KeyMaterial struct {
				CryptoAlg   string `json:"cryptoAlg"`
				Curve       string `json:"curve"`
				DHPublicKey struct {
					Expiry   time.Time `json:"expiry"`
					KeyValue string    `json:"keyValue"`
				} `json:"dhPublicKey"`
				Nonce string `json:"nonce"`
			} `json:"keyMaterial"`
		} `json:"hiRequest"`
	}
	if err := json.Unmarshal(body, &in); err != nil || in.TransactionID == "" {
		return fault.Invalid("INVALID_CALLBACK", "Unreadable health-information request.")
	}
	k := in.HIRequest.KeyMaterial
	if k.CryptoAlg != "ECDH" || k.Curve != "Curve25519" {
		return fault.Invalid("UNSUPPORTED_KEY", "Only ECDH on Curve25519 is supported.")
	}
	n := ward.HIRequestNotice{TransactionID: in.TransactionID, ConsentID: in.HIRequest.Consent.ID, RequestID: requestID,
		PushURL: in.HIRequest.DataPushURL, PeerKey: k.DHPublicKey.KeyValue, PeerNonce: k.Nonce,
		From: in.HIRequest.DateRange.From, To: in.HIRequest.DateRange.To, KeyExpiry: k.DHPublicKey.Expiry}
	return app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		s.HIRequested(n, s.Now(app.clock()))
		return true, nil
	})
}

// RunABDM makes the gateway calls that are due: link tokens and links,
// consent acknowledgements, and transfers.
func (app *Service) RunABDM(ctx context.Context) error {
	if app.abdm == nil {
		return nil
	}
	g := app.abdm
	var errs []error
	var links []ward.LinkWork
	var consents []ward.ABDMConsent
	var transfers []ward.TransferWork
	if err := app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		links, consents, transfers = s.ClaimLinkWork(s.Now(app.clock())), s.ConsentAckWork(), s.ClaimTransfers()
		return len(links)+len(transfers) > 0, nil
	}); err != nil {
		return err
	}
	for _, w := range links {
		var err error
		if w.Step == "token" {
			err = g.Post(ctx, "/v3/token/generate-token", w.RequestID, map[string]any{"abhaNumber": w.ABHANumber,
				"abhaAddress": w.ABHAAddress, "name": w.Name, "gender": w.Gender, "yearOfBirth": w.YearOfBirth}, nil)
		} else {
			err = g.Post(ctx, "/hip/v3/link/carecontext", w.RequestID, map[string]any{"abhaNumber": w.ABHANumber,
				"abhaAddress": w.ABHAAddress, "patient": []map[string]any{{"referenceNumber": w.EncounterID, "display": w.Name,
					"careContexts": []map[string]string{{"referenceNumber": w.Reference, "display": w.Display}},
					"hiType":       "DischargeSummary", "count": 1}}}, map[string]string{"X-LINK-TOKEN": w.Token})
		}
		if err != nil {
			errs = append(errs, err)
			_ = app.store.Mutate(ctx, func(s *ward.State) (bool, error) { s.LinkCallFailed(w.RequestID, err.Error()); return true, nil })
		}
	}
	for _, c := range consents {
		if err := g.Post(ctx, "/consent/v3/request/hip/on-notify", abdm.NewRequestID(), map[string]any{
			"acknowledgement": map[string]string{"status": "ok", "consentId": c.ID},
			"response":        map[string]string{"requestId": c.RequestID}}, nil); err != nil {
			errs = append(errs, err)
			continue
		}
		_ = app.store.Mutate(ctx, func(s *ward.State) (bool, error) { s.ConsentAcked(c.ID, c.RequestID); return true, nil })
	}
	for _, t := range transfers {
		if err := app.transfer(ctx, t); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (app *Service) transfer(ctx context.Context, t ward.TransferWork) error {
	g, r := app.abdm, t.Request
	if t.Ack {
		ack := map[string]any{"hiRequest": map[string]string{"transactionId": r.TransactionID, "sessionStatus": "ACKNOWLEDGED"},
			"response": map[string]string{"requestId": r.RequestID}}
		if r.Status == "rejected" {
			ack["hiRequest"] = map[string]string{"transactionId": r.TransactionID, "sessionStatus": "ERRORED"}
			ack["error"] = map[string]string{"code": "ABDM-1000", "message": r.Reason}
		}
		if err := g.Post(ctx, "/data-flow/v3/health-information/hip/on-request", abdm.NewRequestID(), ack, nil); err != nil {
			return err
		}
		_ = app.store.Mutate(ctx, func(s *ward.State) (bool, error) { s.TransferAcked(r.TransactionID); return true, nil })
		if r.Status == "rejected" {
			return nil
		}
	}
	failure := ""
	entries, statuses, err := app.encryptForTransfer(ctx, t)
	switch {
	case err != nil:
		failure = err.Error()
	case len(entries) == 0:
		failure = "no linked care context of this facility in the consent"
	}
	var own abdm.KeyMaterial
	if failure == "" {
		own = entries[0].key
		list := make([]map[string]string, 0, len(entries))
		for _, e := range entries {
			list = append(list, e.entry)
		}
		push := map[string]any{"pageNumber": 1, "pageCount": 1, "transactionId": r.TransactionID, "entries": list,
			"keyMaterial": map[string]any{"cryptoAlg": "ECDH", "curve": "Curve25519",
				"dhPublicKey": map[string]string{"expiry": app.clock().Add(30 * time.Minute).UTC().Format(time.RFC3339),
					"parameters": "Curve25519/32byte random key", "keyValue": own.X509PublicKey},
				"nonce": own.Nonce}}
		if err := g.PushData(ctx, r.PushURL, push); err != nil {
			failure = err.Error()
		}
	}
	session, hi := "TRANSFERRED", "DELIVERED"
	if failure != "" {
		session, hi = "FAILED", "ERRORED"
	}
	responses := []map[string]string{}
	for _, ref := range statuses {
		responses = append(responses, map[string]string{"careContextReference": ref, "hiStatus": hi, "description": failure})
	}
	notifyErr := g.Post(ctx, "/data-flow/v3/health-information/notify", abdm.NewRequestID(), map[string]any{"notification": map[string]any{
		"consentId": r.ConsentID, "transactionId": r.TransactionID, "doneAt": app.clock().UTC().Format(time.RFC3339),
		"notifier":           map[string]string{"type": "HIP", "id": g.HIPID},
		"statusNotification": map[string]any{"sessionStatus": session, "hipId": g.HIPID, "statusResponses": responses}}}, nil)
	app.metrics.Inc("pehli_abdm_transfers_total", "ABDM health-information transfers by outcome.", "outcome", session)
	_ = app.store.Mutate(ctx, func(s *ward.State) (bool, error) {
		s.TransferDone(r.TransactionID, failure, s.Now(app.clock()))
		return true, nil
	})
	return notifyErr
}

type encryptedEntry struct {
	entry map[string]string
	key   abdm.KeyMaterial
}

// encryptForTransfer encrypts each consented care context's ABDM-profiled
// record with one fresh key pair for this transfer.
func (app *Service) encryptForTransfer(ctx context.Context, t ward.TransferWork) ([]encryptedEntry, []string, error) {
	key, err := abdm.GenerateKeyMaterial()
	if err != nil {
		return nil, t.References, err
	}
	var out []encryptedEntry
	for i, id := range t.Encounters {
		bundle, err := app.FHIR(ctx, id)
		if err != nil {
			return nil, t.References, err
		}
		raw, err := json.Marshal(app.ProfileForABDM(bundle)) // compact UTF-8, as ABDM expects
		if err != nil {
			return nil, t.References, err
		}
		content, err := abdm.Encrypt(raw, key.Nonce, t.Request.PeerNonce, key.PrivateKey, t.Request.PeerKey)
		if err != nil {
			return nil, t.References, err
		}
		sum := md5.Sum([]byte(content))
		out = append(out, encryptedEntry{key: key, entry: map[string]string{"content": content, "media": "application/fhir+json",
			"checksum": hex.EncodeToString(sum[:]), "careContextReference": t.References[i]}})
	}
	return out, t.References, nil
}
