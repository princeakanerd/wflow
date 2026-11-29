import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Check, Plus, WifiOff } from '../components/icons';
import { Button, Dialog, ErrorNote } from '../components/ui';
import { useI18n } from '../i18n';
import { ApiError, newId, post } from '../lib/api';
import { enqueue } from '../lib/outbox';
import { keys } from '../lib/queries';
import type { Proposal, ReadingValue, WardView } from '../lib/types';
import { usePrefs } from './prefs';

const FIELDS = ['fhr', 'pulse', 'bp', 'temperature', 'dilation', 'contractions', 'duration', 'liquor'] as const;
type QuickField = (typeof FIELDS)[number];
const LIQUOR_KEYS = ['clear', 'meconium_1', 'meconium_2', 'meconium_3', 'blood', 'intact'] as const;

/**
 * Large-control entry (UI-008): the fallback when speech fails twice, or
 * when gloves come off. Offline, the confirmed entry waits in the outbox
 * with the bed assignment the nurse saw, so the server can detect a change.
 */
export function QuickEntry() {
  const qc = useQueryClient();
  const { sessionId } = usePrefs();
  const { t, field: fieldLabel, liquor: liquorLabel, describeError } = useI18n();
  const [open, setOpen] = useState(false);
  const [bed, setBed] = useState<number | null>(null);
  const [field, setField] = useState<QuickField>('fhr');
  const [digits, setDigits] = useState('');
  const [dia, setDia] = useState('');
  const [liquor, setLiquor] = useState('clear');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<{ text: string; offline: boolean } | null>(null);
  // An exceptional value (FHR <50 or >220, cervix lower than before…) is
  // saved only after the nurse says she rechecked it (RECHECK_REQUIRED).
  const [recheck, setRecheck] = useState(false);
  const [rechecked, setRechecked] = useState(false);
  const ward = qc.getQueryData<WardView>(keys.ward);
  const occupied = ward?.beds.filter((b) => b.encounter && ['first', 'second', 'admission', 'birth'].includes(b.encounter.stage)) ?? [];

  const press = (k: string) => {
    const set = field === 'bp' && digits.length >= 3 && !dia ? setDia : setDigits;
    if (k === '⌫') set((d) => d.slice(0, -1));
    else set((d) => (d + k).slice(0, 5));
  };

  function reading(): ReadingValue | null {
    if (field === 'liquor') return liquor;
    const v = Number(digits);
    if (!digits || Number.isNaN(v)) return null;
    if (field === 'bp') return dia ? { systolic: v, diastolic: Number(dia) } : null;
    return v;
  }

  async function save() {
    const value = reading();
    const target = occupied.find((b) => b.bed === bed);
    if (!bed || value === null || !target?.encounter || !target.assignmentId) return;
    setBusy(true);
    setError(null);
    const valText = typeof value === 'object' ? `${value.systolic}/${value.diastolic}` : field === 'liquor' ? liquorLabel(String(value)) : String(value);
    const summary = `${t('common.bed', { n: bed })} · ${fieldLabel(field)} ${valText}`;
    const observations = [{ field, value }];
    const queueOffline = async () => {
      const now = new Date().toISOString();
      await enqueue({
        key: `offline-${newId()}`, summary,
        body: { sessionId, capturedAt: now, confirmedAt: now, entries: [{ bed, encounterId: target.encounter!.id, assignmentId: target.assignmentId!, expectedRevision: target.encounter!.revision, observedAt: now, observations }] },
      });
      setDone({ text: t('quick.savedLocal', { summary }), offline: true });
    };
    try {
      if (!navigator.onLine) {
        await queueOffline();
      } else {
        const created = await post<{ proposal: Proposal }>('/proposals', { kind: 'record', sessionId, entries: [{ bed, observations }] });
        const ref = { sessionId: created.proposal.sessionId, version: created.proposal.version };
        await post(`/proposals/${created.proposal.id}/arm`, ref);
        try {
          await post(`/proposals/${created.proposal.id}/confirm`, { ...ref, verifiedExceptions: rechecked });
        } catch (e) {
          if (e instanceof ApiError && e.code === 'RECHECK_REQUIRED') {
            await post(`/proposals/${created.proposal.id}/cancel`, ref).catch(() => {});
            setRecheck(true);
            setError(t('quick.recheckError'));
            return;
          }
          throw e;
        }
        setRecheck(false);
        setRechecked(false);
        setDone({ text: t('quick.savedServer', { summary }), offline: false });
        void qc.invalidateQueries();
      }
      setDigits('');
      setDia('');
    } catch (e) {
      if (e instanceof ApiError && e.network) await queueOffline();
      else setError(describeError(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <button type="button" onClick={() => { setOpen(true); setDone(null); }} className="mt-3 flex w-full items-center justify-center gap-2 rounded-xl border border-white/15 bg-white/[0.04] py-2.5 text-xs font-medium text-paper-200 transition hover:bg-white/10">
        <Plus size={15} /> {t('quick.trigger')}
      </button>
      <Dialog open={open} onClose={() => setOpen(false)} title={t('quick.title')} wide>
        <div className="clinical grid grid-cols-1 gap-6 md:grid-cols-[1fr_1fr]">
          <div className="space-y-4">
            <fieldset>
              <legend className="mb-2 text-sm font-semibold text-plum-900">{t('quick.bed')}</legend>
              <div className="grid grid-cols-3 gap-2">
                {occupied.map((b) => (
                  <button key={b.bed} type="button" aria-pressed={bed === b.bed} onClick={() => setBed(b.bed)}
                    className={`min-h-14 rounded-2xl border text-left px-3 ${bed === b.bed ? 'border-plum-800 bg-plum-800 text-paper-50' : 'border-plum-900/15 bg-white'}`}>
                    <span className="block text-lg font-semibold">{t('common.bed', { n: b.bed })}</span>
                    <span className="block truncate text-xs opacity-75">{b.encounter?.name}</span>
                  </button>
                ))}
              </div>
            </fieldset>
            <fieldset>
              <legend className="mb-2 text-sm font-semibold text-plum-900">{t('quick.reading')}</legend>
              <div className="flex flex-wrap gap-2">
                {FIELDS.map((f) => (
                  <button key={f} type="button" aria-pressed={field === f} onClick={() => { setField(f); setDigits(''); setDia(''); }}
                    className={`min-h-12 rounded-full border px-4 text-sm font-medium ${field === f ? 'border-plum-800 bg-plum-800 text-paper-50' : 'border-plum-900/15 bg-white'}`}>
                    {fieldLabel(f)}
                  </button>
                ))}
              </div>
            </fieldset>
          </div>
          <div>
            {field === 'liquor' ? (
              <div className="grid grid-cols-2 gap-2">
                {LIQUOR_KEYS.map((v) => (
                  <button key={v} type="button" aria-pressed={liquor === v} onClick={() => setLiquor(v)}
                    className={`min-h-14 rounded-2xl border px-3 ${liquor === v ? 'border-plum-800 bg-plum-800 text-paper-50' : 'border-plum-900/15 bg-white'}`}>
                    {v === 'intact' ? t('liquor.intactShort') : liquorLabel(v)}
                  </button>
                ))}
              </div>
            ) : (
              <>
                <output aria-live="polite" dir="ltr" className="mb-3 flex h-16 items-center justify-center rounded-2xl bg-white font-mono text-4xl tabular-nums text-plum-900">
                  {field === 'bp' ? `${digits || '—'} / ${dia || '—'}` : digits || '—'}
                </output>
                <div className="grid grid-cols-3 gap-2" dir="ltr">
                  {['1', '2', '3', '4', '5', '6', '7', '8', '9', '.', '0', '⌫'].map((k) => (
                    <button key={k} type="button" onClick={() => press(k)} aria-label={k === '⌫' ? t('quick.delete') : k}
                      className="h-14 rounded-2xl bg-white text-2xl font-semibold text-plum-900 shadow-sm active:scale-95">{k}</button>
                  ))}
                </div>
                {field === 'bp' && <p className="mt-2 text-xs text-ink-soft">{t('quick.bpHint')}</p>}
              </>
            )}
          </div>
        </div>
        {recheck && (
          <label className="mt-4 flex items-start gap-2 rounded-2xl bg-alert-soft p-3 text-alert">
            <input type="checkbox" checked={rechecked} onChange={(e) => setRechecked(e.target.checked)} className="mt-1 size-5" />
            {t('quick.recheckLabel')}
          </label>
        )}
        {error && <div className="mt-4"><ErrorNote>{error}</ErrorNote></div>}
        {done && <p className="mt-4 flex items-center gap-2 rounded-2xl bg-ok-soft px-4 py-3 font-semibold text-ok" role="status">
          {done.offline ? <WifiOff size={18} /> : <Check size={18} />} {done.text}</p>}
        <div className="mt-6 flex justify-end gap-2">
          <Button variant="outline" onClick={() => setOpen(false)}>{t('common.close')}</Button>
          <Button size="lg" onClick={save} loading={busy} disabled={!bed || reading() === null}>{t('quick.confirmSave')}</Button>
        </div>
      </Dialog>
    </>
  );
}
