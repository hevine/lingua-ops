import { jsx as _jsx } from "react/jsx-runtime";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, } from 'react';
import { api, streamUrl } from '../api/client';
const LiveContext = createContext(null);
const HISTORY = 80;
export function LiveProvider({ children }) {
    const [services, setServices] = useState([]);
    const [overview, setOverview] = useState(null);
    const [events, setEvents] = useState([]);
    const [connected, setConnected] = useState(false);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState(null);
    const [lastTickAt, setLastTickAt] = useState(null);
    const [cpuHistory, setCpuHistory] = useState({});
    const [memHistory, setMemHistory] = useState({});
    const [liveReleases, setLiveReleases] = useState({});
    const [toasts, setToasts] = useState([]);
    const toastSeq = useRef(0);
    const pushToast = useCallback((text, kind = 'info') => {
        const id = ++toastSeq.current;
        setToasts((prev) => [...prev, { id, text, kind }]);
        window.setTimeout(() => setToasts((prev) => prev.filter((t) => t.id !== id)), 4200);
    }, []);
    const load = useCallback(async () => {
        try {
            const [ov, svc, ev] = await Promise.all([api.overview(), api.services(), api.events(60)]);
            setOverview(ov);
            setServices(svc.services ?? []);
            setEvents(ev.events ?? []);
            setError(null);
        }
        catch (err) {
            const e = err;
            setError(e.status === 403 ? '需要访问令牌，请到「设置」填写' : e.message);
            if (e.status === 403)
                setLoading(false);
        }
        finally {
            setLoading(false);
        }
    }, []);
    useEffect(() => {
        void load();
    }, [load]);
    // One SSE connection keeps every view in sync with the collector tick.
    useEffect(() => {
        let source = null;
        let retry;
        let disposed = false;
        const connect = () => {
            if (disposed)
                return;
            source = new EventSource(streamUrl());
            source.addEventListener('open', () => setConnected(true));
            source.addEventListener('tick', (evt) => {
                const tick = JSON.parse(evt.data);
                const byId = new Map(tick.services.map((r) => [r.serviceId, r]));
                setServices((prev) => prev.map((s) => {
                    const rt = byId.get(s.id);
                    return rt ? { ...s, runtime: rt } : s;
                }));
                setOverview((prev) => prev ? {
                    ...prev,
                    counts: tick.counts,
                    resources: tick.resources,
                    serviceCpu: tick.serviceCpu,
                    serviceMem: tick.serviceMem,
                    alerts: tick.alerts ?? [],
                    generatedAt: tick.at,
                } : prev);
                setLastTickAt(Date.now());
                setCpuHistory((prev) => {
                    let base = prev;
                    if (tick.sparks && Object.keys(tick.sparks).length > 0) {
                        base = { ...prev };
                        for (const [id, series] of Object.entries(tick.sparks)) {
                            if (!base[id] || base[id].length < 2)
                                base[id] = series.slice(-HISTORY);
                        }
                    }
                    return appendHistory(base, tick.services, (r) => r.cpu);
                });
                setMemHistory((prev) => appendHistory(prev, tick.services, (r) => r.memBytes));
            });
            source.addEventListener('event', (evt) => {
                const e = JSON.parse(evt.data);
                setEvents((prev) => [e, ...prev].slice(0, 200));
            });
            source.addEventListener('service', (evt) => {
                const s = JSON.parse(evt.data);
                setServices((prev) => prev.map((item) => (item.id === s.id ? { ...item, ...s } : item)));
            });
            source.addEventListener('release', (evt) => {
                const r = JSON.parse(evt.data);
                setLiveReleases((prev) => ({ ...prev, [r.id]: r }));
            });
            source.addEventListener('error', () => {
                setConnected(false);
                source?.close();
                if (!disposed)
                    retry = window.setTimeout(connect, 3500);
            });
        };
        connect();
        return () => {
            disposed = true;
            window.clearTimeout(retry);
            source?.close();
        };
    }, []);
    const serviceById = useCallback((id) => services.find((s) => s.id === id), [services]);
    const value = useMemo(() => ({
        services, overview, events, connected, loading, error, lastTickAt,
        cpuHistory, memHistory, liveReleases, toasts, pushToast, refresh: load, serviceById,
    }), [services, overview, events, connected, loading, error, lastTickAt, cpuHistory, memHistory, liveReleases, toasts, pushToast, load, serviceById]);
    return _jsx(LiveContext.Provider, { value: value, children: children });
}
export function useLive() {
    const ctx = useContext(LiveContext);
    if (!ctx)
        throw new Error('useLive must be used inside LiveProvider');
    return ctx;
}
function appendHistory(prev, runtimes, pick) {
    const next = { ...prev };
    for (const r of runtimes) {
        const arr = next[r.serviceId] ? [...next[r.serviceId]] : [];
        arr.push(pick(r));
        if (arr.length > HISTORY)
            arr.splice(0, arr.length - HISTORY);
        next[r.serviceId] = arr;
    }
    return next;
}
