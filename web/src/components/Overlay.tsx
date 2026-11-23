import React from 'react'
import { Drawer as KitDrawer, Modal as KitModal, ToastHost } from '@waiyubaodian/ui-kit'
import type { DrawerProps, ModalProps, ToastItem } from '@waiyubaodian/ui-kit'
import { useLive } from '../hooks/useLive'

// 薄适配层：宿主页面继续用 Drawer / Modal / Toasts 这三个名字与原有 props，
// 视觉与交互（ESC 关闭、滚动锁定、玻璃浮层）由 UI Kit 统一实现。
export function Drawer(props: Omit<DrawerProps, 'width'>) {
  return <KitDrawer {...props} />
}

export function Modal(props: Omit<ModalProps, 'width'> & { title: string }) {
  return <KitModal {...props} />
}

export function Toasts() {
  const { toasts } = useLive()
  const items: ToastItem[] = toasts.map((t) => ({ id: t.id, text: t.text, kind: t.kind }))
  return <ToastHost items={items} />
}
