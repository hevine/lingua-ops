import React from 'react'

const PATHS: Record<string, React.ReactNode> = {
  overview: <><rect x="3" y="3" width="7" height="7" rx="2" /><rect x="14" y="3" width="7" height="7" rx="2" /><rect x="3" y="14" width="7" height="7" rx="2" /><rect x="14" y="14" width="7" height="7" rx="2" /></>,
  server: <><rect x="3" y="4" width="18" height="7" rx="2" /><rect x="3" y="13" width="18" height="7" rx="2" /><path d="M7 7.5h.01M7 16.5h.01" /></>,
  topology: <><circle cx="12" cy="5" r="2.6" /><circle cx="5" cy="19" r="2.6" /><circle cx="19" cy="19" r="2.6" /><path d="M12 7.6v3.2M10.4 11.6 6.4 16.8M13.6 11.6l4 5.2" /></>,
  logs: <><path d="M4 6h16M4 12h10M4 18h13" /></>,
  releases: <><path d="M5 15c-1.5 3-1 4-1 4s1 .5 4-1" /><path d="M14.5 4.5c2.5-.8 5 .3 5 .3s1.1 2.5.3 5c-.7 2.3-3.2 4.8-5.6 6.2l-4.2-4.2c1.4-2.4 3.9-4.9 6.2-5.6" /><circle cx="15.5" cy="8.5" r="1.4" /></>,
  events: <><path d="M18 8a6 6 0 1 0-12 0c0 6-2 7-2 7h16s-2-1-2-7Z" /><path d="M10.5 20a2 2 0 0 0 3 0" /></>,
  settings: <><circle cx="12" cy="12" r="3" /><path d="M4 8h4M16 8h4M4 16h10M20 16h-2" /><circle cx="10" cy="8" r="2" /><circle cx="18" cy="16" r="2" /></>,
  search: <><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></>,
  sun: <><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5 19 19M19 5l-1.5 1.5M6.5 17.5 5 19" /></>,
  moon: <path d="M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5Z" />,
  play: <path d="M8 5.5v13l11-6.5-11-6.5Z" />,
  stop: <rect x="6" y="6" width="12" height="12" rx="2.5" />,
  restart: <><path d="M20 12a8 8 0 1 1-2.4-5.7" /><path d="M20 4v4h-4" /></>,
  close: <path d="M6 6l12 12M18 6 6 18" />,
  chevron: <path d="m9 6 6 6-6 6" />,
  down: <path d="m6 9 6 6 6-6" />,
  arrow: <><path d="M5 12h13" /><path d="m12 5 7 7-7 7" /></>,
  activity: <path d="M3 12h4l2.5-7 4 14 2.5-7h5" />,
  cpu: <><rect x="6" y="6" width="12" height="12" rx="2.5" /><path d="M10 2v3M14 2v3M10 19v3M14 19v3M2 10h3M2 14h3M19 10h3M19 14h3" /></>,
  memory: <><rect x="3" y="7" width="18" height="10" rx="2.5" /><path d="M7 11v2M11 11v2M15 11v2" /></>,
  disk: <><ellipse cx="12" cy="6" rx="8" ry="3" /><path d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6" /><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3" /></>,
  check: <path d="m5 13 4.5 4.5L19 7" />,
  alert: <><path d="M12 3 2.5 20h19L12 3Z" /><path d="M12 9v5M12 17h.01" /></>,
  folder: <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />,
  branch: <><circle cx="7" cy="6" r="2.2" /><circle cx="7" cy="18" r="2.2" /><circle cx="17" cy="9" r="2.2" /><path d="M7 8.2v7.6M17 11.2c0 3-2.5 3-5.5 3.6" /></>,
  link: <path d="M10 14a4 4 0 0 0 5.7 0l2.6-2.6a4 4 0 1 0-5.7-5.7L11.4 7M14 10a4 4 0 0 0-5.7 0l-2.6 2.6a4 4 0 1 0 5.7 5.7L12.6 17" />,
  plus: <path d="M12 5v14M5 12h14" />,
  filter: <path d="M3 5h18l-7 8v6l-4 2v-8L3 5Z" />,
  clock: <><circle cx="12" cy="12" r="8.5" /><path d="M12 7.5V12l3 2" /></>,
  code: <path d="m9 8-5 4 5 4M15 8l5 4-5 4" />,
  refresh: <><path d="M4 12a8 8 0 0 1 13.7-5.6L20 8" /><path d="M20 4v4h-4" /><path d="M20 12a8 8 0 0 1-13.7 5.6L4 16" /><path d="M4 20v-4h4" /></>,
  pool: <><rect x="3" y="4" width="18" height="5" rx="2" /><rect x="3" y="13" width="8" height="7" rx="2" /><path d="M15.5 13.5v6M13 16.5h5" /><path d="M7 6.5h.01" /></>,
}

export function Icon({ name, size = 16, style }: { name: keyof typeof PATHS | string; size?: number; style?: React.CSSProperties }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill="none"
      stroke="currentColor"
      strokeWidth={1.7}
      strokeLinecap="round"
      strokeLinejoin="round"
      style={style}
      aria-hidden
    >
      {PATHS[name] ?? PATHS.overview}
    </svg>
  )
}
