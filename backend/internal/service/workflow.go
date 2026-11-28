package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"pehli-saans/backend/internal/fault"
	"pehli-saans/backend/internal/i18n"
	"pehli-saans/backend/internal/input"
	"pehli-saans/backend/internal/ward"
)

// BackupLister is implemented by stores that keep ward backups.
type BackupLister interface {
	Backups(ctx context.Context) (any, error)
}

func (app *Service) snapshot(ctx context.Context) (*ward.State, ward.Instant, error) {
	return app.store.Snapshot(ctx, app.clock)
}

// Config returns the active clinical profile and clock mode.
func (app *Service) Config(ctx context.Context) (map[string]any, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	profile := ward.Profile()
	profile["clockMode"] = s.ClockMode()
	profile["asOf"] = now
	profile["timezone"] = s.Timezone
	return profile, nil
}

// EncounterSummary is one row of the encounter list.
type EncounterSummary struct {
	*ward.Encounter
	Bed *int `json:"bed"`
}

func (app *Service) Encounters(ctx context.Context, status string) (map[string]any, error) {
	if !slices.Contains([]string{"", "active", "closed", "all"}, status) {
		return nil, fault.Invalid("INVALID_OPTION", "Status must be active, closed or all.")
	}
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := []EncounterSummary{}
	for _, e := range s.Encounters {
		active := e.Stage == "admission" || e.Stage == "first" || e.Stage == "second"
		if (status == "" || status == "active") && !active || status == "closed" && active {
			continue
		}
		row := EncounterSummary{Encounter: e}
		for _, a := range s.Assignments {
			if a.EncounterID == e.ID && a.EndedAt == nil {
				bed := a.Bed
				row.Bed = &bed
			}
		}
		out = append(out, row)
	}
	return map[string]any{"asOf": now, "encounters": out}, nil
}

// DueTasks lists due observations; all includes every parameter, not only FHR.
func (app *Service) DueTasks(ctx context.Context, all bool) (map[string]any, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	view := s.View(now)
	data := map[string]any{"asOf": now, "tasks": ward.DueTasks(view, all)}
	if !all {
		data["answer"] = ward.DueSummary(view)
	}
	return data, nil
}

func (app *Service) HandoverSpeech(ctx context.Context, bed int, language string) (map[string]any, error) {
	if !i18n.Has(language) {
		return nil, fault.Invalid("INVALID_OPTION", "Language must be one of "+strings.Join(i18n.Locales(), ", ")+".")
	}
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	chunks, err := s.HandoverSpeech(now, bed, language, app.clock())
	if err != nil {
		return nil, err
	}
	return map[string]any{"asOf": now, "wardRevision": s.Revision, "language": language, "chunks": chunks}, nil
}

func (app *Service) CurrentShift(ctx context.Context, actor ward.Actor) (*ward.Shift, error) {
	s, err := app.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	if shift := s.CurrentShift(actor.ID); shift != nil {
		return shift, nil
	}
	return nil, fault.New(404, "NO_ACTIVE_SHIFT", "No active shift for this recorder.")
}

// ExportBackup returns the schema-versioned ward export, without audio.
func (app *Service) ExportBackup(ctx context.Context, version string) (ward.Backup, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return ward.Backup{}, err
	}
	return ward.Backup{Schema: ward.BackupSchema, SchemaVersion: ward.BackupSchemaVersion, ServerVersion: version,
		GeneratedAt: now, Synthetic: true, ClockMode: s.ClockMode(), State: s}, nil
}

// PreviewImport validates an uploaded backup without changing anything.
func (app *Service) PreviewImport(body []byte) (map[string]any, error) {
	var b ward.Backup
	if !json.Valid(body) || json.Unmarshal(body, &b) != nil {
		return nil, fault.New(400, "INVALID_JSON", "The backup is not valid JSON.")
	}
	if b.Schema != ward.BackupSchema || b.SchemaVersion != ward.BackupSchemaVersion {
		return nil, fault.Invalid("UNSUPPORTED_BACKUP", "This backup schema or version is not supported.")
	}
	v := ward.Validate(b.State)
	return map[string]any{"validation": v, "generatedAt": b.GeneratedAt, "serverVersion": b.ServerVersion,
		"changesApplied": false}, nil
}

func (app *Service) Audit(ctx context.Context, f ward.AuditFilter) (map[string]any, error) {
	for _, id := range []string{f.EncounterID, f.ActorID} {
		if id != "" && !input.ID(id) {
			return nil, fault.Invalid("INVALID_ID", "Filters must be stable identifiers.")
		}
	}
	s, err := app.store.Load(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.AuditQuery(f)
	if err != nil {
		return nil, err
	}
	return map[string]any{"events": rows, "count": len(rows)}, nil
}

func (app *Service) Pilot(ctx context.Context) (ward.PilotMetrics, error) {
	s, now, err := app.snapshot(ctx)
	if err != nil {
		return ward.PilotMetrics{}, err
	}
	return s.Pilot(now), nil
}

func (app *Service) Backups(ctx context.Context) (any, error) {
	lister, ok := app.store.(BackupLister)
	if !ok {
		return nil, fault.New(501, "BACKUPS_UNAVAILABLE", "This store does not list backups.")
	}
	return lister.Backups(ctx)
}
