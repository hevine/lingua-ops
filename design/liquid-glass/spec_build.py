# -*- coding: utf-8 -*-
"""生成 03-spec.html（设计规范板），复用 build.py 的 CSS 与图标。"""
import os
import build

spec_css = r"""
/* ---------- spec sheet ---------- */
.spec-head{display:flex;align-items:flex-end;gap:16px;padding:28px 30px 18px}
.spec-head h1{font-size:27px;font-weight:650;letter-spacing:-.4px}
.spec-head p{font-size:11.5px;color:rgba(220,232,255,.45);margin-top:6px}
.spec-grid{display:grid;grid-template-columns:repeat(3,1fr);gap:14px;padding:0 30px 24px}
.spec-card{border-radius:22px;padding:15px 16px;position:relative;
  background:linear-gradient(180deg,rgba(255,255,255,.082),rgba(255,255,255,.028));
  box-shadow:inset 0 1px 0 rgba(255,255,255,.19),0 24px 48px -38px rgba(0,0,0,.95)}
.spec-card::before{content:"";position:absolute;inset:0;border-radius:inherit;padding:1px;pointer-events:none;
  background:linear-gradient(140deg,rgba(255,255,255,.5),rgba(255,255,255,.04) 26%,rgba(255,255,255,0) 55%,rgba(120,200,255,.2));
  -webkit-mask:linear-gradient(#000 0 0) content-box,linear-gradient(#000 0 0);-webkit-mask-composite:xor;mask-composite:exclude}
.spec-card h3{font-size:12.5px;font-weight:650;display:flex;align-items:center;gap:8px}
.spec-card h3 span{margin-left:auto;font-size:9.5px;font-weight:500;color:rgba(220,232,255,.36)}
.spec-card .body{margin-top:11px}
.sw{display:flex;align-items:center;gap:9px;padding:6px 0;border-top:1px solid rgba(255,255,255,.055)}
.sw:first-child{border-top:0}
.sw i{width:15px;height:15px;border-radius:5px;flex:none;box-shadow:inset 0 1px 0 rgba(255,255,255,.45)}
.sw b{font-size:10.5px;font-weight:600;width:42px}
.sw code{font-family:var(--mono);font-size:9.5px;color:rgba(220,232,255,.6);width:58px}
.sw span{font-size:9.5px;color:rgba(220,232,255,.42)}
.strip{height:60px;border-radius:13px;box-shadow:inset 0 1px 0 rgba(255,255,255,.22),inset 0 0 0 1px rgba(255,255,255,.10);
  background:
   radial-gradient(120px 80px at 6% 0%, rgba(10,132,255,.75), transparent 70%),
   radial-gradient(120px 80px at 96% 10%, rgba(191,90,242,.6), transparent 70%),
   radial-gradient(150px 90px at 70% 110%, rgba(100,210,255,.4), transparent 70%),
   linear-gradient(158deg,#06091a,#0a0e22 46%,#070a17)}
.tier{height:52px;border-radius:13px;display:flex;align-items:center;padding:0 12px;margin-top:7px;font-size:10px;color:rgba(240,245,255,.8)}
.tier b{font-weight:650;font-size:10.5px;margin-right:8px}
.tier em{margin-left:auto;font-style:normal;font-family:var(--mono);font-size:9px;color:rgba(220,232,255,.45)}
.t1{background:linear-gradient(180deg,rgba(255,255,255,.07),rgba(255,255,255,.015));box-shadow:inset 0 1px 0 rgba(255,255,255,.2),inset 0 0 0 1px rgba(255,255,255,.05)}
.t2{background:linear-gradient(180deg,rgba(255,255,255,.10),rgba(255,255,255,.035));box-shadow:inset 0 1px 0 rgba(255,255,255,.24),inset 0 0 0 1px rgba(255,255,255,.07),0 16px 30px -24px #000}
.t3{background:linear-gradient(180deg,rgba(255,255,255,.16),rgba(255,255,255,.06));box-shadow:inset 0 1px 0 rgba(255,255,255,.34),inset 0 0 0 1px rgba(255,255,255,.10),0 26px 44px -22px rgba(0,0,0,.95)}
.trow{display:flex;align-items:center;justify-content:space-between;gap:10px;padding:6px 0;border-top:1px solid rgba(255,255,255,.055);font-size:10px;color:rgba(228,236,255,.62)}
.trow:first-child{border-top:0}
.trow b{font-size:10.5px;font-weight:600;color:rgba(240,245,255,.88);white-space:nowrap}
.trow code{font-family:var(--mono);font-size:9.5px;color:#9FD2FF;text-align:right}
.radii{display:flex;gap:6px;flex-wrap:wrap;margin-top:2px}
.radii span{font-family:var(--mono);font-size:9.5px;padding:4px 8px;border-radius:8px;background:rgba(255,255,255,.06);
  box-shadow:inset 0 0 0 1px rgba(255,255,255,.08);color:rgba(235,242,255,.72)}
.cells{display:grid;grid-template-columns:1fr 1fr;gap:8px}
.cell{display:flex;flex-direction:column;gap:8px;align-items:flex-start;padding:9px 10px 10px;border-radius:13px;background:rgba(0,0,0,.20);box-shadow:inset 0 0 0 1px rgba(255,255,255,.05)}
.cell .cap{font-size:9px;color:rgba(220,232,255,.45);letter-spacing:.02em}
.anat{display:flex;gap:10px;margin-top:10px}
.anat>div{flex:1;display:flex;flex-direction:column;gap:6px;align-items:flex-start;min-width:0}
.anat .cap{font-size:9px;color:rgba(220,232,255,.42);line-height:1.45}
.curve{width:100%;height:30px}
.motion{display:flex;align-items:center;gap:8px;padding:8px 0;border-top:1px solid rgba(255,255,255,.055)}
.motion:first-child{border-top:0}
.motion b{font-size:10.5px;font-weight:600;width:70px;white-space:nowrap}
.motion .curve{flex:1}
.motion code{font-family:var(--mono);font-size:9px;color:rgba(159,210,255,.85);width:46px;text-align:right}
.eng p{font-size:10px;line-height:1.6;color:rgba(228,236,255,.6)}
.eng code{font-family:var(--mono);font-size:9.5px;color:#9FD2FF;background:rgba(10,132,255,.12);padding:1px 4px;border-radius:4px}
.note-strip{display:grid;grid-template-columns:repeat(3,1fr);gap:14px;padding:0 30px 14px}
.note-strip .n{display:flex;gap:10px;padding:12px 14px;border-radius:16px;background:rgba(255,255,255,.045);
  box-shadow:inset 0 1px 0 rgba(255,255,255,.14),inset 0 0 0 1px rgba(255,255,255,.05)}
.note-strip .n b{font-family:var(--mono);font-size:10px;color:#7FB8FF;padding-top:1px}
.note-strip .n p{font-size:10px;color:rgba(228,236,255,.58);line-height:1.5}
.note-strip .n p strong{display:block;font-size:11px;font-weight:600;color:rgba(245,248,255,.94);margin-bottom:3px}
"""

CHECK = build.icon("check", 10)

spec_body = r"""
<div class="spec-head">
  <div>
    <h1>Liquid Glass · 设计规范</h1>
    <p>iOS 27 流光玻璃 · LinguaOps 服务治理台 · 交付全栈实现的视觉基线（发布流水 / 一键上线）</p>
  </div>
  <div class="spacer"></div>
  <span class="chip">1440 × 900 画布</span>
  <span class="chip blue">v1.0 · 2026-12-10</span>
</div>

<div class="note-strip">
  <div class="n"><b>01</b><p><strong>结构沿用现有路由</strong>侧边栏 252 + 内容区 1148；页面 = 主列 728 + 洞察列 344，间距 20。</p></div>
  <div class="n"><b>02</b><p><strong>文案取自真实数据</strong>发布记录、阶段耗时、失败命令输出均来自运行中的 8787 实例。</p></div>
  <div class="n"><b>03</b><p><strong>Token 可直接落地</strong>颜色、圆角、模糊、投影以变量给出，组件按标注尺寸实现即可还原。</p></div>
</div>

<div class="spec-grid">
  <div class="col" style="gap:14px">
    <div class="spec-card">
      <h3>色彩系统<span>Color</span></h3>
      <div class="body">
        <div class="strip"></div>
        <div class="sw" style="margin-top:8px"><i style="background:#0A84FF"></i><b>主操作</b><code>#0A84FF</code><span>按钮 / 进行中</span></div>
        <div class="sw"><i style="background:#30D158"></i><b>成功</b><code>#30D158</code><span>上线成功 / 在线</span></div>
        <div class="sw"><i style="background:#FF9F0A"></i><b>警告</b><code>#FF9F0A</code><span>回滚 / 观察</span></div>
        <div class="sw"><i style="background:#FF453A"></i><b>失败</b><code>#FF453A</code><span>失败 / 告警</span></div>
        <div class="sw"><i style="background:#BF5AF2"></i><b>强调</b><code>#BF5AF2</code><span>品牌 / 次级高亮</span></div>
        <div class="sw"><i style="background:#64D2FF"></i><b>数据</b><code>#64D2FF</code><span>图表 / 链接</span></div>
        <div class="trow" style="margin-top:6px"><span>文字主 / 次 / 弱</span><code>100% · 62% · 40% 白</code></div>
      </div>
    </div>

    <div class="spec-card">
      <h3>玻璃层级<span>Material</span></h3>
      <div class="body">
        <div class="tier t1"><b>T1</b>侧边栏 / 顶栏<em>blur 30 · 白 6%</em></div>
        <div class="tier t2"><b>T2</b>内容卡片<em>blur 18 · 白 9%</em></div>
        <div class="tier t3"><b>T3</b>浮层 / 弹窗<em>blur 36 · 白 14%</em></div>
        <div class="trow" style="margin-top:8px"><span>内高光</span><code>inset 0 1px 白 20%</code></div>
        <div class="trow"><span>玻璃描边</span><code>1px 渐变 + mask xor</code></div>
        <div class="trow"><span>投影</span><code>0 26px 54px −38px #000</code></div>
      </div>
    </div>
  </div>

  <div class="col" style="gap:14px">
    <div class="spec-card">
      <h3>字体层级<span>Type · PingFang SC / SF Pro</span></h3>
      <div class="body">
        <div class="trow"><b>页面标题</b><span>25 / 640 · −0.3 字距</span></div>
        <div class="trow"><b>页面副标题</b><span>12 / 400 · 白 40%</span></div>
        <div class="trow"><b>卡片标题</b><span>13 / 650</span></div>
        <div class="trow"><b>行标题</b><span>14 / 650</span></div>
        <div class="trow"><b>元信息</b><span>10.5 / 400 · 白 62%</span></div>
        <div class="trow"><b>命令与版本号</b><code>SF Mono 9.5–12</code></div>
        <div class="trow"><span>数字</span><code>tabular-nums</code></div>
      </div>
    </div>

    <div class="spec-card">
      <h3>圆角与间距<span>Radius · 4pt 基准</span></h3>
      <div class="body">
        <div class="radii"><span>30 窗口</span><span>24 卡片</span><span>20 行</span><span>14 内块</span><span>999 胶囊</span></div>
        <div class="trow" style="margin-top:9px"><span>卡片内边距</span><code>16 / 18</code></div>
        <div class="trow"><span>卡片间距</span><code>12 列表 · 14 栏</code></div>
        <div class="trow"><span>内容边距</span><code>顶栏 88 · 左右 28</code></div>
      </div>
    </div>

    <div class="spec-card">
      <h3>组件解剖<span>Components</span></h3>
      <div class="body">
        <div class="cells">
          <div class="cell"><span class="cap">主按钮 · 胶囊 34</span><button class="btn primary" style="pointer-events:none;height:30px;padding:0 12px;font-size:11px">一键上线</button></div>
          <div class="cell"><span class="cap">状态胶囊 · 24</span><div class="pill ok"><span class="pd"></span>上线成功</div></div>
          <div class="cell"><span class="cap">范围勾选 · 30</span><div class="sc on"><span class="bx">__CHECK__</span>代码</div></div>
          <div class="cell"><span class="cap">阶段条 · 6 / 间距 7</span><div class="pipe" style="width:100%"><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b run"></div><div class="seg-b off"></div></div></div>
        </div>
      </div>
    </div>
  </div>

  <div class="col" style="gap:14px">
    <div class="spec-card">
      <h3>状态语义<span>Status</span></h3>
      <div class="body">
        <div class="row" style="flex-wrap:wrap;gap:6px">
          <div class="pill ok"><span class="pd"></span>发布成功</div>
          <div class="pill run"><span class="pd"></span>灰度 3/5</div>
          <div class="pill warn"><span class="pd"></span>已回滚</div>
        </div>
        <div class="row" style="flex-wrap:wrap;gap:6px;margin-top:6px">
          <div class="pill crit"><span class="pd"></span>上线失败</div>
          <div class="pill idle"><span class="pd"></span>排队中</div>
        </div>
        <div class="trow" style="margin-top:10px"><span>状态点 6px + 同色发光</span><code>0 0 8px</code></div>
        <div class="trow"><span>行内节奏</span><code>状态 → 时长 → 操作</code></div>
        <div class="trow"><span>失败行</span><code>红条 + 红底阶段</code></div>
      </div>
    </div>

    <div class="spec-card">
      <h3>动效<span>Motion</span></h3>
      <div class="body">
        <div class="motion"><b>卡片抬升</b><svg class="curve" viewBox="0 0 100 30" preserveAspectRatio="none"><path d="M0 26 C 30 26, 34 2, 100 2" fill="none" stroke="#64D2FF" stroke-width="1.4"/></svg><code>220ms</code></div>
        <div class="motion"><b>状态点脉冲</b><svg class="curve" viewBox="0 0 100 30" preserveAspectRatio="none"><path d="M0 15 Q 12 2, 25 15 T 50 15 T 75 15 T 100 15" fill="none" stroke="#30D158" stroke-width="1.4" opacity=".85"/></svg><code>1.8s</code></div>
        <div class="motion"><b>光带扫过</b><svg class="curve" viewBox="0 0 100 30" preserveAspectRatio="none"><path d="M0 22 C 40 4, 60 4, 100 22" fill="none" stroke="#BF5AF2" stroke-width="1.4" opacity=".8"/></svg><code>3.2s</code></div>
        <div class="trow" style="margin-top:8px"><span>缓动</span><code>cubic-bezier(.34,1.4,.64,1)</code></div>
        <div class="trow"><span>按压</span><code>scale .97 · 120ms</code></div>
      </div>
    </div>

    <div class="spec-card">
      <h3>工程落地<span>Handoff</span></h3>
      <div class="body eng">
        <p>· 玻璃层用 <code>backdrop-filter: blur(30px) saturate(155%)</code>，同屏 ≤ 3 层叠加。</p>
        <p style="margin-top:5px">· 不支持时降级为 <code>rgba(12,16,32,.92)</code>，保留描边与投影。</p>
        <p style="margin-top:5px">· 正文对比度 ≥ 4.5:1；10.5px 只用于元信息。</p>
        <p style="margin-top:5px">· 状态色同时配文字与形状，不单靠颜色区分。</p>
        <p style="margin-top:5px">· <code>prefers-reduced-motion</code> 下关闭脉冲与扫光。</p>
      </div>
    </div>
  </div>
</div>
""".replace("__CHECK__", CHECK)

spec_html = """<!DOCTYPE html>
<html lang="zh-CN" data-canvas-width="1440" data-canvas-height="960" style="width:1440px;height:960px;">
<head>
<meta charset="UTF-8">
<title>设计规范 · LinguaOps Liquid Glass</title>
<style>__CSS__</style>
</head>
<body style="width:1440px;height:960px;">
<main data-canvas-root style="width:1440px;height:960px;">
  <div class="canvas">
    <div class="blob b1" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b2" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b3" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b4" data-canvas-decoration="true" aria-hidden="true"></div>
    <div class="streak" data-canvas-decoration="true" aria-hidden="true"></div><div class="streak s2" data-canvas-decoration="true" aria-hidden="true"></div><div class="streak s3" data-canvas-decoration="true" aria-hidden="true"></div>
    <div class="app">
      __BODY__
    </div>
  </div>
  <div data-canvas-bottom-safe-area="40" style="height:40px;margin-top:920px;"></div>
</main>
</body>
</html>"""

out = (spec_html.replace("__CSS__", build.CSS + spec_css).replace("__BODY__", spec_body))
path = os.path.join(build.OUT, "03-spec.html")
open(path, "w", encoding="utf-8").write(out)
print("written 03-spec.html", len(out))
