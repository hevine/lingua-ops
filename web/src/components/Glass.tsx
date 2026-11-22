import React, { useRef } from 'react'

/** Pointer-following specular highlight, the signature liquid-glass cue. */
export function useGlare<T extends HTMLElement>() {
  const ref = useRef<T | null>(null)
  const onPointerMove = (e: React.PointerEvent<T>) => {
    const el = ref.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    el.style.setProperty('--mx', `${e.clientX - rect.left}px`)
    el.style.setProperty('--my', `${e.clientY - rect.top}px`)
  }
  return { ref, onPointerMove }
}

interface PanelProps extends React.HTMLAttributes<HTMLDivElement> {
  glare?: boolean
  lift?: boolean
  tight?: boolean
}

export function Panel({ glare = true, lift = false, tight = false, className = '', children, ...rest }: PanelProps) {
  const { ref, onPointerMove } = useGlare<HTMLDivElement>()
  return (
    <div
      ref={ref}
      onPointerMove={glare ? onPointerMove : undefined}
      className={`glass ${glare ? 'glare' : ''} ${lift ? 'hover-lift' : ''} panel ${tight ? 'tight' : ''} ${className}`}
      {...rest}
    >
      {children}
    </div>
  )
}

export function SectionHead({ title, sub, right }: { title: string; sub?: string; right?: React.ReactNode }) {
  return (
    <div className="section-head">
      <h2>{title}</h2>
      {sub && <span className="sub">{sub}</span>}
      <div className="spacer" />
      {right}
    </div>
  )
}
