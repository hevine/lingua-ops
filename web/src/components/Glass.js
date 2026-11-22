import { jsx as _jsx, jsxs as _jsxs } from "react/jsx-runtime";
import { useRef } from 'react';
/** Pointer-following specular highlight, the signature liquid-glass cue. */
export function useGlare() {
    const ref = useRef(null);
    const onPointerMove = (e) => {
        const el = ref.current;
        if (!el)
            return;
        const rect = el.getBoundingClientRect();
        el.style.setProperty('--mx', `${e.clientX - rect.left}px`);
        el.style.setProperty('--my', `${e.clientY - rect.top}px`);
    };
    return { ref, onPointerMove };
}
export function Panel({ glare = true, lift = false, tight = false, className = '', children, ...rest }) {
    const { ref, onPointerMove } = useGlare();
    return (_jsx("div", { ref: ref, onPointerMove: glare ? onPointerMove : undefined, className: `glass ${glare ? 'glare' : ''} ${lift ? 'hover-lift' : ''} panel ${tight ? 'tight' : ''} ${className}`, ...rest, children: children }));
}
export function SectionHead({ title, sub, right }) {
    return (_jsxs("div", { className: "section-head", children: [_jsx("h2", { children: title }), sub && _jsx("span", { className: "sub", children: sub }), _jsx("div", { className: "spacer" }), right] }));
}
