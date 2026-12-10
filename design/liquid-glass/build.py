# -*- coding: utf-8 -*-
"""LinguaOps · Liquid Glass UI 设计稿生成器（静态 HTML，固定 1440×960 画布）"""
import os

OUT = os.path.dirname(os.path.abspath(__file__))

ICONS = {
    "grid": '<rect x="3" y="3" width="7.5" height="7.5" rx="2.2"/><rect x="13.5" y="3" width="7.5" height="7.5" rx="2.2"/><rect x="3" y="13.5" width="7.5" height="7.5" rx="2.2"/><rect x="13.5" y="13.5" width="7.5" height="7.5" rx="2.2"/>',
    "server": '<rect x="2.5" y="3.5" width="19" height="7" rx="2.4"/><rect x="2.5" y="13.5" width="19" height="7" rx="2.4"/><path d="M6.4 7h.01M6.4 17h.01"/>',
    "topology": '<circle cx="5.2" cy="6" r="2.4"/><circle cx="18.8" cy="6" r="2.4"/><circle cx="12" cy="18" r="2.4"/><path d="M7.6 6h8.8M6.4 8.2l4.4 7.5M17.6 8.2l-4.4 7.5"/>',
    "pool": '<path d="M12 3.2 3.2 7.6 12 12l8.8-4.4L12 3.2Z"/><path d="m3.2 12.4 8.8 4.4 8.8-4.4"/><path d="m3.2 16.9 8.8 4.4 8.8-4.4"/>',
    "logs": '<path d="M14 3.2H7.2A2.2 2.2 0 0 0 5 5.4v13.2a2.2 2.2 0 0 0 2.2 2.2h9.6a2.2 2.2 0 0 0 2.2-2.2V8l-5-4.8Z"/><path d="M13.8 3.4v4.8h5.2M8.8 13h6.4M8.8 16.8h4"/>',
    "rocket": '<path d="M13.6 3.6c3.4-.2 6.2.9 6.8 1.5.6.6 1.7 3.4 1.5 6.8-2.6 4.4-6.7 6.6-9.7 7.3l-3.4-3.4c.7-3 2.9-7.1 4.8-8.9"/><path d="M14.4 9.6a1.4 1.4 0 1 0 0-2.8 1.4 1.4 0 0 0 0 2.8Z"/><path d="M8.8 12.6 5 16.4M7.4 16.6l-.9 3.2 3.2-.9"/>',
    "deploy": '<path d="M6.5 17.5a4.2 4.2 0 0 1-.6-8.4 6 6 0 0 1 11.6-1.2 3.9 3.9 0 0 1 .9 7.7"/><path d="M12 20.5V11.8M8.8 14.6 12 11.4l3.2 3.2"/>',
    "bell": '<path d="M18 15.4V10a6 6 0 1 0-12 0v5.4L4.4 18h15.2L18 15.4Z"/><path d="M9.8 20.6a2.4 2.4 0 0 0 4.4 0"/>',
    "settings": '<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2.2"/><circle cx="8" cy="17" r="2.2"/>',
    "search": '<circle cx="11" cy="11" r="6.4"/><path d="m16 16 4.2 4.2"/>',
    "refresh": '<path d="M20 12a8 8 0 1 1-2.6-5.9"/><path d="M20.2 4.2v4.4h-4.4"/>',
    "plus": '<path d="M12 5.5v13M5.5 12h13"/>',
    "more": '<circle cx="6" cy="12" r="1.2"/><circle cx="12" cy="12" r="1.2"/><circle cx="18" cy="12" r="1.2"/>',
    "chevron": '<path d="m9 6 6 6-6 6"/>',
    "check": '<path d="m5 12.6 4.4 4.4L19 7.4"/>',
    "clock": '<circle cx="12" cy="12" r="8.2"/><path d="M12 7.6V12l3 1.9"/>',
    "play": '<path d="M8 5.4v13.2L19 12 8 5.4Z"/>',
    "shield": '<path d="M12 3.2 5 6v5.6c0 4.2 2.9 7.6 7 9.2 4.1-1.6 7-5 7-9.2V6l-7-2.8Z"/><path d="m9.2 11.8 2 2 3.6-3.8"/>',
    "cpu": '<rect x="7" y="7" width="10" height="10" rx="2.4"/><path d="M10 3.5v2M14 3.5v2M10 18.5v2M14 18.5v2M3.5 10h2M3.5 14h2M18.5 10h2M18.5 14h2"/>',
    "disk": '<ellipse cx="12" cy="6.4" rx="7.4" ry="2.9"/><path d="M4.6 6.4v11.2c0 1.6 3.3 2.9 7.4 2.9s7.4-1.3 7.4-2.9V6.4"/><path d="M4.6 12c0 1.6 3.3 2.9 7.4 2.9s7.4-1.3 7.4-2.9"/>',
    "terminal": '<rect x="3" y="4.5" width="18" height="15" rx="3"/><path d="m7.5 10 2.5 2.4-2.5 2.4M12.8 15h4"/>',
    "git": '<circle cx="6" cy="6" r="2.2"/><circle cx="6" cy="18" r="2.2"/><circle cx="18" cy="12" r="2.2"/><path d="M6 8.2v7.6M8.2 6h5.6a4 4 0 0 1 4 4v.2"/>',
    "lock": '<rect x="5" y="10.5" width="14" height="9.5" rx="2.8"/><path d="M8.4 10.5V8a3.6 3.6 0 0 1 7.2 0v2.5"/>',
    "x": '<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>',
}

def icon(name, size=16, cls=""):
    return (f'<svg class="ic {cls}" width="{size}" height="{size}" viewBox="0 0 24 24" fill="none" '
            f'stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" '
            f'aria-hidden="true">{ICONS[name]}</svg>')

CSS = r"""
:root{
  --blue:#0A84FF; --cyan:#64D2FF; --green:#30D158; --orange:#FF9F0A; --red:#FF453A;
  --purple:#BF5AF2; --pink:#FF375F; --indigo:#5E5CE6;
  --ink:#F7F9FF; --ink2:rgba(240,245,255,.75); --ink3:rgba(226,235,255,.52); --ink4:rgba(218,230,255,.34);
  --mono:"SF Mono","JetBrains Mono",ui-monospace,Menlo,monospace;
}
*{box-sizing:border-box;margin:0;padding:0}
html,body{background:#05070f}
body{width:1440px;height:960px;overflow:hidden;color:var(--ink);
  font-family:-apple-system,"SF Pro Display","SF Pro Text","PingFang SC","Helvetica Neue",Arial,sans-serif;
  -webkit-font-smoothing:antialiased;text-rendering:optimizeLegibility;letter-spacing:.005em}
svg{display:block}
.ic{flex:none;opacity:.92}

/* ---------- backdrop ---------- */
main[data-canvas-root]{position:relative;overflow:hidden}
.canvas{position:absolute;left:0;top:0;width:1440px;height:960px;overflow:hidden;
  background:
   radial-gradient(760px 520px at 6% 2%, rgba(10,132,255,.42), transparent 64%),
   radial-gradient(680px 520px at 96% 6%, rgba(191,90,242,.34), transparent 65%),
   radial-gradient(900px 640px at 72% 100%, rgba(100,210,255,.22), transparent 64%),
   radial-gradient(620px 460px at 22% 92%, rgba(255,55,95,.16), transparent 66%),
   linear-gradient(158deg,#06091a 0%,#0a0e22 42%,#070a17 100%);}
.blob{position:absolute;border-radius:50%;filter:blur(96px);opacity:.55}
.b1{width:520px;height:520px;left:-90px;top:-120px;background:rgba(10,132,255,.55)}
.b2{width:460px;height:460px;right:-60px;top:-140px;background:rgba(191,90,242,.5)}
.b3{width:620px;height:420px;right:40px;bottom:-190px;background:rgba(100,210,255,.34)}
.b4{width:420px;height:380px;left:180px;bottom:-160px;background:rgba(255,55,95,.22)}
.streak{position:absolute;height:1px;width:1200px;left:-40px;top:150px;transform:rotate(-14deg);
  background:linear-gradient(90deg,transparent,rgba(255,255,255,.5),rgba(160,210,255,.12),transparent);
  filter:blur(.4px);opacity:.5}
.streak.s2{top:640px;left:120px;width:1000px;transform:rotate(-9deg);opacity:.28}
.streak.s3{top:840px;left:-120px;width:900px;transform:rotate(-18deg);opacity:.2}

/* ---------- window ---------- */
.app{position:absolute;left:20px;top:20px;width:1400px;height:900px;border-radius:30px;overflow:hidden;
  background:linear-gradient(180deg,rgba(16,21,42,.60),rgba(7,10,22,.74));
  box-shadow:0 90px 150px -60px rgba(0,0,0,.95), 0 0 0 1px rgba(255,255,255,.10),
             inset 0 1px 0 rgba(255,255,255,.20), inset 0 -1px 0 rgba(255,255,255,.06);
  -webkit-backdrop-filter:blur(30px) saturate(155%);backdrop-filter:blur(30px) saturate(155%)}
.app::before{content:"";position:absolute;inset:0;border-radius:30px;pointer-events:none;
  background:linear-gradient(112deg,rgba(255,255,255,.10),rgba(255,255,255,0) 26%,rgba(255,255,255,0) 72%,rgba(168,206,255,.08) 100%)}
.app::after{content:"";position:absolute;left:0;right:0;top:0;height:1px;pointer-events:none;
  background:linear-gradient(90deg,transparent,rgba(255,255,255,.55) 22%,rgba(190,225,255,.85) 50%,rgba(255,255,255,.45) 78%,transparent)}

/* ---------- rail ---------- */
.rail{position:absolute;left:0;top:0;width:252px;height:900px;z-index:2;padding:22px 14px 18px;
  display:flex;flex-direction:column;border-right:1px solid rgba(255,255,255,.07);
  background:linear-gradient(180deg,rgba(255,255,255,.062),rgba(255,255,255,.012) 58%,rgba(255,255,255,.035))}
.brand{display:flex;align-items:center;gap:11px;padding:0 6px 20px}
.brand-mark{width:36px;height:36px;border-radius:12px;display:grid;place-items:center;font-size:16px;font-weight:700;
  color:#fff;background:linear-gradient(155deg,#5AAFFF,#0A6BF0 55%,#5E5CE6);
  box-shadow:0 14px 26px -12px rgba(10,132,255,.9),inset 0 1px 0 rgba(255,255,255,.55)}
.brand-name{font-size:14.5px;font-weight:650;letter-spacing:.01em}
.brand-sub{font-size:10px;color:var(--ink4);margin-top:2px;letter-spacing:.02em}
.nav{display:flex;flex-direction:column;gap:2px}
.nav-item{position:relative;display:flex;align-items:center;gap:10px;height:38px;padding:0 11px;border-radius:13px;
  font-size:13px;color:var(--ink3);font-weight:500}
.nav-item .ic{opacity:.78}
.nav-item.active{color:#fff;font-weight:600;
  background:linear-gradient(180deg,rgba(255,255,255,.19),rgba(255,255,255,.07));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.42),inset 0 0 0 1px rgba(255,255,255,.10),0 14px 26px -20px rgba(10,132,255,.9)}
.nav-item.active .ic{opacity:1;color:#CFE6FF;filter:drop-shadow(0 0 6px rgba(90,175,255,.7))}
.nav-item.active::before{content:"";position:absolute;left:-14px;top:11px;width:3px;height:16px;border-radius:2px;
  background:linear-gradient(180deg,#A8D8FF,#0A84FF);box-shadow:0 0 12px rgba(10,132,255,.9)}
.nav-badge{margin-left:auto;font-size:10px;font-weight:600;color:var(--ink2);background:rgba(255,255,255,.10);
  padding:1px 6px;border-radius:999px;box-shadow:inset 0 0 0 1px rgba(255,255,255,.07)}
.nav-badge.hot{color:#FFB4AE;background:rgba(255,69,58,.16);box-shadow:inset 0 0 0 1px rgba(255,69,58,.26)}
.nav-sub{margin-left:34px;display:flex;flex-direction:column;gap:1px;padding:2px 0 4px}
.nav-sub span{font-size:11.5px;color:var(--ink4);line-height:2.1}
.rail-foot{margin-top:auto;display:flex;flex-direction:column;gap:8px;padding:14px 8px 0;border-top:1px solid rgba(255,255,255,.07)}
.rail-status{display:flex;align-items:center;gap:7px;font-size:10.5px;color:var(--ink3)}
.dot{width:6px;height:6px;border-radius:50%;background:var(--green);box-shadow:0 0 10px rgba(48,209,88,.9)}
.rail-host{font-family:var(--mono);font-size:10px;color:var(--ink4);padding-left:13px}

/* ---------- main ---------- */
.main{position:absolute;left:252px;top:0;width:1148px;height:900px;z-index:2;display:flex;flex-direction:column}
.main::before{content:"";position:absolute;inset:0;pointer-events:none;
  background:
   radial-gradient(560px 360px at 16% 4%, rgba(10,132,255,.30), transparent 70%),
   radial-gradient(480px 340px at 88% 0%, rgba(191,90,242,.22), transparent 72%),
   radial-gradient(460px 320px at 62% 100%, rgba(100,210,255,.14), transparent 74%)}
.main>*{position:relative;z-index:1}
.topbar{height:88px;flex:none;display:flex;align-items:center;padding:0 28px;gap:18px}
.titles h1{font-size:25px;font-weight:640;letter-spacing:-.3px;line-height:1.2}
.titles p{font-size:12px;color:var(--ink4);margin-top:5px;letter-spacing:.01em}
.top-actions{margin-left:auto;display:flex;align-items:center;gap:10px}
.search{display:flex;align-items:center;gap:8px;height:34px;width:222px;padding:0 12px;border-radius:999px;
  color:var(--ink4);font-size:11.5px;background:rgba(255,255,255,.055);
  box-shadow:inset 0 1px 0 rgba(255,255,255,.16),inset 0 0 0 1px rgba(255,255,255,.07)}
.search .kbd{margin-left:auto;font-family:var(--mono);font-size:9.5px;padding:2px 5px;border-radius:5px;
  background:rgba(255,255,255,.08);color:var(--ink4)}
.live{display:flex;align-items:center;gap:7px;height:34px;padding:0 12px;border-radius:999px;font-size:11.5px;
  font-weight:600;color:#A9ECBE;background:rgba(48,209,88,.10);
  box-shadow:inset 0 1px 0 rgba(255,255,255,.18),inset 0 0 0 1px rgba(48,209,88,.22)}
.live-dot{width:6px;height:6px;border-radius:50%;background:#30D158;box-shadow:0 0 10px rgba(48,209,88,.95)}
.avatar{width:34px;height:34px;border-radius:12px;display:grid;place-items:center;font-size:12px;font-weight:700;color:#fff;
  background:linear-gradient(150deg,#0A84FF,#5E5CE6);box-shadow:0 12px 24px -12px rgba(10,132,255,.95),inset 0 1px 0 rgba(255,255,255,.45)}
.content{flex:1;padding:6px 28px 28px;display:flex;gap:20px;min-height:0}
.col-main{width:728px;display:flex;flex-direction:column;gap:12px;min-width:0}
.col-main>*{flex:none}
.col-side{width:344px;display:flex;flex-direction:column;gap:12px}
.col-side>*{flex:none}

/* ---------- glass card ---------- */
.card{position:relative;border-radius:24px;padding:16px 18px;
  background:linear-gradient(180deg,rgba(255,255,255,.088),rgba(255,255,255,.032));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.20),inset 0 -1px 0 rgba(120,200,255,.10),0 26px 54px -38px rgba(0,0,0,.95)}
.card::before{content:"";position:absolute;inset:0;border-radius:inherit;padding:1px;pointer-events:none;
  background:linear-gradient(140deg,rgba(255,255,255,.55),rgba(255,255,255,.05) 26%,rgba(255,255,255,0) 52%,rgba(120,200,255,.22) 100%);
  -webkit-mask:linear-gradient(#000 0 0) content-box,linear-gradient(#000 0 0);
  -webkit-mask-composite:xor;mask-composite:exclude}
.card.soft{background:linear-gradient(180deg,rgba(255,255,255,.055),rgba(255,255,255,.018));border-radius:20px}
.card.hero{background:
  radial-gradient(380px 220px at 10% -10%, rgba(10,132,255,.34), transparent 72%),
  linear-gradient(160deg,rgba(10,132,255,.10),rgba(94,92,230,.05) 46%,rgba(255,255,255,.035));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.24),0 30px 64px -42px rgba(10,132,255,.85)}
.card.tint-blue{background:linear-gradient(180deg,rgba(10,132,255,.16),rgba(10,132,255,.045))}
.card.tint-red{background:linear-gradient(180deg,rgba(255,69,58,.13),rgba(255,69,58,.035))}
.card.tint-green{background:linear-gradient(180deg,rgba(48,209,88,.12),rgba(48,209,88,.03))}

/* helpers */
.row{display:flex;align-items:center}
.col{display:flex;flex-direction:column}
.spacer{flex:1}
.g4{gap:4px}.g6{gap:6px}.g8{gap:8px}.g10{gap:10px}.g12{gap:12px}.g14{gap:14px}.g16{gap:16px}
.mono{font-family:var(--mono);font-variant-numeric:tabular-nums}
.t10{font-size:10.5px}.t105{font-size:11px}.t11{font-size:11.5px}.t115{font-size:12px}.t12{font-size:12.5px}
.t125{font-size:13px}.t13{font-size:13.5px}.t14{font-size:14.5px}.t15{font-size:15.5px}
.nm{font-size:14px;font-weight:650;white-space:nowrap;letter-spacing:.005em}
.muted{color:rgba(230,238,255,.62)}.faint{color:rgba(220,232,255,.40)}
.w500{font-weight:500}.w600{font-weight:600}.w650{font-weight:650}

/* chips & pills */
.chip{display:inline-flex;align-items:center;gap:5px;height:21px;padding:0 8px;border-radius:7px;white-space:nowrap;flex:none;
  font-size:10.5px;font-weight:600;letter-spacing:.02em;color:var(--ink3);
  box-shadow:inset 0 0 0 1px rgba(255,255,255,.12);background:rgba(255,255,255,.04)}
.chip.blue{color:#9FD2FF;background:rgba(10,132,255,.14);box-shadow:inset 0 0 0 1px rgba(10,132,255,.26)}
.chip.green{color:#96EFB4;background:rgba(48,209,88,.13);box-shadow:inset 0 0 0 1px rgba(48,209,88,.24)}
.chip.orange{color:#FFC97A;background:rgba(255,159,10,.13);box-shadow:inset 0 0 0 1px rgba(255,159,10,.26)}
.pill{display:inline-flex;align-items:center;gap:6px;height:24px;padding:0 10px;border-radius:999px;white-space:nowrap;
  font-size:11.5px;font-weight:600;letter-spacing:.01em;flex:none}
.pill .pd{width:5px;height:5px;border-radius:50%;background:currentColor;box-shadow:0 0 8px currentColor}
.pill.ok{color:#7BF0A3;background:rgba(48,209,88,.14);box-shadow:inset 0 0 0 1px rgba(48,209,88,.30)}
.pill.run{color:#9FD2FF;background:rgba(10,132,255,.16);box-shadow:inset 0 0 0 1px rgba(10,132,255,.34),0 0 20px -8px rgba(10,132,255,.9)}
.pill.warn{color:#FFC46B;background:rgba(255,159,10,.14);box-shadow:inset 0 0 0 1px rgba(255,159,10,.30)}
.pill.crit{color:#FF9A93;background:rgba(255,69,58,.15);box-shadow:inset 0 0 0 1px rgba(255,69,58,.32)}
.pill.idle{color:var(--ink3);background:rgba(255,255,255,.07);box-shadow:inset 0 0 0 1px rgba(255,255,255,.12)}

/* buttons */
.btn{display:inline-flex;align-items:center;justify-content:center;gap:7px;height:34px;padding:0 15px;border:0;
  border-radius:999px;font-size:12.5px;font-weight:600;color:var(--ink);white-space:nowrap;
  background:linear-gradient(180deg,rgba(255,255,255,.17),rgba(255,255,255,.06));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.36),inset 0 0 0 1px rgba(255,255,255,.10),0 12px 26px -18px rgba(0,0,0,.9)}
.btn.primary{color:#fff;background:linear-gradient(180deg,#5CB4FF,#0A6EF5 62%,#0A5FE0);
  box-shadow:inset 0 1px 0 rgba(255,255,255,.5),inset 0 0 0 1px rgba(140,200,255,.4),0 18px 38px -14px rgba(10,132,255,.85)}
.btn.ghost{background:transparent;box-shadow:none;color:var(--ink3);font-weight:500}
.btn.sm{height:28px;padding:0 11px;font-size:11.5px}
.btn.icon{width:34px;padding:0;border-radius:12px}
.btn.icon.sm{width:28px;height:28px;border-radius:10px}
.btn.danger{color:#FF9A93;background:rgba(255,69,58,.10);box-shadow:inset 0 0 0 1px rgba(255,69,58,.22)}
.ifield{display:flex;align-items:center;gap:8px;height:34px;padding:0 12px;border-radius:12px;font-size:12px;
  color:var(--ink);background:rgba(255,255,255,.05);
  box-shadow:inset 0 1px 0 rgba(255,255,255,.14),inset 0 0 0 1px rgba(255,255,255,.09)}
.ifield .ph{color:var(--ink4)}
.switch{width:32px;height:19px;border-radius:999px;background:rgba(255,255,255,.16);position:relative;
  box-shadow:inset 0 0 0 1px rgba(255,255,255,.14)}
.switch i{position:absolute;left:2px;top:2px;width:15px;height:15px;border-radius:50%;background:#fff;
  box-shadow:0 2px 5px rgba(0,0,0,.4)}
.switch.on{background:linear-gradient(180deg,#4FA8FF,#0A6BF0);box-shadow:inset 0 0 0 1px rgba(140,200,255,.4),0 0 16px -3px rgba(10,132,255,.8)}
.switch.on i{left:15px}

/* stats */
.statbar{display:flex;align-items:center;gap:0;padding:14px 18px}
.stat{padding-left:18px;border-left:1px solid rgba(255,255,255,.08)}
.stat:first-child{padding-left:0;border-left:0}
.stat .lbl{font-size:10px;color:var(--ink4);letter-spacing:.03em}
.stat .num{font-size:20px;font-weight:650;letter-spacing:-.3px;line-height:1.25;font-variant-numeric:tabular-nums}
.seg{display:flex;align-items:center;gap:2px;padding:3px;border-radius:999px;background:rgba(0,0,0,.22);
  box-shadow:inset 0 1px 0 rgba(255,255,255,.06),inset 0 0 0 1px rgba(255,255,255,.06)}
.seg .s{height:26px;padding:0 11px;border-radius:999px;font-size:11px;color:var(--ink3);display:flex;align-items:center;gap:5px}
.seg .s.on{color:#fff;background:linear-gradient(180deg,rgba(255,255,255,.19),rgba(255,255,255,.07));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.32),0 8px 18px -12px rgba(0,0,0,.9)}
.seg .n{font-family:var(--mono);font-size:10px;opacity:.7}

/* release rows */
.rl{position:relative;border-radius:20px;padding:13px 15px;
  background:linear-gradient(180deg,rgba(255,255,255,.075),rgba(255,255,255,.026));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.17),inset 0 -1px 0 rgba(120,200,255,.09),0 20px 40px -34px rgba(0,0,0,.95)}
.rl::before{content:"";position:absolute;inset:0;border-radius:inherit;padding:1px;pointer-events:none;
  background:linear-gradient(135deg,rgba(255,255,255,.42),rgba(255,255,255,.03) 30%,rgba(255,255,255,0) 60%,rgba(120,200,255,.16));
  -webkit-mask:linear-gradient(#000 0 0) content-box,linear-gradient(#000 0 0);
  -webkit-mask-composite:xor;mask-composite:exclude}
.rl.running{background:linear-gradient(180deg,rgba(10,132,255,.20),rgba(10,132,255,.05));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.24),0 24px 50px -30px rgba(10,132,255,.55)}
.rl.open{background:linear-gradient(180deg,rgba(255,255,255,.10),rgba(255,255,255,.035))}
.tile{width:40px;height:40px;border-radius:13px;display:grid;place-items:center;flex:none;
  background:linear-gradient(180deg,rgba(255,255,255,.14),rgba(255,255,255,.05));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.3),inset 0 0 0 1px rgba(255,255,255,.08)}
.tile.ok{color:#7BF0A3;background:linear-gradient(180deg,rgba(48,209,88,.26),rgba(48,209,88,.08))}
.tile.run{color:#B7DCFF;background:linear-gradient(180deg,rgba(10,132,255,.34),rgba(10,132,255,.10));box-shadow:inset 0 1px 0 rgba(255,255,255,.34),0 10px 24px -12px rgba(10,132,255,.85)}
.tile.warn{color:#FFCD86;background:linear-gradient(180deg,rgba(255,159,10,.26),rgba(255,159,10,.07))}
.tile.crit{color:#FFA39C;background:linear-gradient(180deg,rgba(255,69,58,.26),rgba(255,69,58,.07))}
.ver{font-family:var(--mono);font-size:12px;white-space:nowrap;color:#BFE0FF;padding:1px 6px;border-radius:6px;
  background:rgba(10,132,255,.14);box-shadow:inset 0 0 0 1px rgba(10,132,255,.22)}
.pipe{display:flex;align-items:flex-end;gap:7px;flex:1}
.pipe .seg-b{flex:1;height:6px;border-radius:3px;background:rgba(255,255,255,.12)}
.pipe .seg-b.ok{background:linear-gradient(90deg,rgba(48,209,88,.65),rgba(48,209,88,.95));box-shadow:0 0 10px rgba(48,209,88,.45)}
.pipe .seg-b.run{background:linear-gradient(90deg,#0A84FF,#64D2FF);box-shadow:0 0 12px rgba(10,132,255,.8)}
.pipe .seg-b.bad{background:linear-gradient(90deg,rgba(255,69,58,.7),rgba(255,69,58,1));box-shadow:0 0 10px rgba(255,69,58,.5)}
.pipe .seg-b.off{background:rgba(255,255,255,.09)}
.plabels{display:flex;gap:7px;flex:1}
.plabels span{flex:1;font-size:9px;color:var(--ink4);letter-spacing:.02em}

/* expanded */
.steps{display:grid;gap:7px;padding:9px;border-radius:16px;background:rgba(0,0,0,.22);
  box-shadow:inset 0 1px 0 rgba(255,255,255,.05),inset 0 0 0 1px rgba(255,255,255,.05)}
.steps.c5{grid-template-columns:repeat(5,1fr)}
.steps.c4{grid-template-columns:repeat(4,1fr)}
.step{padding:8px 9px;border-radius:12px;background:rgba(255,255,255,.045);box-shadow:inset 0 0 0 1px rgba(255,255,255,.05);min-width:0}
.step .sl{display:flex;align-items:center;gap:5px;font-size:11px;font-weight:600;color:var(--ink2);white-space:nowrap}
.step .sl .st{margin-left:auto;font-family:var(--mono);font-size:9.5px;font-weight:400;color:rgba(218,230,255,.45)}
.step .sd{font-size:10px;color:rgba(226,235,255,.46);line-height:1.42;margin-top:4px;height:28px;overflow:hidden}

.sdot{width:5px;height:5px;border-radius:50%;flex:none;background:#30D158;box-shadow:0 0 7px rgba(48,209,88,.8)}
.sdot.run{background:#64D2FF;box-shadow:0 0 8px rgba(100,210,255,.9)}
.sdot.bad{background:#FF453A;box-shadow:0 0 8px rgba(255,69,58,.9)}
.sdot.off{background:rgba(255,255,255,.25);box-shadow:none}
.note{font-size:10.5px;color:var(--ink3);line-height:1.5;padding-left:10px;border-left:2px solid rgba(10,132,255,.45)}

/* side rail */
.rt{font-size:10px;letter-spacing:.09em;color:var(--ink4);font-weight:600}
.rh{display:flex;align-items:center;justify-content:space-between;margin-bottom:12px}
.rh h3{font-size:12.5px;font-weight:650;letter-spacing:.01em}
.spark{display:flex;align-items:flex-end;gap:6px;height:52px}
.spark i{position:relative}
.sparkx{display:flex;gap:6px;margin-top:9px}
.sparkx span{flex:1;text-align:center;font-size:9px;color:rgba(220,232,255,.34)}
.spark i{flex:1;border-radius:3px 3px 2px 2px;background:linear-gradient(180deg,rgba(100,210,255,.95),rgba(10,132,255,.35))}
.spark i.now{background:linear-gradient(180deg,#fff,rgba(160,220,255,.6));box-shadow:0 0 14px rgba(140,210,255,.8)}
.envrow{display:flex;align-items:center;gap:8px;padding:7px 0;border-top:1px solid rgba(255,255,255,.06)}
.envrow:first-of-type{border-top:0}
.rule{display:flex;gap:9px;padding:8px 0;border-top:1px solid rgba(255,255,255,.06)}
.rule:first-of-type{border-top:0}
.rule .idx{font-family:var(--mono);font-size:10px;color:#7FB8FF;font-weight:700;padding-top:1px}
.rule b{font-size:11px;font-weight:600;color:var(--ink2);display:block}
.rule p{font-size:10px;color:var(--ink4);line-height:1.45;margin-top:3px}

/* deploy */
.target{padding:16px 18px 15px}
.kv{display:grid;grid-template-columns:repeat(4,1fr);gap:8px;margin-top:12px}
.kv .k{font-size:9px;color:var(--ink4);letter-spacing:.04em}
.kv .v{font-size:10.5px;color:var(--ink2);font-family:var(--mono);margin-top:3px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.scope{display:flex;align-items:center;gap:8px;margin-top:12px}
.sc{display:flex;align-items:center;gap:7px;height:30px;padding:0 11px 0 9px;border-radius:10px;font-size:11px;font-weight:600;
  color:var(--ink2);background:rgba(255,255,255,.05);box-shadow:inset 0 0 0 1px rgba(255,255,255,.075)}
.sc .bx{width:14px;height:14px;border-radius:4.5px;display:grid;place-items:center;background:rgba(255,255,255,.10);
  box-shadow:inset 0 0 0 1px rgba(255,255,255,.14);color:transparent}
.sc.on{color:#fff;background:rgba(10,132,255,.16);box-shadow:inset 0 0 0 1px rgba(10,132,255,.34)}
.sc.on .bx{background:linear-gradient(180deg,#5CB4FF,#0A6BF0);color:#fff;box-shadow:0 4px 10px -2px rgba(10,132,255,.9)}
.skip{display:flex;align-items:center;gap:8px;margin-top:8px;padding:7px 10px;border-radius:10px;background:rgba(255,255,255,.03);box-shadow:inset 0 0 0 1px rgba(255,255,255,.05);font-size:10px;color:rgba(220,232,255,.45)}
.t145{font-size:15px}
.launch{display:flex;align-items:center;gap:10px;margin-top:13px;padding-top:13px;border-top:1px solid rgba(255,255,255,.08)}
.termp{border-radius:15px;padding:9px 13px;background:linear-gradient(180deg,rgba(3,6,15,.86),rgba(3,6,15,.62));
  box-shadow:inset 0 0 0 1px rgba(255,255,255,.07),inset 0 1px 0 rgba(255,255,255,.10);
  font-family:var(--mono);font-size:9.5px;line-height:1.62;color:rgba(226,235,255,.6)}
.termp .p{color:#64D2FF}.termp .e{color:#FF8A82}.termp .o{color:#7BE8A5}.termp .d{color:rgba(226,235,255,.32)}
.ring{width:66px;height:66px;border-radius:50%;display:grid;place-items:center;position:relative;
  background:conic-gradient(var(--c) calc(var(--p) * 1%), rgba(255,255,255,.10) 0)}
.ring::after{content:"";position:absolute;inset:5px;border-radius:50%;background:rgba(11,15,30,.92);
  box-shadow:inset 0 0 0 1px rgba(255,255,255,.06)}
.ring b{position:relative;z-index:2;font-size:13px;font-weight:650;font-variant-numeric:tabular-nums}
.ring b i{font-size:8.5px;font-style:normal;opacity:.6;margin-left:1px}
"""

def shell(active, title, sub, body, actions):
    nav = [
        ("grid", "总览", "", None),
        ("server", "服务清单", "5", None),
        ("topology", "依赖拓扑", "", None),
        ("pool", "模型池", "", ["线路与资源包", "消耗分析"]),
        ("logs", "日志中心", "", None),
        ("rocket", "发布流水", "", "releases"),
        ("deploy", "一键上线", "", "deploy"),
        ("bell", "事件与告警", "2", None),
        ("settings", "平台设置", "", None),
    ]
    nav_html = []
    for ic, label, badge, extra in nav:
        key = extra if isinstance(extra, str) else None
        is_active = (key == active)
        cls = "nav-item active" if is_active else "nav-item"
        b = ""
        if badge:
            hot = " hot" if label == "事件与告警" else ""
            b = f'<span class="nav-badge{hot}">{badge}</span>'
        nav_html.append(f'<div class="{cls}">{icon(ic, 16)}<span>{label}</span>{b}</div>')
        if isinstance(extra, list):
            subs = "".join(f"<span>{s}</span>" for s in extra)
            nav_html.append(f'<div class="nav-sub">{subs}</div>')
    nav_html = "".join(nav_html)

    return f"""<!DOCTYPE html>
<html lang="zh-CN" data-canvas-width="1440" data-canvas-height="960" style="width:1440px;height:960px;">
<head>
<meta charset="UTF-8">
<title>{title} · LinguaOps Liquid Glass</title>
<style>{CSS}</style>
</head>
<body style="width:1440px;height:960px;">
<main data-canvas-root style="width:1440px;height:960px;">
  <div class="canvas">
    <div class="blob b1" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b2" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b3" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b4" data-canvas-decoration="true" aria-hidden="true"></div>
    <div class="streak" data-canvas-decoration="true" aria-hidden="true"></div><div class="streak s2" data-canvas-decoration="true" aria-hidden="true"></div><div class="streak s3" data-canvas-decoration="true" aria-hidden="true"></div>

    <div class="app">
      <aside class="rail">
        <div class="brand">
          <div class="brand-mark">L</div>
          <div class="col">
            <span class="brand-name">LinguaOps</span>
            <span class="brand-sub">外语学习宝典 · 服务治理台</span>
          </div>
        </div>
        <nav class="nav">{nav_html}</nav>
        <div class="rail-foot">
          <div class="rail-status"><span class="dot"></span>实时通道已连接 · 3 个服务在线</div>
          <div class="rail-host">47.238.249.169 · v0.4.2</div>
        </div>
      </aside>

      <div class="main">
        <header class="topbar">
          <div class="titles"><h1>{title}</h1><p>{sub}</p></div>
          <div class="top-actions">{actions}</div>
        </header>
        <div class="content">
          {body}
        </div>
      </div>
    </div>
  </div>
  <div data-canvas-bottom-safe-area="40" style="height:40px;margin-top:920px;"></div>
</main>
</body>
</html>"""


def top_actions(primary):
    return (f'<div class="search">{icon("search",14)}<span>搜索服务 / 版本 / commit</span><span class="kbd">⌘K</span></div>'
            f'<div class="live"><span class="live-dot"></span>实时</div>'
            f'<button class="btn icon" aria-label="刷新">{icon("refresh",15)}</button>'
            f'<button class="btn icon" aria-label="终端">{icon("terminal",15)}</button>'
            + primary
            + '<div class="avatar">Z</div>')


RELEASES_BODY = r"""
<div class="col-main">
  <div class="card statbar">
    <div class="stat"><div class="lbl">发布记录</div><div class="num">6</div></div>
    <div class="stat" style="margin-left:18px"><div class="lbl">成功</div><div class="num" style="color:#7BF0A3">3</div></div>
    <div class="stat" style="margin-left:18px"><div class="lbl">进行中</div><div class="num" style="color:#8FCBFF">1</div></div>
    <div class="stat" style="margin-left:18px"><div class="lbl">失败 / 回滚</div><div class="num" style="color:#FFB4AE">2</div></div>
    <div class="spacer"></div>
    <div class="seg">
      <div class="s on">全部<span class="n">6</span></div>
      <div class="s">进行中<span class="n">1</span></div>
      <div class="s">成功<span class="n">3</span></div>
      <div class="s">异常<span class="n">2</span></div>
    </div>
  </div>

  <!-- running -->
  <div class="rl running">
    <div class="row g10">
      <div class="tile run">ICON_RUN</div>
      <div class="col" style="min-width:0">
        <div class="row g8">
          <span class="nm">统一 API 网关</span>
          <span class="chip blue">prod</span>
          <span class="ver">v3.8.2</span>
          <span class="t10 faint mono">从 v3.8.1</span>
        </div>
        <div class="t10 muted" style="margin-top:4px">rel-20261210-131502-11 · 7ac91f0 · 赵星 · 13:15:02 · 2 分钟前</div>
      </div>
      <div class="spacer"></div>
      <div class="pill run"><span class="pd"></span>灰度 3/5</div>
      <button class="btn sm ghost">实时日志</button>
    </div>
    <div class="row g10" style="margin-top:12px">
      <div class="pipe" style="max-width:430px">
        <div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b run"></div>
        <div class="seg-b off"></div><div class="seg-b off"></div>
      </div>
      <div class="t10 muted mono" style="white-space:nowrap">P95 128ms · 错误率 0.08%</div>
      <div class="spacer"></div>
      <div class="t10 faint" style="white-space:nowrap">剩余 01:40</div>
    </div>
  </div>

  <!-- expanded success -->
  <div class="rl open">
    <div class="row g10">
      <div class="tile ok">ICON_OK</div>
      <div class="col" style="min-width:0">
        <div class="row g8">
          <span class="nm">外语宝典主服务</span>
          <span class="chip">prod</span>
          <span class="ver">v1.0.1</span>
          <span class="t10 faint mono">从 v1.0.0</span>
        </div>
        <div class="t10 muted" style="margin-top:4px">rel-20261210-112007-45 · 07d45d4 · 架构师 · 11:20:07 · 今日 11:20</div>
      </div>
      <div class="spacer"></div>
      <div class="pill ok"><span class="pd"></span>发布成功 · 29.8s</div>
      <button class="btn sm">回滚</button>
      <button class="btn icon sm" aria-label="收起">ICON_CHEV</button>
    </div>

    <div class="row g8" style="margin-top:12px">
      <div class="pipe">
        <div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div>
      </div>
    </div>

    <div class="steps c5" style="margin-top:12px">
      <div class="step"><div class="sl"><span class="sdot"></span>构建镜像<span class="st">5.5s</span></div><div class="sd">sha-5967e2 → lingua/waiyu-api:v1.0.1</div></div>
      <div class="step"><div class="sl"><span class="sdot"></span>单元测试<span class="st">4.9s</span></div><div class="sd">92 passed · 0 failed</div></div>
      <div class="step"><div class="sl"><span class="sdot"></span>灰度 10%<span class="st">9.2s</span></div><div class="sd">P95 126ms · 错误率 0.10%</div></div>
      <div class="step"><div class="sl"><span class="sdot"></span>全量发布<span class="st">6.6s</span></div><div class="sd">5/5 实例已更新</div></div>
      <div class="step"><div class="sl"><span class="sdot"></span>健康校验<span class="st">3.6s</span></div><div class="sd">探针通过，依赖连通正常</div></div>
    </div>

    <div class="row g10" style="margin-top:11px">
      <div class="note" style="flex:1">变更说明：切换 BFF 限流策略，补齐幂等键，默认超时 30s → 20s。</div>
      <span class="t10 faint">审计已记录</span>
    </div>
  </div>

  <!-- rolled back -->
  <div class="rl">
    <div class="row g10">
      <div class="tile warn">ICON_WARN</div>
      <div class="col" style="min-width:0">
        <div class="row g8">
          <span class="nm">Edge Neural 语音合成</span>
          <span class="chip">prod</span>
          <span class="ver">v7.3.2</span>
          <span class="t10 faint mono">从 v7.3.1</span>
        </div>
        <div class="t10 muted" style="margin-top:4px">rel-20261122-205522-26 · 2f8c1ad · 架构师 · 11-22 20:55 · 演练后回滚</div>
      </div>
      <div class="spacer"></div>
      <div class="pill warn"><span class="pd"></span>已回滚 · 32.1s</div>
      <button class="btn sm ghost">查看</button>
    </div>
    <div class="row g10" style="margin-top:11px">
      <div class="pipe" style="max-width:430px">
        <div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div>
      </div>
      <div class="t10 faint" style="color:#FFC46B">回滚至 v7.3.1 · 编排状态机演练完成</div>
    </div>
  </div>

  <!-- success compact -->
  <div class="rl">
    <div class="row g10">
      <div class="tile ok">ICON_OK</div>
      <div class="col" style="min-width:0">
        <div class="row g8">
          <span class="nm">AI 口语陪练模型</span>
          <span class="chip">prod</span>
          <span class="ver">v3.8.2</span>
        </div>
        <div class="t10 muted" style="margin-top:4px">rel-20261122-170644-58 · 9b31ee7 · 陈一鸣 · 11-22 17:06 · vLLM 0.9 连续批处理</div>
      </div>
      <div class="spacer"></div>
      <div class="pill ok"><span class="pd"></span>发布成功 · 8m43s</div>
      <button class="btn sm ghost">步骤</button>
    </div>
    <div class="row g10" style="margin-top:11px">
      <div class="pipe" style="max-width:430px">
        <div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div>
      </div>
      <div class="t10 faint">TTFT −18% · 5/5 实例</div>
    </div>
  </div>

  <!-- failed -->
  <div class="rl">
    <div class="row g10">
      <div class="tile crit">ICON_X</div>
      <div class="col" style="min-width:0">
        <div class="row g8">
          <span class="nm">流式识别引擎</span>
          <span class="chip">prod</span>
          <span class="ver">v3.8.1</span>
          <span class="t10 faint mono">从 v3.8.0</span>
        </div>
        <div class="t10 muted" style="margin-top:4px">rel-20261121-180644-31 · 5c0be42 · 林可 · 11-21 18:06 · 流式分片调优</div>
      </div>
      <div class="spacer"></div>
      <div class="pill crit"><span class="pd"></span>灰度失败 · 自动回滚</div>
      <button class="btn sm ghost">步骤</button>
    </div>
    <div class="row g10" style="margin-top:11px">
      <div class="pipe" style="max-width:470px">
        <div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b bad"></div>
        <div class="seg-b off"></div><div class="seg-b off"></div>
      </div>
      <div class="t10 faint" style="color:#FF9A93">灰度 RTF 1.42 &gt; 阈值 1.25 · 已回滚至 v3.8.0</div>
    </div>
  </div>

  <div class="row" style="padding:2px 6px">
    <span class="t10 faint">已展示最近 5 条发布 · 共 40 条记录</span>
    <div class="spacer"></div>
    <span class="t10" style="color:#8FCBFF">查看全部</span>
  </div>
</div>

<div class="col-side">
  <div class="card">
    <div class="rh"><h3>近 7 日发布</h3><span class="t10 faint">共 12 次</span></div>
    <div class="spark">
      <i style="height:34%"></i><i style="height:52%"></i><i style="height:40%"></i><i style="height:76%"></i>
      <i style="height:58%"></i><i style="height:88%"></i><i class="now" style="height:64%"></i>
    </div>
    <div class="sparkx"><span>12/04</span><span>05</span><span>06</span><span>07</span><span>08</span><span>09</span><span>今天</span></div>
    <div class="row" style="margin-top:14px;gap:0">
      <div class="stat" style="padding-left:0;border:0">
        <div class="lbl">成功率</div><div class="num" style="font-size:17px;color:#7BF0A3">96.4<i style="font-size:10px;font-style:normal;opacity:.7">%</i></div>
      </div>
      <div class="stat" style="margin-left:18px">
        <div class="lbl">平均耗时</div><div class="num" style="font-size:17px">4m12<i style="font-size:10px;font-style:normal;opacity:.7">s</i></div>
      </div>
      <div class="stat" style="margin-left:18px">
        <div class="lbl">回滚</div><div class="num" style="font-size:17px;color:#FFC46B">2</div>
      </div>
    </div>
  </div>

  <div class="card">
    <div class="rh"><h3>环境矩阵</h3><span class="t10 faint">当前版本</span></div>
    <div class="envrow">
      <span class="dot" style="background:#30D158"></span>
      <span class="t115" style="width:52px;color:var(--ink2)">prod</span>
      <span class="t105 mono muted">v1.0.1</span>
      <div class="spacer"></div>
      <span class="t10 faint">11:20 上线</span>
    </div>
    <div class="envrow">
      <span class="dot" style="background:#64D2FF"></span>
      <span class="t115" style="width:52px;color:var(--ink2)">staging</span>
      <span class="t105 mono muted">v1.0.2-rc1</span>
      <div class="spacer"></div>
      <span class="t10 faint">可发布</span>
    </div>
    <div class="envrow">
      <span class="dot" style="background:rgba(255,255,255,.3)"></span>
      <span class="t115" style="width:52px;color:var(--ink2)">dev</span>
      <span class="t105 mono muted">v1.0.2-dev</span>
      <div class="spacer"></div>
      <span class="t10 faint">本地</span>
    </div>
  </div>

  <div class="card">
    <div class="rh"><h3>发布纪律</h3><span class="t10 faint">团队约定</span></div>
    <div class="rule"><span class="idx">01</span><div><b>灰度必过</b><p>灰度 10% 观察错误率与 P95 延迟，任一超标自动中止。</p></div></div>
    <div class="rule"><span class="idx">02</span><div><b>健康校验后置</b><p>全量发布后触发探针与依赖连通性校验，失败自动回滚。</p></div></div>
    <div class="rule"><span class="idx">03</span><div><b>版本可追溯</b><p>每次发布绑定 commit、发布人与变更说明，回滚留审计。</p></div></div>
  </div>

  <div class="card">
    <div class="rh"><h3>最近回滚</h3><span class="t10 faint">30 天 · 2 次</span></div>
    <div class="envrow" style="align-items:flex-start;padding:6px 0">
      <span class="dot" style="background:#FF9F0A;box-shadow:0 0 9px rgba(255,159,10,.9);margin-top:5px"></span>
      <div style="min-width:0">
        <div class="row g8"><span class="t105 w600">Edge Neural 语音合成</span><span class="t10 faint mono">v7.3.2 → v7.3.1</span></div>
        <div class="t10 faint" style="margin-top:2px">11-22 20:55 · 编排演练后回滚</div>
      </div>
    </div>
    <div class="envrow" style="align-items:flex-start;border:0;padding:6px 0">
      <span class="dot" style="background:#FF453A;box-shadow:0 0 9px rgba(255,69,58,.9);margin-top:5px"></span>
      <div style="min-width:0">
        <div class="row g8"><span class="t105 w600">流式识别引擎</span><span class="t10 faint mono">v3.8.1 → v3.8.0</span></div>
        <div class="t10 faint" style="margin-top:2px">11-21 18:06 · 灰度 RTF 超标自动回滚</div>
      </div>
    </div>
  </div>
</div>
"""


DEPLOY_BODY = r"""
<div class="col-main">
  <div class="card target hero">
    <div class="row g10">
      <div class="tile run">ICON_SERVER</div>
      <div class="col">
        <div class="row g8">
          <span class="t145 w650">阿里云香港 ECS</span>
          <span class="chip">aliyun-hk</span>
          <span class="chip green">HTTPS</span>
          <span class="chip orange">生产</span>
        </div>
        <div class="t105 muted mono" style="margin-top:5px">root@47.238.249.169:22 · /opt/waiyu-baodian · main</div>
      </div>
      <div class="spacer"></div>
      <div class="pill ok"><span class="pd"></span>SSH 已连通 · 38ms</div>
      <button class="btn icon" aria-label="更多">ICON_MORE</button>
    </div>

    <div class="kv">
      <div><div class="k">试用到期</div><div class="v">2027-03-10</div></div>
      <div><div class="k">访问域名</div><div class="v">langui.com</div></div>
      <div><div class="k">运行环境</div><div class="v">Linux 5.15 · Node 24.24</div></div>
      <div><div class="k">磁盘占用</div><div class="v">3.9G / 40G · 11%</div></div>
    </div>

    <div class="scope">
      <div class="sc on"><span class="bx">ICON_CHECK_S</span>代码</div>
      <div class="sc on"><span class="bx">ICON_CHECK_S</span>SDK</div>
      <div class="sc on"><span class="bx">ICON_CHECK_S</span>数据</div>
      <div class="sc on"><span class="bx">ICON_CHECK_S</span>配置</div>
      <span class="t10 faint" style="margin-left:4px">首次上线全选；日常更新只选「代码」</span>
    </div>

    <div class="launch">
      <div class="ifield" style="width:180px">ICON_GIT<span class="ph">版本号（可选）</span></div>
      <div class="row g8"><span class="switch on"><i></i></span><span class="t10" style="color:#9FD2FF">真实上线</span></div>
      <div class="spacer"></div>
      <span class="t10 faint">8 个阶段 · 预计 3m10s</span>
      <button class="btn primary" style="height:36px;padding:0 18px">ICON_ROCKET 一键上线</button>
    </div>
  </div>

  <div class="row" style="padding:2px 4px 0">
    <h3 class="t125 w650">上线记录</h3>
    <span class="t10 faint" style="margin-left:8px">每一步的真实命令输出可展开查看</span>
    <div class="spacer"></div>
    <span class="t10 faint">近 40 条</span>
  </div>

  <!-- success compact -->
  <div class="rl">
    <div class="row g10">
      <div class="tile ok">ICON_OK</div>
      <div class="col" style="min-width:0">
        <div class="row g8">
          <span class="nm">首次全量上线</span>
          <span class="ver">20261210-121657</span>
          <span class="chip">代码 + SDK + 数据 + 配置</span>
        </div>
        <div class="t10 muted" style="margin-top:4px">dep-20261210-121657-66 · 架构师 · 12:16:57 · 用时 3m01s · 修复 git 属主后重试</div>
      </div>
      <div class="spacer"></div>
      <div class="pill ok"><span class="pd"></span>上线成功</div>
      <button class="btn sm ghost">详情</button>
    </div>
    <div class="row g10" style="margin-top:11px">
      <div class="pipe" style="max-width:470px">
        <div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div>
        <div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b ok"></div>
      </div>
      <div class="t10 faint">8/8 阶段 · 健康检查通过</div>
    </div>
  </div>

  <!-- failed expanded -->
  <div class="rl open">
    <div class="row g10">
      <div class="tile crit">ICON_X</div>
      <div class="col" style="min-width:0">
        <div class="row g8">
          <span class="nm">首次全量上线</span>
          <span class="ver">20261210-121601</span>
          <span class="chip">代码 + SDK + 数据 + 配置</span>
        </div>
        <div class="t10 muted" style="margin-top:4px">dep-20261210-121601-39 · 架构师 · 12:16:01 · 停止于「代码同步」· 补传部署脚本后重试</div>
      </div>
      <div class="spacer"></div>
      <div class="pill crit"><span class="pd"></span>上线失败 · 32.4s</div>
      <button class="btn sm ghost">收起</button>
    </div>

    <div class="steps c4" style="margin-top:12px">
      <div class="step"><div class="sl"><span class="sdot"></span>环境预检<span class="st">0.8s</span></div><div class="sd">Linux 5.15 · 40G 磁盘 11%</div></div>
      <div class="step"><div class="sl"><span class="sdot"></span>服务器环境准备<span class="st">0.9s</span></div><div class="sd">node v24.24.0 · npm 11.21.3</div></div>
      <div class="step"><div class="sl"><span class="sdot"></span>SDK 传输与构建<span class="st">29.8s</span></div><div class="sd">3 个 SDK dist 产物校验通过</div></div>
      <div class="step" style="background:rgba(255,69,58,.10);box-shadow:inset 0 0 0 1px rgba(255,69,58,.24)">
        <div class="sl" style="color:#FF9A93"><span class="sdot bad"></span>代码同步<span class="st" style="color:#FF9A93">0.8s</span></div><div class="sd" style="color:rgba(255,154,147,.8)">git 同步失败 · exit status 128</div>
      </div>
    </div>

    <div class="skip">
      <span class="sdot off"></span>
      <span>后续 4 个阶段未执行：生产配置下发 / 数据快照与迁移 / 依赖构建与服务重启 / 健康检查</span>
    </div>

    <div class="termp" style="margin-top:9px">
      <div><span class="p">$</span> git -C /opt/waiyu-baodian fetch --all --prune</div>
      <div class="e">fatal: detected dubious ownership in repository at '/opt/waiyu-baodian'</div>
      <div class="d">To add an exception for this directory, call:</div>
      <div class="d">    git config --global --add safe.directory /opt/waiyu-baodian</div>
      <div style="margin-top:2px"><span class="e">✗ 代码同步失败</span> <span class="d">· exit 128 · 已停止后续阶段 · 命令输出全部保留</span></div>
    </div>
  </div>

  <div class="row" style="padding:2px 6px">
    <span class="t10 faint">最近 3 次失败均停在「代码同步 / SDK 传输」· 修复后第 4 次全量成功</span>
    <div class="spacer"></div>
    <span class="t10" style="color:#8FCBFF">查看全部 40 条</span>
  </div>
</div>

<div class="col-side">
  <div class="card">
    <div class="rh"><h3>目标健康</h3><span class="t10 faint">12:16 采集</span></div>
    <div class="row" style="justify-content:space-between;padding:2px 2px 0">
      <div class="col" style="align-items:center;gap:7px">
        <div class="ring" style="--c:linear-gradient(180deg,#64D2FF,#0A84FF);--p:11"><b>11<i>%</i></b></div>
        <span class="t10 faint">磁盘</span>
      </div>
      <div class="col" style="align-items:center;gap:7px">
        <div class="ring" style="--c:linear-gradient(180deg,#7BF0A3,#30D158);--p:42"><b>42<i>%</i></b></div>
        <span class="t10 faint">内存</span>
      </div>
      <div class="col" style="align-items:center;gap:7px">
        <div class="ring" style="--c:linear-gradient(180deg,#FFD37A,#FF9F0A);--p:23"><b>23<i>%</i></b></div>
        <span class="t10 faint">CPU</span>
      </div>
    </div>
    <div style="margin-top:13px;border-top:1px solid rgba(255,255,255,.07);padding-top:9px">
      <div class="envrow" style="border:0;padding:4px 0"><span class="t10 faint" style="width:64px">内核</span><span class="t10 mono muted">Linux 5.15.0-204</span></div>
      <div class="envrow" style="border:0;padding:4px 0"><span class="t10 faint" style="width:64px">运行时</span><span class="t10 mono muted">Node 24.24.0 / npm 11.21</span></div>
      <div class="envrow" style="border:0;padding:4px 0"><span class="t10 faint" style="width:64px">进程</span><span class="t10 mono muted">waiyu-api · languageTV · tts</span></div>
    </div>
  </div>

  <div class="card">
    <div class="rh"><h3>上线纪律</h3><span class="t10 faint">可重复 · 可审计</span></div>
    <div class="rule"><span class="idx">01</span><div><b>四件套首次全选</b><p>SQLite 在线一致性快照，避免只拷 app.db 丢失 WAL。</p></div></div>
    <div class="rule"><span class="idx">02</span><div><b>SDK 逐个校验</b><p>dist 不入库，阶段内构建并校验 dist/*.cjs 产物存在。</p></div></div>
    <div class="rule"><span class="idx">03</span><div><b>单目标单任务</b><p>同一目标同时只允许一个进行中的上线任务。</p></div></div>
    <div class="rule"><span class="idx">04</span><div><b>先演练再执行</b><p>改配置后先跑演练，核对命令序列再真实下发。</p></div></div>
  </div>

  <div class="card tint-green">
    <div class="rh"><h3>最近一次成功</h3><span class="t10" style="color:#96EFB4">12:19:58</span></div>
    <div class="row g8"><span class="pill ok"><span class="pd"></span>3m01s</span><span class="t10 muted">8/8 阶段通过</span></div>
    <div class="t10 faint" style="margin-top:9px;line-height:1.55">健康检查 · HTTP 200 · 探针通过<br>事件已写入审计 deploy.succeeded</div>
  </div>
</div>
"""


def build():
    rel = (RELEASES_BODY
           .replace("ICON_RUN", icon("rocket", 19))
           .replace("ICON_OK", icon("check", 18))
           .replace("ICON_WARN", icon("refresh", 18))
           .replace("ICON_MORE", icon("more", 15))
           .replace("ICON_CHEV", icon("chevron", 14))
           .replace("ICON_SERVER", icon("server", 19))
           .replace("ICON_CHECK_S", icon("check", 10))
           .replace("ICON_GIT", icon("git", 14))
           .replace("ICON_X", icon("x", 17)))
    dep = (DEPLOY_BODY
           .replace("ICON_RUN", icon("rocket", 19))
           .replace("ICON_OK", icon("check", 18))
           .replace("ICON_WARN", icon("refresh", 18))
           .replace("ICON_MORE", icon("more", 15))
           .replace("ICON_CHEV", icon("chevron", 14))
           .replace("ICON_SERVER", icon("server", 19))
           .replace("ICON_CHECK_S", icon("check", 10))
           .replace("ICON_GIT", icon("git", 14))
           .replace("ICON_X", icon("x", 17))
           .replace("ICON_ROCKET", icon("rocket", 15)))

    pages = [
        ("01-releases.html", shell("releases", "发布流水", "从构建到健康校验的完整交付轨迹 · 外语学习宝典",
                                   rel, top_actions('<button class="btn primary">' + icon("plus", 14) + '发起发布</button>'))),
        ("02-deploy.html", shell("deploy", "一键上线", "代码 / SDK / 数据 / 配置四件套，经 SSH 推送到阿里云 ECS",
                                 dep, top_actions('<button class="btn">' + icon("settings", 14) + '部署目标</button>'))),
    ]
    for name, html in pages:
        with open(os.path.join(OUT, name), "w", encoding="utf-8") as f:
            f.write(html)
        print("written", name, len(html))


if __name__ == "__main__":
    build()
