import React from 'react'
import { Icon } from './Icons'

interface State {
  error: Error | null
}

/**
 * A console that renders a blank page on one bad payload is worse than a console
 * that says what broke. This boundary keeps the shell (sidebar, live channel)
 * alive and offers a way back.
 */
export class ErrorBoundary extends React.Component<{ children: React.ReactNode }, State> {
  state: State = { error: null }

  static getDerivedStateFromError(error: Error): State {
    return { error }
  }

  componentDidCatch(error: Error, info: React.ErrorInfo) {
    // eslint-disable-next-line no-console
    console.error('界面渲染异常', error, info.componentStack)
  }

  render() {
    if (!this.state.error) return this.props.children
    return (
      <div className="glass panel" style={{ marginTop: 20, padding: 28 }}>
        <div className="row" style={{ gap: 10 }}>
          <div style={{
            width: 38, height: 38, borderRadius: 13, display: 'grid', placeItems: 'center',
            background: 'color-mix(in srgb, var(--crit) 14%, transparent)', color: 'var(--crit)',
          }}>
            <Icon name="alert" size={18} />
          </div>
          <div>
            <h3 style={{ fontSize: 16 }}>这个视图渲染失败了</h3>
            <div className="tiny muted" style={{ marginTop: 3 }}>
              其余面板仍在工作。可以把下面的信息反馈给平台维护者。
            </div>
          </div>
        </div>
        <pre className="mono" style={{
          marginTop: 16, padding: 14, borderRadius: 14, background: 'var(--glass-lo)',
          fontSize: 11.5, color: 'var(--ink-2)', overflow: 'auto', maxHeight: 220,
          border: '1px solid var(--line)', whiteSpace: 'pre-wrap',
        }}>
          {this.state.error.message}
        </pre>
        <div className="row" style={{ gap: 8, marginTop: 16 }}>
          <button className="btn primary" onClick={() => this.setState({ error: null })}>重试渲染</button>
          <button className="btn" onClick={() => { window.location.hash = '#/'; window.location.reload() }}>回到总览</button>
        </div>
      </div>
    )
  }
}
