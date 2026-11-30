import type { BloodPressure, Locale, Messages, ReadingValue, Stage } from './types';

export const WARD_TZ = 'Asia/Kolkata';

const clockFmt = new Intl.DateTimeFormat('en-IN', { hour: '2-digit', minute: '2-digit', hour12: false, timeZone: WARD_TZ });
let dayFmt = new Intl.DateTimeFormat('en-IN', { day: 'numeric', month: 'short', timeZone: WARD_TZ });

/** Dates follow the nurse's language ("27 नव॰"), with Western digits like the clock. */
export function setDateLocale(locale: string): void {
  try {
    dayFmt = new Intl.DateTimeFormat(`${locale}-u-nu-latn`, { day: 'numeric', month: 'short', timeZone: WARD_TZ });
  } catch {
    dayFmt = new Intl.DateTimeFormat('en-IN', { day: 'numeric', month: 'short', timeZone: WARD_TZ });
  }
}

/** 24-hour ward clock time, e.g. "10:40". */
export function clock(iso: string | undefined | null): string {
  if (!iso) return '—';
  return clockFmt.format(new Date(iso));
}

export function day(iso: string): string {
  return dayFmt.format(new Date(iso));
}

/** "5 h 10 min", "45 min", "2 h". */
export function duration(minutes: number): string {
  const m = Math.max(0, Math.round(minutes));
  const h = Math.floor(m / 60);
  const rest = m % 60;
  if (h === 0) return `${rest} min`;
  if (rest === 0) return `${h} h`;
  return `${h} h ${rest} min`;
}

/** Minutes between two instants (b - a). */
export function minutesBetween(a: string, b: string): number {
  return (new Date(b).getTime() - new Date(a).getTime()) / 60_000;
}

export function ago(iso: string | null | undefined, now: string): string {
  if (!iso) return 'never';
  const m = minutesBetween(iso, now);
  if (m < 1) return 'just now';
  return `${duration(m)} ago`;
}

export const FIELD_LABEL: Record<string, string> = {
  fhr: 'Fetal heart rate',
  pulse: 'Maternal pulse',
  bp: 'Blood pressure',
  temperature: 'Temperature',
  dilation: 'Cervix',
  contractions: 'Contractions',
  duration: 'Contraction length',
  liquor: 'Liquor',
  blood_loss: 'Blood loss',
  uterine_tone: 'Uterine tone',
  apgar1: 'APGAR 1 min',
  apgar5: 'APGAR 5 min',
  birth_weight: 'Birth weight',
  breastfeeding: 'Breastfeeding',
  skin_to_skin: 'Skin-to-skin',
  oxytocin: 'Oxytocin',
  assessment: 'Assessment',
  plan: 'Plan',
};

export const FIELD_SHORT: Record<string, string> = {
  fhr: 'FHR', pulse: 'Pulse', bp: 'BP', temperature: 'Temp', dilation: 'Cervix', contractions: 'Contr.',
  duration: 'Length', liquor: 'Liquor', blood_loss: 'Blood loss', uterine_tone: 'Uterus',
};

const UNITS: Record<string, string> = {
  fhr: 'bpm', pulse: 'bpm', bp: 'mmHg', temperature: '°C', dilation: 'cm', contractions: '/10 min',
  duration: 's', blood_loss: 'ml', birth_weight: 'g', oxytocin: 'IU',
};

const LIQUOR: Record<string, string> = {
  intact: 'Membranes intact', clear: 'Clear', green_ungraded: 'Green (ungraded)', meconium_1: 'Meconium +',
  meconium_2: 'Meconium ++', meconium_3: 'Meconium +++', blood: 'Blood-stained', unknown: 'Unknown', not_assessed: 'Not assessed',
};

export function isBP(v: ReadingValue): v is BloodPressure {
  return typeof v === 'object' && v !== null && 'systolic' in v;
}

/** Display a charted value with its unit: "140 bpm", "150/95 mmHg". */
export function value(field: string, v: ReadingValue): string {
  if (isBP(v)) return `${v.systolic}/${v.diastolic} mmHg`;
  if (field === 'liquor' && typeof v === 'string') return LIQUOR[v] ?? v;
  const unit = UNITS[field];
  return unit ? `${v} ${unit}` : String(v);
}

export const STAGE_LABEL: Record<Stage, string> = {
  admission: 'Admitted',
  first: 'Active first stage',
  second: 'Second stage',
  birth: 'Postpartum',
  transferred: 'Transferred',
  closed: 'Closed',
  entered_in_error: 'Entered in error',
};

export const ALERT_LABEL: Record<string, string> = {
  FHR_LOW: 'Low fetal heart rate',
  FHR_HIGH: 'High fetal heart rate',
  PULSE_LOW: 'Low maternal pulse',
  PULSE_HIGH: 'High maternal pulse',
  BP_SYSTOLIC_LOW: 'Low blood pressure',
  BP_SYSTOLIC_HIGH: 'High systolic pressure',
  BP_DIASTOLIC_HIGH: 'High diastolic pressure',
  TEMPERATURE_LOW: 'Low temperature',
  TEMPERATURE_HIGH: 'Fever',
  CONTRACTIONS_LOW: 'Too few contractions',
  CONTRACTIONS_HIGH: 'Too many contractions',
  DURATION_LOW: 'Short contractions',
  DURATION_HIGH: 'Long contractions',
  LIQUOR_BLOOD: 'Blood in liquor',
  LIQUOR_MECONIUM_3: 'Thick meconium',
  DILATION_LAG: 'Cervical progress review',
  SECOND_STAGE_LONG: 'Second stage review',
  PPH_TRIGGER: 'PPH trigger: start first-response bundle',
  UTERUS_SOFT: 'Soft uterus: massage and review',
};

export const DANGER_SIGN: Record<string, string> = {
  bleeding: 'Heavy bleeding',
  mother: 'Fever, headache, blurred vision, fits or breathlessness',
  feeding: 'Baby not feeding well',
  baby: 'Baby fever, cold, fast breathing or fits',
};

export const CHECKIN_LABEL: Record<string, string> = { '24h': '24 hours', '48h': '48 hours', day7: 'Day 7', week6: 'Week 6' };

/**
 * The fifteen languages, with first-language (mother tongue) speakers from
 * Census of India 2011 (C-16 language abstract). Together the fourteen Indian
 * languages are the mother tongue of 113.52 crore people, 93.8% of the 2011
 * population. Nepali and Sindhi were added because Wispr Flow lists them.
 */
export const LOCALES: { locale: Locale; name: string; native: string; speakers: number }[] = [
  { locale: 'hi-IN', name: 'Hindi', native: 'हिन्दी', speakers: 528_347_193 },
  { locale: 'en-IN', name: 'English', native: 'English', speakers: 259_678 },
  { locale: 'bn-IN', name: 'Bengali', native: 'বাংলা', speakers: 97_237_669 },
  { locale: 'mr-IN', name: 'Marathi', native: 'मराठी', speakers: 83_026_680 },
  { locale: 'te-IN', name: 'Telugu', native: 'తెలుగు', speakers: 81_127_740 },
  { locale: 'ta-IN', name: 'Tamil', native: 'தமிழ்', speakers: 69_026_881 },
  { locale: 'gu-IN', name: 'Gujarati', native: 'ગુજરાતી', speakers: 55_492_554 },
  { locale: 'ur-IN', name: 'Urdu', native: 'اردو', speakers: 50_772_631 },
  { locale: 'kn-IN', name: 'Kannada', native: 'ಕನ್ನಡ', speakers: 43_706_512 },
  { locale: 'or-IN', name: 'Odia', native: 'ଓଡ଼ିଆ', speakers: 37_521_324 },
  { locale: 'ml-IN', name: 'Malayalam', native: 'മലയാളം', speakers: 34_838_819 },
  { locale: 'pa-IN', name: 'Punjabi', native: 'ਪੰਜਾਬੀ', speakers: 33_124_726 },
  { locale: 'as-IN', name: 'Assamese', native: 'অসমীয়া', speakers: 15_311_351 },
  { locale: 'ne-IN', name: 'Nepali', native: 'नेपाली', speakers: 2_926_168 },
  { locale: 'sd-IN', name: 'Sindhi', native: 'سنڌي', speakers: 2_772_264 },
];

/** Indian numbering: 52.83 crore, 25.97 lakh. */
export function indianCount(n: number): string {
  if (n >= 1e7) return `${(n / 1e7).toFixed(2)} crore`;
  if (n >= 1e5) return `${(n / 1e5).toFixed(2)} lakh`;
  return n.toLocaleString('en-IN');
}

/** Pick a message in the preferred locale, falling back to English. */
export function pick(messages: Messages | undefined, locale: Locale): string {
  if (!messages) return '';
  return messages[locale] ?? messages['en-IN'] ?? Object.values(messages)[0] ?? '';
}

export function isRTL(locale: Locale): boolean {
  return locale === 'ur-IN' || locale === 'sd-IN';
}

/** Mask a phone number for display: ••••••3210. */
export function maskPhone(phone: string): string {
  return phone.length > 4 ? `••••••${phone.slice(-4)}` : phone;
}

const NAME_DEVA: Record<string, string> = {
  sunita: 'सुनीता', rukhsana: 'रुखसाना', meena: 'मीना', pooja: 'पूजा', puja: 'पूजा',
  kamla: 'कमला', asha: 'आशा', rani: 'रानी', priya: 'प्रिया', kavita: 'कविता',
  anjali: 'अंजली', neha: 'नेहा', fatima: 'फातिमा', radha: 'राधा', sita: 'सीता',
  geeta: 'गीता', gita: 'गीता', rekha: 'रेखा', deepika: 'दीपिका', lakshmi: 'लक्ष्मी',
  laxmi: 'लक्ष्मी', aarti: 'आरती', zoya: 'जोया', kiran: 'किरन', anita: 'अनीता',
  savita: 'सविता', sarita: 'सरिता', mamta: 'ममता', seema: 'सीमा', reena: 'रीना',
  heena: 'हीना', shabnam: 'शबनम', ayesha: 'आयशा', salma: 'सलमा', farida: 'फरीदा',
  devi: 'देवी', kumari: 'कुमारी', kaur: 'कौर', begum: 'बेगम', khan: 'खान',
};

const NAME_URDU: Record<string, string> = {
  sunita: 'سُنیتا', rukhsana: 'رُخسانہ', meena: 'مینا', pooja: 'پُوجا', puja: 'پُوجا',
  kamla: 'کملا', asha: 'آشا', rani: 'رانی', priya: 'پریا', kavita: 'کویتا',
  anjali: 'انجلی', neha: 'نیہا', fatima: 'فاطمہ', radha: 'رادھا', sita: 'سیتا',
  geeta: 'گیتا', gita: 'گیتا', rekha: 'ریکھا', deepika: 'دیپیکا', lakshmi: 'لکشمی',
  anita: 'انیتا', savita: 'سویتا', sarita: 'سریتا', mamta: 'ممتا', seema: 'سیما',
  shabnam: 'شبنم', ayesha: 'عائشہ', salma: 'سلمیٰ', farida: 'فریدہ', zoya: 'زویا',
  devi: 'دیوی', begum: 'بیگم', khan: 'خان',
};

const SCRIPT_OFFSET: Partial<Record<string, number>> = {
  bn: 0x0980 - 0x0900, as: 0x0980 - 0x0900, pa: 0x0A00 - 0x0900, gu: 0x0A80 - 0x0900,
  or: 0x0B00 - 0x0900, ta: 0x0B80 - 0x0900, te: 0x0C00 - 0x0900, kn: 0x0C80 - 0x0900, ml: 0x0D00 - 0x0900,
};

function devaToBrahmic(deva: string, code: string): string {
  const offset = SCRIPT_OFFSET[code];
  if (!offset) return deva;
  let out = '';
  for (const ch of deva) {
    let cp = ch.codePointAt(0)!;
    if (cp < 0x0900 || cp > 0x097F) {
      out += ch;
      continue;
    }
    if (ch === '़') continue;
    if (code === 'ta') {
      const taFold: Record<string, string> = {
        ख: 'क', ग: 'क', घ: 'क', छ: 'च', झ: 'च', ठ: 'ट', ड: 'ट', ढ: 'ट',
        थ: 'त', द: 'त', ध: 'त', फ: 'प', ब: 'प', भ: 'प', श: 'स',
      };
      if (ch === 'ं') { out += 'ம்'; continue; }
      if (taFold[ch]) cp = taFold[ch]!.codePointAt(0)!;
    } else if (code === 'bn' && ch === 'व') {
      out += 'ব';
      continue;
    } else if (code === 'as') {
      if (ch === 'व') { out += 'ৱ'; continue; }
      if (ch === 'र') { out += 'ৰ'; continue; }
    } else if (code === 'pa' && ch === 'ष') {
      cp = 'श'.codePointAt(0)!;
    }
    out += String.fromCodePoint(cp + offset);
  }
  return out;
}

/** Display a Latin patient name in the selected Indian language's script. */
export function localizeName(name: string, locale: Locale): string {
  const code = locale.split('-')[0] ?? 'en';
  if (code === 'en' || !/[A-Za-z]/.test(name)) return name;
  return name.replace(/[A-Za-z]+/g, (word) => {
    const low = word.toLowerCase();
    if (code === 'ur' || code === 'sd') return NAME_URDU[low] ?? word;
    const deva = NAME_DEVA[low];
    if (!deva) return word;
    return code === 'hi' || code === 'mr' || code === 'ne' ? deva : devaToBrahmic(deva, code);
  });
}
