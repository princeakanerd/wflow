package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

func (a *api) capabilities(w http.ResponseWriter, _ *http.Request, actor ward.Actor) error {
	jsonReply(w, 200, map[string]any{"api": "v1", "version": a.config.Version, "actor": actor, "synthetic": true, "openDemo": a.config.OpenDemo,
		"interpretation": speech.InterpretationLocales(), "voice": a.app.VoiceStatus(), "clock": "simulated",
		"localPersistence": "sqlite", "maxBeds": ward.BedCount,
		"sourceAudio": map[string]any{"optIn": true, "retainedHours": 24}})
	return nil
}

func query[T any](load func(context.Context) (T, error)) endpoint {
	return func(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
		data, err := load(r.Context())
		if err != nil {
			return err
		}
		jsonReply(w, http.StatusOK, data)
		return nil
	}
}

func (a *api) handover(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	bed := 0
	if text := r.URL.Query().Get("bed"); text != "" {
		var err error
		bed, err = strconv.Atoi(text)
		if err != nil {
			return fault.Invalid("INVALID_NUMBER", "Bed must be an integer.")
		}
		if err = ward.CheckBed(bed); err != nil {
			return err
		}
	}
	data, err := a.app.Handover(r.Context(), bed)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) encounterReport(asCSV bool) endpoint {
	return func(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
		report, err := a.app.Report(r.Context(), r.PathValue("id"), !asCSV)
		if err != nil {
			return err
		}
		if asCSV {
			payload, err := report.CSV()
			if err != nil {
				return err
			}
			w.Header().Set("Content-Disposition", `attachment; filename="pehli-saans-observations.csv"`)
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			_, err = w.Write(payload)
			return err
		}
		jsonReply(w, 200, report)
		return nil
	}
}
