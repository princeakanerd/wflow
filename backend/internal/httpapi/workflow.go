package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/ward"
)

func bedParam(r *http.Request) (int, error) {
	text := r.URL.Query().Get("bed")
	if text == "" {
		return 0, nil
	}
	bed, err := strconv.Atoi(text)
	if err != nil {
		return 0, fault.Invalid("INVALID_NUMBER", "Bed must be an integer.")
	}
	return bed, ward.CheckBed(bed)
}

func (a *api) due(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	fields := r.URL.Query().Get("fields")
	if fields != "" && fields != "fhr" && fields != "all" {
		return fault.Invalid("INVALID_OPTION", "fields must be fhr or all.")
	}
	data, err := a.app.DueTasks(r.Context(), fields == "all")
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) encounters(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	data, err := a.app.Encounters(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) handoverSpeech(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	bed, err := bedParam(r)
	if err != nil {
		return err
	}
	language := r.URL.Query().Get("language")
	if language == "" {
		language = "hi-IN"
	}
	data, err := a.app.HandoverSpeech(r.Context(), bed, language)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) currentShift(w http.ResponseWriter, r *http.Request, actor ward.Actor) error {
	shift, err := a.app.CurrentShift(r.Context(), actor)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, map[string]any{"shift": shift})
	return nil
}

func (a *api) exportBackup(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	backup, err := a.app.ExportBackup(r.Context(), a.config.Version)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Disposition", `attachment; filename="pehli-saans-ward-backup.json"`)
	jsonReply(w, http.StatusOK, backup)
	return nil
}

func (a *api) importPreview(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	kind := r.Header.Get("Content-Type")
	if kind != "application/json" && kind != "application/json; charset=utf-8" {
		return fault.New(415, "JSON_REQUIRED", "Content-Type must be application/json.")
	}
	body, err := requestBody(w, r, 8<<20)
	if err != nil {
		return err
	}
	data, err := a.app.PreviewImport(body)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}

func (a *api) audit(w http.ResponseWriter, r *http.Request, _ ward.Actor) error {
	q := r.URL.Query()
	f := ward.AuditFilter{EncounterID: q.Get("encounterId"), ActorID: q.Get("actorId"),
		DeviceID: q.Get("deviceId"), Type: q.Get("type")}
	for name, target := range map[string]**ward.Instant{"from": &f.From, "to": &f.To} {
		if text := q.Get(name); text != "" {
			var at ward.Instant
			if err := json.Unmarshal([]byte(strconv.Quote(text)), &at); err != nil {
				return fault.Invalid("INVALID_TIME", name+" must be an ISO UTC time.")
			}
			*target = &at
		}
	}
	if text := q.Get("limit"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil {
			return fault.Invalid("INVALID_NUMBER", "Limit must be an integer.")
		}
		f.Limit = n
	}
	data, err := a.app.Audit(r.Context(), f)
	if err != nil {
		return err
	}
	jsonReply(w, http.StatusOK, data)
	return nil
}
