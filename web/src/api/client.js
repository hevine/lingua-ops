const BASE = import.meta.env.VITE_API_BASE ?? '';
const TOKEN_KEY = 'lingua.ops.token';
export class ApiError extends Error {
    status;
    code;
    constructor(status, code, message) {
        super(message);
        this.status = status;
        this.code = code;
    }
}
export function getToken() {
    return sessionStorage.getItem(TOKEN_KEY) ?? '';
}
export function setToken(token) {
    if (token)
        sessionStorage.setItem(TOKEN_KEY, token);
    else
        sessionStorage.removeItem(TOKEN_KEY);
}
async function request(path, init = {}, attempt = 0) {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 15000);
    const headers = new Headers(init.headers);
    headers.set('Accept', 'application/json');
    if (init.body)
        headers.set('Content-Type', 'application/json');
    const token = getToken();
    if (token)
        headers.set('Authorization', `Bearer ${token}`);
    try {
        const res = await fetch(`${BASE}${path}`, { ...init, headers, signal: controller.signal });
        const text = await res.text();
        const payload = text ? JSON.parse(text) : {};
        if (!res.ok) {
            // 4xx is a contract problem: retrying would only repeat the mistake.
            if (res.status >= 500 && attempt < 3) {
                await delay(280 * 2 ** attempt);
                return request(path, init, attempt + 1);
            }
            throw new ApiError(res.status, payload.error?.code ?? 'request_failed', payload.error?.message ?? `请求失败（${res.status}）`);
        }
        return (payload.data ?? {});
    }
    catch (err) {
        if (err instanceof ApiError)
            throw err;
        if (attempt < 2 && !(err instanceof DOMException && err.name === 'AbortError')) {
            await delay(280 * 2 ** attempt);
            return request(path, init, attempt + 1);
        }
        if (err instanceof DOMException && err.name === 'AbortError') {
            throw new ApiError(0, 'timeout', '请求超时，请检查服务是否在运行');
        }
        throw new ApiError(0, 'offline', '无法连接服务台，请确认服务端已启动');
    }
    finally {
        clearTimeout(timer);
    }
}
const delay = (ms) => new Promise((r) => setTimeout(r, ms));
export const api = {
    overview: () => request('/api/overview'),
    meta: () => request('/api/meta'),
    services: () => request('/api/services'),
    service: (id) => request(`/api/services/${id}`),
    detail: (id) => request(`/api/services/${id}/detail`),
    metrics: (id, window) => request(`/api/services/${id}/metrics?window=${window}`),
    logs: (id, params) => {
        const qs = new URLSearchParams();
        if (params.date)
            qs.set('date', params.date);
        if (params.level)
            qs.set('level', params.level);
        if (params.q)
            qs.set('q', params.q);
        qs.set('limit', String(params.limit ?? 300));
        return request(`/api/services/${id}/logs?${qs.toString()}`);
    },
    graph: () => request('/api/graph'),
    events: (limit = 80) => request(`/api/events?limit=${limit}`),
    alerts: () => request('/api/alerts'),
    releases: (limit = 40) => request(`/api/releases?limit=${limit}`),
    createRelease: (body) => request('/api/releases', { method: 'POST', body: JSON.stringify(body) }),
    rollback: (id) => request(`/api/releases/${id}/rollback`, { method: 'POST' }),
    action: (id, action) => request(`/api/services/${id}/${action}`, { method: 'POST' }),
    createService: (body) => request('/api/services', { method: 'POST', body: JSON.stringify(body) }),
    patchService: (id, body) => request(`/api/services/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
    deleteService: (id) => request(`/api/services/${id}`, { method: 'DELETE' }),
};
export function streamUrl() {
    const token = getToken();
    const qs = token ? `?token=${encodeURIComponent(token)}` : '';
    return `${BASE}/api/stream${qs}`;
}
