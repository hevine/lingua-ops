import React, { useEffect } from 'react'
import { Icon } from './Icons'
import { useLive } from '../hooks/useLive'

export function Drawer({
  open, onClose, title, subtitle, actions, children,
}: {
  open: boolean
  onClose: () => void
  title: React.ReactNode
  subtitle?: React.ReactNode
  actions?: React.ReactNode
  children: React.ReactNode
}) {
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose() }
    window.addEventListener('keydown', onKey)
    document.body.style.overflow = 'hidden'
    return () => {
      window.removeEventListener('keydown', onKey)
      document.body.style.overflow = ''
    }
  }, [open, onClose])

  if (!open) return null
  return (
    <>
      <div className="scrim" onClick={onClose} />
      <aside className="drawer glass" role="dialog" aria-modal>
        <div className="drawer-head">
          <div className="col" style={{ minWidth: 0, gap: 4 }}>
            <div className="row" style={{ gap: 8 }}>{title}</div>
            {subtitle && <div className="tiny muted truncate">{subtitle}</div>}
          </div>
          <div className="spacer" />
          {actions}
          <button className="btn icon ghost" onClick={onClose} aria-label="关闭">
            <Icon name="close" size={15} />
          </button>
        </div>
        <div className="drawer-body">{children}</div>
      </aside>
    </>
  )
}

export function Modal({
  open, onClose, title, children, footer,
}: {
  open: boolean
  onClose: () => void
  title: string
  children: React.ReactNode
  footer?: React.ReactNode
}) {
  if (!open) return null
  return (
    <>
      <div className="scrim" onClick={onClose} />
      <div className="modal glass" role="dialog" aria-modal>
        <div className="row" style={{ marginBottom: 16 }}>
          <h3 style={{ fontSize: 17 }}>{title}</h3>
          <div className="spacer" />
          <button className="btn icon ghost" onClick={onClose} aria-label="关闭">
            <Icon name="close" size={15} />
          </button>
        </div>
        {children}
        {footer && <div className="row" style={{ marginTop: 20, justifyContent: 'flex-end', gap: 8 }}>{footer}</div>}
      </div>
    </>
  )
}

export function Toasts() {
  const { toasts } = useLive()
  if (toasts.length === 0) return null
  return (
    <div className="toasts">
      {toasts.map((t) => (
        <div key={t.id} className={`toast ${t.kind}`}>{t.text}</div>
      ))}
    </div>
  )
}
