import React from 'react'
import { GlassPanel, SectionHeader, useGlare } from '@waiyubaodian/ui-kit'
import type { GlassPanelProps } from '@waiyubaodian/ui-kit'

// 宿主保留熟悉的 Panel / SectionHead 名称，实现改由 UI Kit 提供：
// 这样七个页面无需改动即可共用组件库的玻璃层、指针高光与主题令牌。
export { useGlare }

interface PanelProps extends GlassPanelProps {
  tight?: boolean
}

export function Panel({ glare = true, lift = false, tight = false, className = '', children, ...rest }: PanelProps) {
  return (
    <GlassPanel
      glare={glare}
      lift={lift}
      tight={tight}
      className={`panel ${tight ? 'tight' : ''} ${className}`}
      {...rest}
    >
      {children}
    </GlassPanel>
  )
}

export function SectionHead({ title, sub, right }: { title: string; sub?: string; right?: React.ReactNode }) {
  return <SectionHeader title={title} sub={sub} right={right} />
}
