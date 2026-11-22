import type { ReleaseStep } from '../api/types'
import { Icon } from './Icons'

export function Pipeline({ steps, compact = false }: { steps: ReleaseStep[]; compact?: boolean }) {
  return (
    <div className="pipeline" style={compact ? { gap: 0 } : undefined}>
      {steps.map((s, i) => (
        <div key={s.key} className={`stage ${s.status}`} title={s.detail}>
          <span className="stage-line" />
          <div className="stage-dot" style={compact ? { width: 21, height: 21, borderRadius: 8 } : undefined}>
            {s.status === 'success' ? <Icon name="check" size={12} />
              : s.status === 'failed' ? <Icon name="close" size={11} />
                : s.status === 'running' ? <span style={{ width: 7, height: 7, borderRadius: 4, background: 'currentColor' }} />
                  : <span style={{ fontSize: 9 }}>{i + 1}</span>}
          </div>
          <div className="stage-label" style={compact ? { fontSize: 9.5, maxWidth: 76 } : undefined}>
            {s.label}
          </div>
        </div>
      ))}
    </div>
  )
}
