import { useState } from 'react';
import { Link } from 'react-router';
import { Check, Download, Link as LinkIcon, Users } from '../components/icons';
import { Badge, Button, Dialog, ErrorNote, Field, inputClass } from '../components/ui';
import { describeError } from '../lib/api';
import { CHECKIN_LABEL, clock, day, LOCALES } from '../lib/format';
import { downloadFHIR, useEnrollFollowUp, useFollowUps, useLinkABHA, useReferral } from '../lib/queries';
import type { BedView, Locale } from '../lib/types';

export function CarePanel({ bed }: { bed: BedView }) {
  const e = bed.encounter!;
  const [dialog, setDialog] = useState<'abha' | 'referral' | 'enrol' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const followUps = useFollowUps();
  const followUp = followUps.data?.followUps.find((f) => f.encounterId === e.id && f.status === 'active');
  const born = e.stageHistory.some((s) => s.stage === 'birth');

  return (
    <section aria-label="Care continuity" className="rounded-[26px] bg-white p-5 shadow-sm dark:bg-plum-900">
      <h3 className="font-display text-2xl text-plum-900 dark:text-paper-50">Care continuity</h3>
      {error && <div className="mt-3"><ErrorNote onDismiss={() => setError(null)}>{error}</ErrorNote></div>}
      <div className="mt-3 space-y-3">
        <Row icon={<LinkIcon size={18} />} title="ABHA" detail={e.abha ? `${e.abha.number ? `••-••••-••••-${e.abha.number.slice(-4)}` : ''}${e.abha.address ? ` ${e.abha.address}` : ''} · ${e.abha.method}` : 'Not linked'}>
          <Button size="sm" variant="outline" onClick={() => setDialog('abha')}>{e.abha ? 'Change' : 'Link ABHA'}</Button>
        </Row>
        <Row icon={<Download size={18} />} title="FHIR R4 record" detail="Document bundle: mother, newborn, observations, alerts">
          <span className="flex gap-1.5">
            <Button size="sm" variant="outline" onClick={() => downloadFHIR(e.id, e.name).catch((err) => setError(describeError(err)))}>Download</Button>
            <Button size="sm" variant="ghost" aria-label="Download as an ABDM discharge summary" title="Profiled for ABDM (NRCeS DischargeSummaryRecord)"
              onClick={() => downloadFHIR(e.id, e.name, 'abdm').catch((err) => setError(describeError(err)))}>ABDM</Button>
          </span>
        </Row>
        <Row icon={<Check size={18} />} title="Referral packet" detail="Summary for the receiving team, explanation for the family">
          <Button size="sm" variant="outline" onClick={() => setDialog('referral')}>Open</Button>
        </Row>
        {born && (
          <Row icon={<Users size={18} />} title="Postpartum follow-up"
            detail={followUp ? `Active · next ${CHECKIN_LABEL[followUp.checkIns.find((c) => c.status === 'scheduled' || c.status === 'in_progress')?.label ?? ''] ?? '—'}` : 'Not enrolled'}>
            {followUp ? <Link to="/app/follow-up" className="text-sm font-semibold text-plum-700 underline underline-offset-4 dark:text-marigold-300">Open</Link>
              : <Button size="sm" variant="primary" onClick={() => setDialog('enrol')}>Enrol</Button>}
          </Row>
        )}
      </div>
      {dialog === 'abha' && <ABHADialog encounterId={e.id} onClose={() => setDialog(null)} />}
      {dialog === 'referral' && <ReferralDialog encounterId={e.id} onClose={() => setDialog(null)} />}
      {dialog === 'enrol' && <EnrolDialog encounterId={e.id} name={e.name} language={e.language} onClose={() => setDialog(null)} />}
    </section>
  );
}

function Row({ icon, title, detail, children }: { icon: React.ReactNode; title: string; detail: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-3 rounded-2xl bg-plum-900/[0.04] p-3.5 dark:bg-white/5">
      <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-white text-plum-700 shadow-sm dark:bg-plum-800 dark:text-marigold-300">{icon}</span>
      <div className="min-w-0 flex-1">
        <p className="font-semibold">{title}</p>
        <p className="truncate text-sm text-ink-soft dark:text-paper-300">{detail}</p>
      </div>
      {children}
    </div>
  );
}

function ABHADialog({ encounterId, onClose }: { encounterId: string; onClose: () => void }) {
  const link = useLinkABHA();
  const [number, setNumber] = useState('');
  const [address, setAddress] = useState('');
  return (
    <Dialog open onClose={onClose} title="Link ABHA">
      <form className="space-y-4" onSubmit={(ev) => { ev.preventDefault(); link.mutate({ encounterId, number, address }, { onSuccess: onClose }); }}>
        <p className="text-ink-soft">The ABHA is recorded as self-declared until the ABDM gateway verifies it. Audit logs keep only the last four digits.</p>
        <Field label="ABHA number" hint="14 digits, e.g. 12-3456-7890-1234">
          <input className={inputClass} inputMode="numeric" value={number} onChange={(e) => setNumber(e.target.value)} placeholder="12-3456-7890-1234" />
        </Field>
        <Field label="ABHA address" hint="name@abdm (or @sbx in the sandbox)">
          <input className={inputClass} value={address} onChange={(e) => setAddress(e.target.value)} placeholder="meena.devi@abdm" />
        </Field>
        {link.error && <ErrorNote>{describeError(link.error)}</ErrorNote>}
        <Button type="submit" size="lg" className="w-full" loading={link.isPending} disabled={!number && !address}>Link</Button>
      </form>
    </Dialog>
  );
}

function ReferralDialog({ encounterId, onClose }: { encounterId: string; onClose: () => void }) {
  const referral = useReferral(encounterId);
  const r = referral.data;
  return (
    <Dialog open onClose={onClose} title="Referral packet" wide>
      {referral.error && <ErrorNote>{describeError(referral.error)}</ErrorNote>}
      {!r ? <div className="h-40 animate-pulse rounded-2xl bg-plum-900/5" /> : (
        <div className="space-y-5">
          <Badge tone="info" icon={false}>Prepared for the doctor's decision · not a recommendation</Badge>
          <div>
            <p className="eyebrow text-plum-500">For the receiving team</p>
            <ul className="mt-2 space-y-1.5">
              {r.summary.map((s) => <li key={s} className="rounded-xl bg-white px-3 py-2">{s}</li>)}
            </ul>
          </div>
          <div>
            <p className="eyebrow text-plum-500">For the family</p>
            {Object.entries(r.family).map(([l, t]) => <p key={l} lang={l} className="mt-2 rounded-xl bg-white px-3 py-2">{t}</p>)}
          </div>
          <div className="flex gap-2">
            <Button variant="plum" onClick={() => window.print()}>Print</Button>
            <Button variant="outline" onClick={() => void downloadFHIR(encounterId, 'referral')}><Download size={16} /> FHIR record</Button>
            <Button variant="outline" onClick={() => void downloadFHIR(encounterId, 'referral', 'abdm')}><Download size={16} /> ABDM discharge summary</Button>
          </div>
        </div>
      )}
    </Dialog>
  );
}

function EnrolDialog({ encounterId, name, language, onClose }: { encounterId: string; name: string; language?: Locale; onClose: () => void }) {
  const enrol = useEnrollFollowUp();
  const calls = useFollowUps().data?.calls ?? false;
  const [contact, setContact] = useState<'message' | 'call'>('message');
  const [phone, setPhone] = useState('');
  const [lang, setLang] = useState<Locale>(language ?? 'hi-IN');
  const [consent, setConsent] = useState(false);
  const [asha, setAsha] = useState<{ name: string; phone: string; village: string; language: Locale | '' }>({ name: '', phone: '', village: '', language: '' });
  const created = enrol.data?.followUp;
  return (
    <Dialog open onClose={onClose} title="Postpartum follow-up" wide>
      {created ? (
        <div className="space-y-4">
          <p className="flex items-center gap-2 rounded-2xl bg-ok-soft p-4 font-semibold text-ok"><Check /> {name} is enrolled.</p>
          <ol className="grid grid-cols-1 gap-2 sm:grid-cols-4">
            {created.checkIns.map((c) => (
              <li key={c.id} className="rounded-2xl bg-white p-3 text-sm">
                <p className="font-semibold">{CHECKIN_LABEL[c.label]}</p>
                <p className="text-ink-soft">{day(c.dueAt)} · {clock(c.dueAt)}</p>
              </li>
            ))}
          </ol>
          <Link to="/app/follow-up" className="inline-flex h-12 items-center rounded-full bg-plum-800 px-6 font-semibold text-paper-50">Open the follow-up console</Link>
        </div>
      ) : (
        <form className="space-y-4" onSubmit={(ev) => {
          ev.preventDefault();
          enrol.mutate({ encounterId, phone, language: lang, consent, contact, asha: asha.name ? { name: asha.name, phone: asha.phone || undefined, village: asha.village || undefined, language: asha.language || undefined } : undefined });
        }}>
          <p className="text-ink-soft">
            Four yes/no danger-sign questions at 24 h, 48 h, day 7 and week 6 after discharge, in her language. A “yes” tells her to come in
            and messages her ASHA, if her mobile is given, with the danger sign and the mother's number.
          </p>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field label="Mother's mobile" hint="10-digit Indian mobile number">
              <input className={inputClass} inputMode="tel" autoComplete="off" required value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="98765 43210" />
            </Field>
            {calls && (
              <Field label="Contact by" hint="A call suits a basic phone, or a mother who prefers to listen">
                <select className={inputClass} value={contact} onChange={(e) => setContact(e.target.value as 'message' | 'call')}>
                  <option value="message">WhatsApp message</option>
                  <option value="call">Voice call (press 1 or 2)</option>
                </select>
              </Field>
            )}
            <Field label="Her language">
              <select className={inputClass} value={lang} onChange={(e) => setLang(e.target.value as Locale)}>
                {LOCALES.map((l) => <option key={l.locale} value={l.locale}>{l.native} · {l.name}</option>)}
              </select>
            </Field>
            <Field label="ASHA name"><input className={inputClass} value={asha.name} onChange={(e) => setAsha({ ...asha, name: e.target.value })} placeholder="Kamla" /></Field>
            <Field label="ASHA village"><input className={inputClass} value={asha.village} onChange={(e) => setAsha({ ...asha, village: e.target.value })} placeholder="Mahmudabad" /></Field>
            <Field label="ASHA's mobile" hint="She is messaged when a task is raised">
              <input className={inputClass} inputMode="tel" autoComplete="off" value={asha.phone} onChange={(e) => setAsha({ ...asha, phone: e.target.value })} placeholder="91234 56789" />
            </Field>
            <Field label="ASHA's language">
              <select className={inputClass} value={asha.language} onChange={(e) => setAsha({ ...asha, language: e.target.value as Locale | '' })}>
                <option value="">Same as the mother's</option>
                {LOCALES.map((l) => <option key={l.locale} value={l.locale}>{l.native} · {l.name}</option>)}
              </select>
            </Field>
          </div>
          <label className="flex items-start gap-3 rounded-2xl bg-white p-4">
            <input type="checkbox" required checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-1 size-5" />
            <span>{name} agreed to be contacted on this number after discharge, and knows she can stop at any time.</span>
          </label>
          {enrol.error && <ErrorNote>{describeError(enrol.error)}</ErrorNote>}
          <Button type="submit" size="lg" className="w-full" loading={enrol.isPending} disabled={!consent}>Enrol</Button>
        </form>
      )}
    </Dialog>
  );
}
