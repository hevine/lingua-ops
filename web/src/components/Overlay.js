import { jsx as _jsx, jsxs as _jsxs, Fragment as _Fragment } from "react/jsx-runtime";
import { useEffect } from 'react';
import { Icon } from './Icons';
import { useLive } from '../hooks/useLive';
export function Drawer({ open, onClose, title, subtitle, actions, children, }) {
    useEffect(() => {
        if (!open)
            return;
        const onKey = (e) => { if (e.key === 'Escape')
            onClose(); };
        window.addEventListener('keydown', onKey);
        document.body.style.overflow = 'hidden';
        return () => {
            window.removeEventListener('keydown', onKey);
            document.body.style.overflow = '';
        };
    }, [open, onClose]);
    if (!open)
        return null;
    return (_jsxs(_Fragment, { children: [_jsx("div", { className: "scrim", onClick: onClose }), _jsxs("aside", { className: "drawer glass", role: "dialog", "aria-modal": true, children: [_jsxs("div", { className: "drawer-head", children: [_jsxs("div", { className: "col", style: { minWidth: 0, gap: 4 }, children: [_jsx("div", { className: "row", style: { gap: 8 }, children: title }), subtitle && _jsx("div", { className: "tiny muted truncate", children: subtitle })] }), _jsx("div", { className: "spacer" }), actions, _jsx("button", { className: "btn icon ghost", onClick: onClose, "aria-label": "\u5173\u95ED", children: _jsx(Icon, { name: "close", size: 15 }) })] }), _jsx("div", { className: "drawer-body", children: children })] })] }));
}
export function Modal({ open, onClose, title, children, footer, }) {
    if (!open)
        return null;
    return (_jsxs(_Fragment, { children: [_jsx("div", { className: "scrim", onClick: onClose }), _jsxs("div", { className: "modal glass", role: "dialog", "aria-modal": true, children: [_jsxs("div", { className: "row", style: { marginBottom: 16 }, children: [_jsx("h3", { style: { fontSize: 17 }, children: title }), _jsx("div", { className: "spacer" }), _jsx("button", { className: "btn icon ghost", onClick: onClose, "aria-label": "\u5173\u95ED", children: _jsx(Icon, { name: "close", size: 15 }) })] }), children, footer && _jsx("div", { className: "row", style: { marginTop: 20, justifyContent: 'flex-end', gap: 8 }, children: footer })] })] }));
}
export function Toasts() {
    const { toasts } = useLive();
    if (toasts.length === 0)
        return null;
    return (_jsx("div", { className: "toasts", children: toasts.map((t) => (_jsx("div", { className: `toast ${t.kind}`, children: t.text }, t.id))) }));
}
