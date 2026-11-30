// Line-art portraits of the people the ward serves: mothers, nurses, ASHAs
// and elders, drawn in cream line on a dark ground with a lilac accent.
// Original artwork, drawn in code so it scales, themes and stays tiny.

export type Hair = 'bun' | 'braid' | 'covered' | 'short' | 'grey';
export type Outfit = 'saree' | 'kurta' | 'coat' | 'shawl';

export interface PortraitStyle {
  hair: Hair;
  outfit: Outfit;
  skin?: string;
  accent?: string;
  bindi?: boolean;
  earrings?: boolean;
  glasses?: boolean;
  cap?: boolean; // a nurse's cap
  stethoscope?: boolean;
  baby?: boolean; // a swaddled newborn in her arms
  smile?: 'soft' | 'open';
}

const LINE = '#f4ece0';
const INK = '#1d1418';
const DARK = '#151013';
const SKINS = ['#e8cfb0', '#d9b48f', '#c99c76', '#e3c3a0'];
const LILAC = '#c9a7e8';

/** A portrait in a 120 × 140 box, bottom-anchored (the shoulders meet the edge). */
export function Portrait({ s, title, className }: { s: PortraitStyle; title?: string; className?: string }) {
  const skin = s.skin ?? SKINS[0]!;
  const accent = s.accent ?? LILAC;
  const hairFill = s.hair === 'grey' ? '#cfc6c9' : '#2a1d24';
  const coat = s.outfit === 'coat';
  const body = coat ? LINE : DARK;
  return (
    <svg viewBox="0 0 120 140" className={className} role={title ? 'img' : undefined} aria-label={title} aria-hidden={title ? undefined : true}>
      {/* Hair behind the head: full volume, framed in cream so it reads on dark */}
      {s.hair !== 'covered' && (
        <path d={s.hair === 'short'
          ? 'M36 70c-6-34 54-36 48 0l-2 10H38z'
          : 'M34 72c-8-40 60-42 52 0 1 10-1 20-5 28H39c-4-8-6-18-5-28z'}
          fill={s.hair === 'grey' ? '#cfc6c9' : '#2a1d24'} stroke={LINE} strokeWidth="1.6" />
      )}
      {/* Hair behind the head */}
      {s.hair === 'braid' && <path d="M78 58c6 14 8 34 4 52" stroke={LINE} strokeWidth="9" strokeLinecap="round" fill="none" />}
      {s.hair === 'braid' && <path d="M78 58c6 14 8 34 4 52" stroke={DARK} strokeWidth="6" strokeLinecap="round" fill="none" />}
      {(s.hair === 'bun' || s.cap) && <circle cx="60" cy="33" r="11" fill={hairFill} stroke={LINE} strokeWidth="1.6" />}
      {s.hair === 'covered' && (
        <path d="M30 70C28 36 92 36 90 70l6 44H24z" fill={accent} stroke={LINE} strokeWidth="1.6" />
      )}

      {/* Shoulders and clothes */}
      <path d="M14 140c2-18 14-28 34-31h24c20 3 32 13 34 31z" fill={body} stroke={LINE} strokeWidth="1.6" />
      {s.outfit === 'saree' && (
        <>
          <path d="M40 110l58 30H78L36 113z" fill={accent} stroke={LINE} strokeWidth="1.2" />
          <path d="M48 116l40 20M44 113l44 23" stroke={DARK} strokeWidth="0.8" strokeDasharray="2 3" />
        </>
      )}
      {s.outfit === 'kurta' && <path d="M56 109v31M60 109v20" stroke={accent} strokeWidth="1.6" />}
      {s.outfit === 'shawl' && <path d="M22 132c10-14 22-20 38-20s28 6 38 20" fill="none" stroke={accent} strokeWidth="5" strokeLinecap="round" />}
      {coat && (
        <>
          <path d="M48 109l12 18 12-18" fill="none" stroke={INK} strokeWidth="1.4" />
          <path d="M60 127v13" stroke={INK} strokeWidth="1.2" />
          <path d="M44 112c-2 12 2 18 8 18" fill="none" stroke={accent} strokeWidth="2" strokeLinecap="round" />
        </>
      )}
      {s.stethoscope && <path d="M47 110c-3 14 4 22 13 22s16-8 13-22" fill="none" stroke={accent} strokeWidth="2" />}

      {/* Neck and face */}
      <path d="M52 92h16v18c-4 4-12 4-16 0z" fill={skin} stroke={INK} strokeWidth="1.2" />
      <ellipse cx="60" cy="66" rx="21" ry="25" fill={skin} stroke={INK} strokeWidth="1.4" />

      {/* Hair over the forehead */}
      {s.hair === 'covered' ? (
        <path d="M36 64c0-22 48-22 48 0-6-12-42-12-48 0z" fill={accent} stroke={LINE} strokeWidth="1.4" />
      ) : s.hair === 'short' ? (
        <path d="M38 66c-4-28 48-30 44 0-4-12-14-16-22-16s-18 4-22 16z" fill={hairFill} stroke={LINE} strokeWidth="1.4" />
      ) : (
        <path d="M38 66c-3-26 47-28 44 0-5-12-14-17-22-17S43 54 38 66z" fill={hairFill} stroke={LINE} strokeWidth="1.4" />
      )}
      {s.cap && <path d="M44 42l4-10h24l4 10z" fill={LINE} stroke={INK} strokeWidth="1.2" />}
      {s.cap && <path d="M57 35h6M60 32v6" stroke={accent} strokeWidth="1.6" />}

      {/* Features */}
      <path d="M48 62q4-3 8 0M64 62q4-3 8 0" stroke={INK} strokeWidth="1.3" fill="none" strokeLinecap="round" />
      <path d="M49 68q3.5-2.5 7 0M64 68q3.5-2.5 7 0" stroke={INK} strokeWidth="1.5" fill="none" strokeLinecap="round" />
      <path d="M60 70q-2 6 1 8" stroke={INK} strokeWidth="1.1" fill="none" strokeLinecap="round" />
      {s.smile === 'open' ? (
        <path d="M53 81q7 7 14 0z" fill="#8a3a4a" stroke={INK} strokeWidth="1.2" />
      ) : (
        <path d="M54 81q6 5 12 0" stroke={INK} strokeWidth="1.4" fill="none" strokeLinecap="round" />
      )}
      {s.bindi && <circle cx="60" cy="55.5" r="1.8" fill="#b3263a" />}
      {s.earrings && (
        <>
          <circle cx="39.5" cy="74" r="2.2" fill={accent} stroke={INK} strokeWidth="0.8" />
          <circle cx="80.5" cy="74" r="2.2" fill={accent} stroke={INK} strokeWidth="0.8" />
        </>
      )}
      {s.glasses && (
        <g fill="none" stroke={INK} strokeWidth="1.3">
          <circle cx="52" cy="68" r="6" />
          <circle cx="68" cy="68" r="6" />
          <path d="M58 68h4" />
        </g>
      )}

      {/* A newborn in her arms */}
      {s.baby && (
        <g>
          <ellipse cx="62" cy="128" rx="24" ry="11" fill={LINE} stroke={INK} strokeWidth="1.2" />
          <circle cx="47" cy="124" r="7" fill={skin} stroke={INK} strokeWidth="1.1" />
          <path d="M44 124q1.5-1.2 3 0M48 124q1.5-1.2 3 0" stroke={INK} strokeWidth="0.9" fill="none" />
          <path d="M56 122c8 2 18 2 28 0" stroke={accent} strokeWidth="1.2" fill="none" />
        </g>
      )}
    </svg>
  );
}

/** A stable look for a patient, chosen from her name. */
export function patientStyle(name: string): PortraitStyle {
  let h = 0;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  const looks: PortraitStyle[] = [
    { hair: 'bun', outfit: 'saree', bindi: true, earrings: true },
    { hair: 'covered', outfit: 'kurta', earrings: true, accent: '#9fc4e8' },
    { hair: 'braid', outfit: 'saree', bindi: true, accent: '#f2b84f' },
    { hair: 'bun', outfit: 'kurta', earrings: true, accent: '#e8a7c4' },
    { hair: 'braid', outfit: 'kurta', bindi: true },
    { hair: 'covered', outfit: 'saree', accent: '#c9a7e8' },
  ];
  return { ...looks[h % looks.length]!, skin: SKINS[(h >>> 3) % SKINS.length] };
}

/** The people of the home page strip: nurses, mothers, ASHAs and elders. */
export const COMMUNITY: { s: PortraitStyle; label: string }[] = [
  { s: { hair: 'bun', outfit: 'coat', cap: true, stethoscope: true, smile: 'open' }, label: 'Staff nurse' },
  { s: { hair: 'braid', outfit: 'saree', bindi: true, baby: true, skin: SKINS[1] }, label: 'Mother and newborn' },
  { s: { hair: 'grey', outfit: 'shawl', glasses: true, skin: SKINS[2] }, label: 'Grandmother' },
  { s: { hair: 'covered', outfit: 'kurta', accent: '#9fc4e8', smile: 'open', skin: SKINS[3] }, label: 'ASHA worker' },
  { s: { hair: 'short', outfit: 'coat', stethoscope: true, glasses: true, skin: SKINS[1] }, label: 'Doctor' },
  { s: { hair: 'bun', outfit: 'saree', bindi: true, earrings: true, accent: '#f2b84f', skin: SKINS[2] }, label: 'Mother' },
  { s: { hair: 'bun', outfit: 'coat', cap: true, earrings: true, skin: SKINS[3], smile: 'open' }, label: 'Midwife' },
  { s: { hair: 'covered', outfit: 'saree', baby: true, accent: '#e8a7c4' }, label: 'Mother and newborn' },
  { s: { hair: 'braid', outfit: 'kurta', bindi: true, smile: 'open', skin: SKINS[1] }, label: 'Young mother' },
];
