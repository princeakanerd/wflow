import { useState } from 'react';
import { Link } from 'react-router';
import { Check, Download, Link as LinkIcon, Users } from '../components/icons';
import { Badge, Button, Dialog, ErrorNote, Field, inputClass } from '../components/ui';
import { useI18n } from '../i18n';
import { clock, day, LOCALES } from '../lib/format';
import { downloadFHIR, useEnrollFollowUp, useFollowUps, useLinkABHA, useReferral } from '../lib/queries';
import type { BedView, Locale } from '../lib/types';

export function CarePanel({ bed }: { bed: BedView }) {
  const { t, checkIn, describeError } = useI18n();
  const e = bed.encounter!;
  const [dialog, setDialog] = useState<'abha' | 'referral' | 'enrol' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const followUps = useFollowUps();
  const followUp = followUps.data?.followUps.find((f) => f.encounterId === e.id && f.status === 'active');
  const born = e.stageHistory.some((s) => s.stage === 'birth');
  const nextCheckIn = followUp?.checkIns.find((c) => c.status === 'scheduled' || c.status === 'in_progress')?.label;

  return (
    <section aria-label={t('care.title')} className="rounded-2xl border border-plum-900/8 bg-white p-4 dark:border-white/10 dark:bg-plum-900 sm:p-5">
      <h3 className="font-display text-xl text-plum-900 dark:text-paper-50">{t('care.title')}</h3>
      {error && <div className="mt-2.5"><ErrorNote onDismiss={() => setError(null)}>{error}</ErrorNote></div>}
      <div className="mt-2 divide-y divide-plum-900/8 dark:divide-white/8">
        <Row icon={<LinkIcon size={16} />} title="ABHA" detail={e.abha ? `${e.abha.number ? `••-••••-••••-${e.abha.number.slice(-4)}` : ''}${e.abha.address ? ` ${e.abha.address}` : ''} · ${e.abha.method}` : t('care.notLinked')}>
          <Button size="sm" variant="outline" onClick={() => setDialog('abha')}>{e.abha ? t('care.change') : t('care.linkAbha')}</Button>
        </Row>
        <Row icon={<Download size={16} />} title={t('care.fhirTitle')} detail={t('care.fhirDetail')}>
          <span className="flex gap-1.5">
            <Button size="sm" variant="outline" onClick={() => downloadFHIR(e.id, e.name).catch((err) => setError(describeError(err)))}>{t('common.download')}</Button>
            <Button size="sm" variant="ghost" aria-label={t('care.abdmAria')} title={t('care.abdmTitle')}
              onClick={() => downloadFHIR(e.id, e.name, 'abdm').catch((err) => setError(describeError(err)))}>ABDM</Button>
          </span>
        </Row>
        <Row icon={<Check size={16} />} title={t('care.referralTitle')} detail={t('care.referralDetail')}>
          <Button size="sm" variant="outline" onClick={() => setDialog('referral')}>{t('common.open')}</Button>
        </Row>
        {born && (
          <Row icon={<Users size={16} />} title={t('care.followUpTitle')}
            detail={followUp ? t('care.activeNext', { next: nextCheckIn ? checkIn(nextCheckIn) : '—' }) : t('care.notEnrolled')}>
            {followUp ? <Link to="/app/follow-up" className="text-sm font-semibold text-plum-700 underline underline-offset-4 dark:text-marigold-300">{t('common.open')}</Link>
              : <Button size="sm" variant="primary" onClick={() => setDialog('enrol')}>{t('care.enrol')}</Button>}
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
    <div className="flex items-center gap-3 py-3 first:pt-1.5 last:pb-0">
      <span className="grid size-9 shrink-0 place-items-center rounded-xl bg-plum-900/[0.04] text-plum-700 dark:bg-white/8 dark:text-marigold-300">{icon}</span>
      <div className="min-w-0 flex-1">
        <p className="text-sm font-semibold leading-tight">{title}</p>
        <p className="mt-0.5 truncate text-xs text-ink-soft dark:text-paper-300">{detail}</p>
      </div>
      {children}
    </div>
  );
}

function ABHADialog({ encounterId, onClose }: { encounterId: string; onClose: () => void }) {
  const { t, describeError } = useI18n();
  const link = useLinkABHA();
  const [number, setNumber] = useState('');
  const [address, setAddress] = useState('');
  return (
    <Dialog open onClose={onClose} title={t('care.linkAbha')}>
      <form className="space-y-4" onSubmit={(ev) => { ev.preventDefault(); link.mutate({ encounterId, number, address }, { onSuccess: onClose }); }}>
        <p className="text-ink-soft">{t('care.abhaDesc')}</p>
        <Field label={t('care.abhaNumber')} hint={t('care.abhaNumberHint')}>
          <input className={inputClass} inputMode="numeric" dir="ltr" value={number} onChange={(e) => setNumber(e.target.value)} placeholder="12-3456-7890-1234" />
        </Field>
        <Field label={t('care.abhaAddress')} hint={t('care.abhaAddressHint')}>
          <input className={inputClass} dir="ltr" value={address} onChange={(e) => setAddress(e.target.value)} placeholder="meena.devi@abdm" />
        </Field>
        {link.error && <ErrorNote>{describeError(link.error)}</ErrorNote>}
        <Button type="submit" size="lg" className="w-full" loading={link.isPending} disabled={!number && !address}>{t('care.link')}</Button>
      </form>
    </Dialog>
  );
}

function ReferralDialog({ encounterId, onClose }: { encounterId: string; onClose: () => void }) {
  const { t, describeError } = useI18n();
  const referral = useReferral(encounterId);
  const r = referral.data;
  return (
    <Dialog open onClose={onClose} title={t('care.referralTitle')} wide>
      {referral.error && <ErrorNote>{describeError(referral.error)}</ErrorNote>}
      {!r ? <div className="h-40 animate-pulse rounded-2xl bg-plum-900/5" /> : (
        <div className="space-y-5">
          <Badge tone="info" icon={false}>{t('care.referralNotice')}</Badge>
          <div>
            <p className="eyebrow text-plum-500">{t('care.forReceivingTeam')}</p>
            <ul className="mt-2 space-y-1.5">
              {r.summary.map((s) => <li key={s} className="rounded-xl bg-white px-3 py-2">{s}</li>)}
            </ul>
          </div>
          <div>
            <p className="eyebrow text-plum-500">{t('care.forFamily')}</p>
            {Object.entries(r.family).map(([l, text]) => <p key={l} lang={l} className="mt-2 rounded-xl bg-white px-3 py-2">{text}</p>)}
          </div>
          <div className="flex flex-wrap gap-2">
            <Button variant="plum" onClick={() => window.print()}>{t('common.print')}</Button>
            <Button variant="outline" onClick={() => void downloadFHIR(encounterId, 'referral')}><Download size={16} /> {t('care.fhirRecord')}</Button>
            <Button variant="outline" onClick={() => void downloadFHIR(encounterId, 'referral', 'abdm')}><Download size={16} /> {t('care.abdmSummary')}</Button>
          </div>
        </div>
      )}
    </Dialog>
  );
}

function EnrolDialog({ encounterId, name, language, onClose }: { encounterId: string; name: string; language?: Locale; onClose: () => void }) {
  const { t, checkIn, describeError } = useI18n();
  const enrol = useEnrollFollowUp();
  const calls = useFollowUps().data?.calls ?? false;
  const [contact, setContact] = useState<'message' | 'call'>('message');
  const [phone, setPhone] = useState('');
  const [lang, setLang] = useState<Locale>(language ?? 'hi-IN');
  const [consent, setConsent] = useState(false);
  const [asha, setAsha] = useState<{ name: string; phone: string; village: string; language: Locale | '' }>({ name: '', phone: '', village: '', language: '' });
  const created = enrol.data?.followUp;
  return (
    <Dialog open onClose={onClose} title={t('care.followUpTitle')} wide>
      {created ? (
        <div className="space-y-4">
          <p className="flex items-center gap-2 rounded-2xl bg-ok-soft p-4 font-semibold text-ok"><Check /> {t('care.enrolledBanner', { name })}</p>
          <ol className="grid grid-cols-1 gap-2 sm:grid-cols-4">
            {created.checkIns.map((c) => (
              <li key={c.id} className="rounded-2xl bg-white p-3 text-sm">
                <p className="font-semibold">{checkIn(c.label)}</p>
                <p className="text-ink-soft">{day(c.dueAt)} · {clock(c.dueAt)}</p>
              </li>
            ))}
          </ol>
          <Link to="/app/follow-up" className="inline-flex h-12 items-center rounded-full bg-plum-800 px-6 font-semibold text-paper-50">{t('care.openFollowUpConsole')}</Link>
        </div>
      ) : (
        <form className="space-y-4" onSubmit={(ev) => {
          ev.preventDefault();
          enrol.mutate({ encounterId, phone, language: lang, consent, contact, asha: asha.name ? { name: asha.name, phone: asha.phone || undefined, village: asha.village || undefined, language: asha.language || undefined } : undefined });
        }}>
          <p className="text-ink-soft">
            {t('care.enrolDesc')}
          </p>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field label={t('care.motherMobile')} hint={t('care.motherMobileHint')}>
              <input className={inputClass} inputMode="tel" dir="ltr" autoComplete="off" required value={phone} onChange={(e) => setPhone(e.target.value)} placeholder="98765 43210" />
            </Field>
            {calls && (
              <Field label={t('care.contactBy')} hint={t('care.contactByHint')}>
                <select className={inputClass} value={contact} onChange={(e) => setContact(e.target.value as 'message' | 'call')}>
                  <option value="message">{t('care.contactWhatsapp')}</option>
                  <option value="call">{t('care.contactCall')}</option>
                </select>
              </Field>
            )}
            <Field label={t('care.herLanguage')}>
              <select className={inputClass} value={lang} onChange={(e) => setLang(e.target.value as Locale)}>
                {LOCALES.map((l) => <option key={l.locale} value={l.locale}>{l.native} · {l.name}</option>)}
              </select>
            </Field>
            <Field label={t('care.ashaName')}><input className={inputClass} value={asha.name} onChange={(e) => setAsha({ ...asha, name: e.target.value })} placeholder="Kamla" /></Field>
            <Field label={t('care.ashaVillage')}><input className={inputClass} value={asha.village} onChange={(e) => setAsha({ ...asha, village: e.target.value })} placeholder="Mahmudabad" /></Field>
            <Field label={t('care.ashaMobile')} hint={t('care.ashaMobileHint')}>
              <input className={inputClass} inputMode="tel" dir="ltr" autoComplete="off" value={asha.phone} onChange={(e) => setAsha({ ...asha, phone: e.target.value })} placeholder="91234 56789" />
            </Field>
            <Field label={t('care.ashaLanguage')}>
              <select className={inputClass} value={asha.language} onChange={(e) => setAsha({ ...asha, language: e.target.value as Locale | '' })}>
                <option value="">{t('care.sameAsMother')}</option>
                {LOCALES.map((l) => <option key={l.locale} value={l.locale}>{l.native} · {l.name}</option>)}
              </select>
            </Field>
          </div>
          <label className="flex items-start gap-3 rounded-2xl bg-white p-4">
            <input type="checkbox" required checked={consent} onChange={(e) => setConsent(e.target.checked)} className="mt-1 size-5" />
            <span>{t('care.consentLabel', { name })}</span>
          </label>
          {enrol.error && <ErrorNote>{describeError(enrol.error)}</ErrorNote>}
          <Button type="submit" size="lg" className="w-full" loading={enrol.isPending} disabled={!consent}>{t('care.enrol')}</Button>
        </form>
      )}
    </Dialog>
  );
}
