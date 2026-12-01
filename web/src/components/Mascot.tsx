// Folio, the Shelfquiz mascot: a small hardback book with reading glasses.
// lost = 404, oops = errors, nap = empty lists.
export type Mood = 'lost' | 'oops' | 'nap'

const C = {
  cover: '#7a3e2b',
  spine: '#55291c',
  pages: '#f4f1ea',
  ink: '#24150a',
  ribbon: '#409d69',
  emboss: '#e8c99b',
}

const LABEL: Record<Mood, string> = {
  lost: 'Folio the book mascot looking lost',
  oops: 'Folio the book mascot looking dizzy, with pages falling out',
  nap: 'Folio the book mascot taking a nap',
}

export default function Mascot({ mood, size = 160 }: { mood: Mood; size?: number }) {
  return (
    <svg className={`mascot mascot-${mood}`} width={size} height={size} viewBox="0 0 200 200" role="img" aria-label={LABEL[mood]}>
      {/* shadow */}
      <ellipse cx="100" cy="186" rx="46" ry="6" fill="rgba(56,33,16,0.15)" />

      {/* ribbon tail */}
      <path d="M118 148 C120 162 128 168 134 176 L128 182 L126 174 L120 180 C114 170 112 160 112 148 Z" fill={C.ribbon} />

      {/* legs and feet */}
      <g stroke={C.ink} strokeWidth="4" strokeLinecap="round">
        <line x1="86" y1="150" x2="84" y2="172" />
        <line x1="108" y1="150" x2="110" y2="172" />
      </g>
      <ellipse cx="80" cy="175" rx="9" ry="5" fill={C.ink} />
      <ellipse cx="114" cy="175" rx="9" ry="5" fill={C.ink} />

      {/* arms */}
      <g stroke={C.ink} strokeWidth="4" strokeLinecap="round" fill="none">
        {mood === 'lost' && <><path d="M62 108 Q46 116 44 130" /><path d="M140 100 Q156 86 150 62" /></>}
        {mood === 'oops' && <><path d="M62 104 Q44 92 38 76" /><path d="M140 104 Q158 92 162 76" /></>}
        {mood === 'nap' && <><path d="M62 110 Q50 124 52 138" /><path d="M140 110 Q150 124 148 138" /></>}
      </g>
      {mood === 'lost' && <><circle cx="44" cy="132" r="5" fill={C.ink} /><circle cx="149" cy="59" r="5" fill={C.ink} /></>}
      {mood === 'oops' && <><circle cx="37" cy="73" r="5" fill={C.ink} /><circle cx="163" cy="73" r="5" fill={C.ink} /></>}
      {mood === 'nap' && <><circle cx="52" cy="140" r="5" fill={C.ink} /><circle cx="148" cy="140" r="5" fill={C.ink} /></>}

      {/* book body: page edges, cover, spine */}
      <rect x="66" y="42" width="78" height="110" rx="5" fill={C.pages} stroke={C.ink} strokeWidth="2" />
      <g stroke="#cfc6b4" strokeWidth="1.5">
        <line x1="138" y1="50" x2="138" y2="144" /><line x1="141" y1="50" x2="141" y2="144" />
      </g>
      <rect x="58" y="38" width="80" height="114" rx="6" fill={C.cover} stroke={C.ink} strokeWidth="2.5" />
      <rect x="58" y="38" width="13" height="114" rx="5" fill={C.spine} />
      <line x1="64" y1="52" x2="64" y2="138" stroke={C.emboss} strokeWidth="1.5" opacity="0.6" />

      {/* glasses and eyes */}
      <line x1="97" y1="78" x2="107" y2="78" stroke={C.ink} strokeWidth="3" />
      {[85, 118].map(cx => (
        <g key={cx}>
          <circle cx={cx} cy="78" r="13" fill="#fff" stroke={C.ink} strokeWidth="3" />
          {mood === 'lost' && <circle cx={cx - 4} cy="73" r="5" fill={C.ink} />}
          {mood === 'oops' && <path d={`M${cx - 5} 73 l10 10 M${cx + 5} 73 l-10 10`} stroke={C.ink} strokeWidth="3" strokeLinecap="round" />}
          {mood === 'nap' && <path d={`M${cx - 6} 79 Q${cx} 84 ${cx + 6} 79`} stroke={C.ink} strokeWidth="3" fill="none" strokeLinecap="round" />}
        </g>
      ))}

      {/* mouth */}
      {mood === 'lost' && <ellipse cx="101" cy="104" rx="4" ry="5" fill={C.ink} />}
      {mood === 'oops' && <path d="M88 106 q4 -5 8 0 q4 5 8 0 q4 -5 8 0" stroke={C.ink} strokeWidth="3" fill="none" strokeLinecap="round" />}
      {mood === 'nap' && <path d="M94 104 Q101 108 108 104" stroke={C.ink} strokeWidth="3" fill="none" strokeLinecap="round" />}

      {/* embossed title */}
      <rect x="84" y="122" width="36" height="4" rx="2" fill={C.emboss} opacity="0.85" />
      <rect x="90" y="131" width="24" height="3" rx="1.5" fill={C.emboss} opacity="0.6" />

      {/* mood props */}
      {mood === 'lost' && (
        <text x="160" y="40" fontFamily="Merriweather, Georgia, serif" fontWeight="900" fontSize="44" fill={C.ink}>?</text>
      )}
      {mood === 'oops' && (
        <g>
          <path d="M80 30 q6 -8 12 0 q6 8 12 0 q6 -8 12 0" stroke={C.ink} strokeWidth="2.5" fill="none" strokeLinecap="round" />
          <rect x="150" y="128" width="22" height="28" rx="2" fill="#fff" stroke={C.ink} strokeWidth="2" transform="rotate(18 161 142)" />
          <rect x="28" y="140" width="20" height="26" rx="2" fill="#fff" stroke={C.ink} strokeWidth="2" transform="rotate(-24 38 153)" />
          <path d="M150 50 q-6 10 0 14 q6 -4 0 -14" fill="#7fb3d5" />
        </g>
      )}
      {mood === 'nap' && (
        <g fontFamily="Merriweather, Georgia, serif" fontWeight="900" fill={C.ink}>
          <text x="146" y="44" fontSize="18">z</text>
          <text x="160" y="28" fontSize="26">z</text>
        </g>
      )}
    </svg>
  )
}
