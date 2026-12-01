import { useMemo } from 'react'

// Muted cloth and leather tones for book spines.
const SPINES = ['#7a3e2b', '#2f5d50', '#3d4f7c', '#8a6a2f', '#5b3a6e', '#2e5f73', '#7c4a4a', '#4f6b35', '#b08a4a', '#d8cbb0', '#9c4f3a', '#36454f', '#6b2f2f', '#c2a878']
const W = 1600, H = 1000, SHELF = 250, PLANK = 18

// Deterministic so the shelves look the same on every visit.
function rng(seed: number) {
  return () => ((seed = (seed * 1664525 + 1013904223) >>> 0) / 2 ** 32)
}

type Book = { x: number; y: number; w: number; h: number; fill: string; band: boolean; tilt: number }

function makeBooks(): Book[] {
  const r = rng(7)
  const books: Book[] = []
  for (let base = SHELF; base <= H + SHELF; base += SHELF) {
    let x = -10
    while (x < W) {
      if (r() < 0.06) { x += 30 + r() * 60; continue } // a gap on the shelf
      const w = 16 + r() * 30
      const h = 140 + r() * 75
      const tilt = r() < 0.05 ? (r() < 0.5 ? -8 : 8) : 0
      books.push({ x, y: base - PLANK - h, w, h, fill: SPINES[Math.floor(r() * SPINES.length)], band: r() < 0.6, tilt })
      x += w + 1 + (tilt ? 12 : 0)
    }
  }
  return books
}

export default function ShelfBackdrop() {
  const books = useMemo(makeBooks, [])
  return (
    <div className="shelf-bg" aria-hidden="true">
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMidYMid slice">
        <rect width={W} height={H} fill="#3a2a1c" />
        {books.map((b, i) => (
          <g key={i} transform={b.tilt ? `rotate(${b.tilt} ${b.x + b.w / 2} ${b.y + b.h})` : undefined}>
            <rect x={b.x} y={b.y} width={b.w} height={b.h} rx={2} fill={b.fill} />
            {b.band && <rect x={b.x} y={b.y + b.h * 0.18} width={b.w} height={5} fill="rgba(255,240,200,0.35)" />}
            {b.band && <rect x={b.x} y={b.y + b.h * 0.78} width={b.w} height={3} fill="rgba(255,240,200,0.25)" />}
          </g>
        ))}
        {Array.from({ length: Math.ceil(H / SHELF) + 1 }, (_, i) => (
          <rect key={i} x={0} y={(i + 1) * SHELF - PLANK} width={W} height={PLANK} fill="#5c3f27" />
        ))}
      </svg>
    </div>
  )
}
