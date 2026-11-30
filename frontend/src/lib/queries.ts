import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { get, post, request } from './api';
import type {
  ASHA,
  Alert, Capabilities, CommunityTask, Encounter, EncounterReport, FollowUp, FollowUpList, Insight, InterpretResult,
  LanguageSupport, Locale, Notification, Proposal, Reminder, WardView,
} from './types';

// The ward changes under the nurse's hands; poll often but cheaply.
const LIVE = 4_000;

export const keys = {
  ward: ['ward'] as const,
  notifications: ['notifications'] as const,
  report: (id: string) => ['report', id] as const,
  followups: ['followups'] as const,
  capabilities: ['capabilities'] as const,
  providers: ['providers'] as const,
  languages: ['languages'] as const,
  config: ['config'] as const,
  handover: ['handover'] as const,
  referral: (id: string) => ['referral', id] as const,
  insights: ['insights'] as const,
};

export const useWard = () => useQuery({ queryKey: keys.ward, queryFn: ({ signal }) => get<WardView>('/ward', signal), refetchInterval: LIVE });

export const useNotifications = () =>
  useQuery({
    queryKey: keys.notifications,
    queryFn: ({ signal }) => get<{ alerts: Notification[]; reminders?: unknown[] }>('/notifications', signal),
    refetchInterval: LIVE,
  });

export const useReport = (encounterId: string | undefined) =>
  useQuery({
    queryKey: keys.report(encounterId ?? ''),
    queryFn: ({ signal }) => get<EncounterReport>(`/encounters/${encounterId}/report`, signal),
    enabled: !!encounterId,
    refetchInterval: LIVE,
  });

export const useFollowUps = () =>
  useQuery({ queryKey: keys.followups, queryFn: ({ signal }) => get<FollowUpList>('/followups', signal), refetchInterval: LIVE });

export const useCapabilities = () =>
  useQuery({ queryKey: keys.capabilities, queryFn: ({ signal }) => get<Capabilities>('/capabilities', signal), retry: false });

/** Which dictation and assistant engines the ward has (never the keys). */
export const useSettings = () =>
  useQuery({ queryKey: ['settings'], queryFn: ({ signal }) => get<{ wisprConfigured: boolean; localRecogniser: boolean; llmConfigured: boolean; llmModel?: string }>('/settings', signal) });

export const useProviders = () =>
  useQuery({
    queryKey: keys.providers,
    queryFn: ({ signal }) => get<{ status: { available: boolean; provider: string; languages: string[]; providers?: { name: string; capability: 'stt' | 'tts'; breaker: string }[] }; reachable: Record<string, boolean> }>('/voice/providers', signal),
    refetchInterval: 30_000,
  });

export const useLanguages = () => useQuery({ queryKey: keys.languages, queryFn: ({ signal }) => get<LanguageSupport[]>('/languages', signal) });

export const useConfig = () => useQuery({ queryKey: keys.config, queryFn: ({ signal }) => get<Record<string, unknown>>('/config', signal) });

export const useInsights = () =>
  useQuery({ queryKey: keys.insights, queryFn: ({ signal }) => get<{ asOf: string; insights: Insight[] }>('/insights', signal), refetchInterval: LIVE });

export const useHandover = () =>
  useQuery({
    queryKey: keys.handover,
    queryFn: ({ signal }) =>
      get<{ asOf: string; beds: { bed: number; encounter?: Encounter; summary?: string; reminders?: Reminder[]; alerts?: Alert[] }[] }>('/handover', signal),
  });

export const useReferral = (encounterId: string | undefined) =>
  useQuery({
    queryKey: keys.referral(encounterId ?? ''),
    queryFn: ({ signal }) => get<{ title: string; summary: string[]; family: Record<string, string>; familyLocale: string }>(`/encounters/${encounterId}/referral`, signal),
    enabled: !!encounterId,
  });

/** Refresh everything a ward change can affect. */
function useRefresh() {
  const qc = useQueryClient();
  return () => {
    for (const k of [keys.ward, keys.notifications, keys.followups, keys.insights, keys.handover]) void qc.invalidateQueries({ queryKey: k });
    void qc.invalidateQueries({ queryKey: ['report'] });
  };
}

export function useInterpret() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (input: { transcript: string; language: Locale | 'auto'; fallbackLanguage?: Locale; sessionId: string; proposalId?: string; proposalVersion?: number; kind?: string; provider?: string }) =>
      post<InterpretResult>('/voice/interpret', input),
    onSuccess: refresh,
  });
}

/** Saves what the nurse said about a mother as a note on her chart. */
export function useAddNote() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ encounterId, ...body }: { encounterId: string; text: string; language: string; kind: 'progress'; source: 'typed' | 'dictated' }) =>
      post<{ note: unknown }>(`/encounters/${encounterId}/notes`, body),
    onSuccess: refresh,
  });
}

export function useProposalAction() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ action, proposal, verifiedExceptions }: { action: 'arm' | 'confirm' | 'cancel'; proposal: Proposal; verifiedExceptions?: boolean }) =>
      post<{ proposal: Proposal }>(`/proposals/${proposal.id}/${action}`, {
        sessionId: proposal.sessionId,
        version: proposal.version,
        ...(action === 'confirm' ? { verifiedExceptions: !!verifiedExceptions } : {}),
      }),
    onSuccess: refresh,
  });
}

export function useAlertEvent() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ alert, type, note, minutes, recipient }: { alert: Alert; type: string; note?: string; minutes?: number; recipient?: string }) =>
      post<{ alert: Alert }>(`/alerts/${alert.id}/events`, { type, expectedVersion: alert.version, note: note ?? null, minutes, recipient: recipient ?? null }),
    onSuccess: refresh,
  });
}

export function useClock() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (action: { advance: number } | { mode: 'paused' | 'running' } | { reset: true }) => {
      if ('advance' in action) return post('/demo/advance', { minutes: action.advance });
      if ('mode' in action) return post('/demo/clock', { mode: action.mode });
      return post('/demo/reset', { confirm: 'RESET' });
    },
    onSuccess: refresh,
  });
}

export function useLinkABHA() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ encounterId, number, address }: { encounterId: string; number?: string; address?: string }) =>
      post<{ encounter: Encounter }>(`/encounters/${encounterId}/abha`, { number: number || undefined, address: address || undefined }),
    onSuccess: refresh,
  });
}

export function useEnrollFollowUp() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ encounterId, ...body }: { encounterId: string; phone: string; language?: Locale; consent: boolean; asha?: ASHA; contact?: 'message' | 'call' }) =>
      post<{ followUp: FollowUp }>(`/encounters/${encounterId}/followup`, body),
    onSuccess: refresh,
  });
}

export function useFollowUpReply() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ followUpId, ...body }: { followUpId: string; buttonId?: string; text?: string }) =>
      post<{ followUp: FollowUp }>(`/followups/${followUpId}/replies`, body),
    onSuccess: refresh,
  });
}

/** The mother's language on a follow-up, as pressing 9 on a call sets it. */
/** A follow-up conversation in the nurse's language (message id -> text). */
export const useFollowUpTranslation = (followUpId: string, language: string, enabled: boolean, revision: number) =>
  useQuery({
    queryKey: ['followup-translation', followUpId, language, revision],
    queryFn: ({ signal }) =>
      get<{ messages: Record<string, string> }>(`/followups/${followUpId}/translation?language=${encodeURIComponent(language)}`, signal),
    enabled,
  });

export function useFollowUpLanguage() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ followUpId, language }: { followUpId: string; language: Locale }) =>
      request(`/followups/${followUpId}/language`, { method: 'PUT', body: { language } }),
    onSuccess: refresh,
  });
}

export function useStopFollowUp() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ followUpId, reason }: { followUpId: string; reason: string }) => post(`/followups/${followUpId}/stop`, { reason }),
    onSuccess: refresh,
  });
}

export function useTaskEvent() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ task, type, note }: { task: CommunityTask; type: 'acknowledge' | 'visited' | 'referred' | 'close'; note?: string }) =>
      post<{ task: CommunityTask }>(`/community-tasks/${task.id}/events`, { type, expectedVersion: task.version, note }),
    onSuccess: refresh,
  });
}

/** Download the encounter's FHIR R4 bundle as a file. */
/** Downloads the FHIR record; `abdm` profiles it as an ABDM discharge summary (NRCeS). */
export async function downloadFHIR(encounterId: string, name: string, profile?: 'abdm'): Promise<void> {
  const blob = await request<Blob>(`/encounters/${encounterId}/fhir${profile ? `?profile=${profile}` : ''}`, { accept: 'blob' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `${profile ? 'discharge-summary' : 'labour-record'}-${name.toLowerCase().replace(/\W+/g, '-')}.fhir.json`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
