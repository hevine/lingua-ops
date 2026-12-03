import React from 'react'
import { createPortal } from 'react-dom'
import { Drawer as KitDrawer, Modal as KitModal, ToastHost } from '@waiyubaodian/ui-kit'
import type { DrawerProps, ModalProps, ToastItem } from '@waiyubaodian/ui-kit'
import { useLive } from '../hooks/useLive'

// 薄适配层：宿主页面继续用 Drawer / Modal / Toasts 这三个名字与原有 props，
// 视觉与交互（ESC 关闭、滚动锁定、玻璃浮层）由 UI Kit 统一实现。
export function Drawer(props: Omit<DrawerProps, 'width'>) {
  return <KitDrawer {...props} />
}

// KitModal 的浮层是 position:fixed 但不走 portal：一旦调用方把 Modal 写在
// GlassPanel（backdrop-filter）内部，fixed 的包含块与堆叠顺序都会被面板困住，
// 弹窗会被兄弟面板遮挡/裁剪。这里统一挂到 body，调用方在哪儿写都安全。
export function Modal(props: Omit<ModalProps, 'width'> & { title: string }) {
  return createPortal(<KitModal {...props} />, document.body)
}

export function Toasts() {
  const { toasts } = useLive()
  const items: ToastItem[] = toasts.map((t) => ({ id: t.id, text: t.text, kind: t.kind }))
  return <ToastHost items={items} />
}
