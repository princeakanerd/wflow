// Types mirror the Go API (backend/docs/openapi.json, contract 2.7.0).

export type Locale =
  | 'as-IN' | 'bn-IN' | 'en-IN' | 'gu-IN' | 'hi-IN' | 'kn-IN' | 'ml-IN'
  | 'mr-IN' | 'ne-IN' | 'or-IN' | 'pa-IN' | 'sd-IN' | 'ta-IN' | 'te-IN' | 'ur-IN';

export type Messages = Partial<Record<Locale, string>>;

export type Stage = 'admission' | 'first' | 'second' | 'birth' | 'transferred' | 'closed' | 'entered_in_error';

export interface BloodPressure {
  systolic: number;
  diastolic: number;
}

export type ReadingValue = number | string | BloodPressure;

export interface Birth {
  mode: string | null;
  cry: 'cried' | 'did_not_cry' | 'unknown';
  sex: 'male' | 'female' | 'unknown';
}

export interface StageEvent {
  stage: Stage;
  effectiveAt: string;
  recordedAt: string;
  actorId: string;
  pushing: boolean;
  reason: string | null;
  destination: string | null;
  birth: Birth | null;
}

export interface ABHALink {
  number?: string;
  address?: string;
  verified: boolean;
  method: string;
  linkedAt: string;
  linkedBy: string;
}

export interface Encounter {
  id: string;
  name: string;
  age: number | null;
  parity: number | null;
  stage: Stage;
  stageStartedAt: string;
  pushingStartedAt?: string;
  admittedAt: string;
  revision: number;
  registrationId: string | null;
  riskNotes: string | null;
  stageHistory: StageEvent[];
  language?: Locale;
  abha?: ABHALink;
}

export interface Observation {
  id: string;
  rootId: string;
  revision: number;
  encounterId: string;
  bed: number;
  field: string;
  value: ReadingValue;
  unit: string | null;
  observedAt: string;
  recordedAt: string;
  status: 'active' | 'superseded' | 'voided' | string;
  source: { kind: string; transcript?: string; language?: string };
  requiresRepeat: boolean;
}

export interface AlertEvent {
  type: string;
  note: string | null;
  actorId: string;
  recordedAt: string;
  recipient?: string;
  channel?: string;
  result?: string;
}

export interface Finding {
  code: string;
  field: string;
  observationId: string;
  value: ReadingValue;
  observedAt: string;
  firstAt?: string;
  thresholdMinutes?: number;
}

export type AlertStatus = 'open' | 'acknowledged' | 'action_documented' | 'reassessment_pending' | 'resolved' | 'invalidated';

export interface Alert {
  id: string;
  encounterId: string;
  bedAtDetection: number | null;
  code: string;
  source: Finding;
  status: AlertStatus;
  current: boolean;
  detectedAt: string;
  version: number;
  actions: AlertEvent[];
  deliveries: AlertEvent[];
  mutedUntil?: string;
}

export interface Reminder {
  field: string;
  intervalMinutes: number;
  status: 'upcoming' | 'due' | 'overdue' | 'initial_required' | 'deferred';
  dueAt: string;
  lastObservedAt: string | null;
  ageMinutes: number | null;
  overdueMinutes: number;
}

export interface Progress {
  value: number;
  firstAt: string;
  latestAt: string;
  elapsedMinutes: number;
  reassessmentDue: boolean;
  conflicting: boolean;
}

export interface Insight {
  code: 'CERVIX_WATCH' | 'SECOND_STAGE_WATCH' | 'REFERRAL_READY';
  level: 'watch' | 'ready';
  encounterId: string;
  bed: number;
  elapsedMinutes?: number;
  thresholdMinutes?: number;
  remainingMinutes?: number;
  thresholdAt?: string;
  basis?: string;
  source?: string;
  alertIds?: string[];
  messages: Messages;
}

export interface BedView {
  bed: number;
  assignmentId?: string;
  encounter: Encounter | null;
  latest?: Record<string, Observation>;
  conflictingFields?: string[];
  progress?: Progress | null;
  reminders?: Reminder[];
  alerts?: Alert[];
  insights?: Insight[];
  pendingCount?: number;
}

export interface WardView {
  name: string;
  timezone: string;
  asOf: string;
  simulated: boolean;
  revision: number;
  profileId: string;
  beds: BedView[];
}

export interface Reading {
  field: string;
  value: ReadingValue;
  unit: string | null;
  requiresRepeat: boolean;
}

export interface ProposalEntry {
  encounterId: string;
  bed: number;
  name: string;
  readings?: Reading[];
  transition?: { stage: Stage };
  requiresRepeat: boolean;
}

export interface Proposal {
  id: string;
  version: number;
  kind: string;
  status: 'pending' | 'confirmed' | 'cancelled' | 'expired';
  sessionId: string;
  entries: ProposalEntry[];
  armed: boolean;
  expiresAtMs: number;
  ambiguities?: { bed: number; field?: string; code: string; alternatives?: number[]; heard?: string }[];
  source?: { kind: string; provider?: string; language?: string };
}

export interface ReadbackLine {
  bed: number;
  text: string;
}

export type InterpretResult =
  | { intent: 'record' | 'stage' | 'amend' | 'void' | 'action'; language: Locale; proposal: Proposal; readback: Partial<Record<Locale, ReadbackLine[]>>; warnings: unknown[] }
  | { intent: 'confirm'; proposal: Proposal; observations: Observation[]; changedAlerts: string[] }
  | { intent: 'cancel'; proposal: Proposal }
  | { intent: 'clarify'; code: string; options?: unknown }
  | { intent?: string; answer: Messages }
  | { intent: string; [key: string]: unknown };

export interface Notification {
  alertId: string;
  alertVersion: number;
  bed: number;
  code: string;
  dueAt: string;
  message: string;
  messageHindi: string;
  messages: Messages;
}

export interface Capabilities {
  actor: { id: string; initials: string; role: 'nurse' | 'reviewer' | 'observer' };
  version: string;
  clock: string;
  interpretation: Locale[];
  synthetic: boolean;
  /** Public demo link: no sign-in, one shared synthetic ward. */
  openDemo?: boolean;
  voice: { available: boolean; provider: string; languages: string[] };
}

export interface EncounterReport {
  encounter: Encounter;
  asOf: string;
  timezone: string;
  observations: Observation[];
  revisions: Observation[];
  alerts: Alert[];
  notes?: ChartNote[];
}

/** Free text about a mother, in the nurse's own words; never chart values. */
export interface ChartNote {
  id: string;
  text: string;
  language: string;
  source: 'typed' | 'dictated';
  createdAt: string;
}

export interface ReplyButton {
  id: string;
  title: string;
}

export interface FollowUpMessage {
  id: string;
  checkInId?: string;
  direction: 'out' | 'in';
  /** "asha" for a message to the mother's ASHA; absent for the mother. */
  recipient?: 'asha';
  taskId?: string;
  kind: string;
  question?: string;
  text: string;
  language: Locale;
  buttons?: ReplyButton[];
  template?: boolean;
  status: string;
  at: string;
}

export interface CheckIn {
  id: string;
  label: '24h' | '48h' | 'day7' | 'week6';
  dueAt: string;
  status: 'scheduled' | 'in_progress' | 'completed' | 'no_response' | 'cancelled';
  current: number;
  answers: { question: string; answer: 'yes' | 'no' | 'unclear'; at: string }[];
  dangerSigns: string[];
  outcome?: 'safe' | 'danger' | 'unclear' | 'unreachable';
}

export interface ASHA {
  name: string;
  phone?: string;
  village?: string;
  /** The ASHA's language for messages; the mother's when absent. */
  language?: Locale;
}

export interface FollowUp {
  id: string;
  encounterId: string;
  motherName: string;
  phone: string;
  language: Locale;
  channel: string;
  facility: string;
  emergencyNumber: string;
  asha?: ASHA;
  dischargedAt: string;
  status: 'active' | 'completed' | 'stopped';
  stopReason?: string;
  checkIns: CheckIn[];
  messages: FollowUpMessage[];
}

export interface CommunityTask {
  id: string;
  followUpId: string;
  checkInId: string;
  encounterId: string;
  motherName: string;
  phone: string;
  asha?: ASHA;
  kind: 'danger_sign' | 'unreachable' | 'unclear';
  priority: 'urgent' | 'routine';
  dangerSigns: string[];
  status: 'open' | 'acknowledged' | 'visited' | 'referred' | 'closed';
  /** State of the message that told the ASHA; absent when she has no phone on record. */
  notification?: string;
  createdAt: string;
  version: number;
  events: { type: string; note?: string; actorId: string; at: string }[];
}

export interface FollowUpList {
  asOf: string;
  channel: string;
  /** Voice calls can be chosen at enrolment. */
  calls?: boolean;
  followUps: FollowUp[];
  tasks: CommunityTask[];
  questions: string[];
}

export interface LanguageSupport {
  locale: Locale;
  name: string;
  native: string;
  script: string;
  /** Commands are interpreted (typed, and spoken with verification). */
  interpretation: boolean;
  /** Spoken commands passed the recorded-speech release gate. */
  spokenValidated: boolean;
  /** Commands the grammar is tested on: record, bp, contractions, due, query, confirm, cancel. */
  examples?: Record<string, string>;
  catalogueReviewed: boolean;
}
