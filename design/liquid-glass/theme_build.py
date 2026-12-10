# -*- coding: utf-8 -*-
"""生成 04-theme.html：暗色 / 浅色 Token 对照板（浅色形态）"""
import os
import build
import light

theme_css = r"""
.spec-head{position:relative;z-index:2;display:flex;align-items:flex-end;gap:16px;padding:30px 30px 16px}
.spec-head h1{font-size:26px;font-weight:650;letter-spacing:-.4px;color:#0C1526}
.spec-head p{font-size:11.5px;color:rgba(14,24,44,.52);margin-top:6px}
.sheet{position:relative;z-index:2;padding:0 30px;display:flex;flex-direction:column;gap:16px}
.tgrid{display:grid;grid-template-columns:1fr 1fr;gap:14px}
.zgrid{display:grid;grid-template-columns:1.05fr 1.25fr 1fr;gap:14px}
.tc{position:relative;border-radius:22px;padding:15px 16px;
  background:linear-gradient(180deg,rgba(255,255,255,.96),rgba(255,255,255,.78));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.05),0 18px 36px -30px rgba(23,48,96,.40)}
.tc::before{content:"";position:absolute;inset:0;border-radius:inherit;padding:1px;pointer-events:none;
  background:linear-gradient(150deg,#fff 0%,rgba(255,255,255,.9) 22%,rgba(150,180,220,.24) 60%,rgba(115,160,225,.36));
  -webkit-mask:linear-gradient(#000 0 0) content-box,linear-gradient(#000 0 0);
  -webkit-mask-composite:xor;mask-composite:exclude}
.tc h3{font-size:12.5px;font-weight:650;display:flex;align-items:center;gap:8px;color:#0C1526}
.tc h3 span{margin-left:auto;font-size:9.5px;font-weight:500;color:rgba(14,24,44,.38)}
.tc .body{margin-top:10px}
.tw{display:flex;align-items:center;gap:8px;padding:6.5px 0;border-top:1px solid rgba(20,44,92,.07);font-size:10.5px}
.tw:first-child{border-top:0}
.tw i{width:26px;height:14px;border-radius:4px;flex:none;
  background:linear-gradient(90deg,var(--d) 0 50%,var(--l) 50% 100%);
  box-shadow:inset 0 0 0 1px rgba(20,44,92,.12)}
.tw b{font-weight:600;width:58px;flex:none;color:rgba(14,24,44,.78);font-size:10.5px;white-space:nowrap}
.tw code{font-family:var(--mono);font-size:9.5px;color:rgba(14,24,44,.52);white-space:nowrap}
.tw .lt{color:#0A5FC8;width:158px;flex:none;text-align:right}
.tw .ar{color:rgba(14,24,44,.28);font-size:9px;margin-left:auto;margin-right:2px}
.tw.two b{width:44px}
.tier{position:relative;height:48px;border-radius:13px;display:flex;align-items:center;padding:0 12px;margin-top:7px;
  font-size:10px;color:rgba(14,24,44,.72)}
.tier b{font-weight:650;font-size:10.5px;margin-right:7px;color:#0C1526}
.tier em{margin-left:auto;font-style:normal;font-family:var(--mono);font-size:9px;color:rgba(14,24,44,.42)}
.stage{border-radius:16px;padding:2px 9px 9px;
  background:
   radial-gradient(170px 100px at 4% 0%, rgba(10,132,255,.34), transparent 70%),
   radial-gradient(160px 100px at 96% 6%, rgba(191,90,242,.26), transparent 72%),
   radial-gradient(190px 110px at 55% 112%, rgba(100,210,255,.28), transparent 72%),
   linear-gradient(158deg,#e7eefb,#f4f8fe 46%,#e2ecf9);
  box-shadow:inset 0 0 0 1px rgba(20,44,92,.05)}
.t1{background:linear-gradient(180deg,rgba(255,255,255,.72),rgba(246,250,255,.5));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.06);backdrop-filter:blur(30px)}
.t2{background:linear-gradient(180deg,rgba(255,255,255,.95),rgba(255,255,255,.74));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.06),0 12px 24px -20px rgba(23,48,96,.5)}
.t3{background:linear-gradient(180deg,#fff,rgba(255,255,255,.86));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.05),0 20px 38px -18px rgba(23,48,96,.42);backdrop-filter:blur(36px)}
.cells{display:grid;grid-template-columns:1fr 1fr;gap:8px}
.cell{display:flex;flex-direction:column;gap:7px;align-items:flex-start;padding:9px 10px 10px;border-radius:13px;
  background:rgba(20,44,92,.035);box-shadow:inset 0 0 0 1px rgba(20,44,92,.05)}
.cell .cap{font-size:9px;color:rgba(14,24,44,.45);letter-spacing:.02em}
.code{font-family:var(--mono);font-size:9.5px;line-height:1.75;color:rgba(14,24,44,.62);
  background:rgba(20,44,92,.04);border-radius:10px;padding:9px 11px;box-shadow:inset 0 0 0 1px rgba(20,44,92,.05)}
.code b{color:#0A5FC8;font-weight:600}
.code i{color:#127A3C;font-style:normal}
.eng p{font-size:10px;line-height:1.6;color:rgba(14,24,44,.58);margin-top:6px}
.eng p:first-child{margin-top:8px}
.eng code{font-family:var(--mono);font-size:9.5px;color:#0A5FC8;background:rgba(10,107,240,.07);padding:1px 4px;border-radius:4px}
.note-strip{display:grid;grid-template-columns:repeat(3,1fr);gap:14px}
.note-strip .n{display:flex;gap:10px;padding:11px 14px;border-radius:16px;background:rgba(255,255,255,.66);
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.06)}
.note-strip .n b{font-family:var(--mono);font-size:10px;color:#0A6BF0;padding-top:1px}
.note-strip .n p{font-size:10px;color:rgba(14,24,44,.58);line-height:1.5}
.note-strip .n p strong{display:block;font-size:11px;font-weight:600;color:#0C1526;margin-bottom:3px}
"""


def sw(name, dark, light_v, dark_bg, light_bg):
    return (f'<div class="tw two"><i style="--d:{dark_bg};--l:{light_bg}"></i><b>{name}</b>'
            f'<code>{dark}</code><span class="ar">→</span><code class="lt">{light_v}</code></div>')


BODY = r"""
<div class="spec-head">
  <div>
    <h1>浅色主题 · Token 对照</h1>
    <p>同一套结构，两套材质：切换只换变量，不改组件尺寸与布局</p>
  </div>
  <div class="spacer"></div>
  <span class="chip">1440 × 960 画布</span>
  <span class="chip blue">Light / Dark · 2026-12-10</span>
</div>

<div class="sheet">
  <div class="tgrid">
    <div class="tc">
      <h3>表面与文字<span>Surface</span></h3>
      <div class="body">
        <div class="tw"><i style="--d:#06091A;--l:#E9EEF9"></i><b>画布底</b><code>#06091A</code><span class="ar">→</span><code class="lt">#E9EEF9</code></div>
        <div class="tw"><i style="--d:#10152A;--l:#F7FAFF"></i><b>窗口玻璃</b><code>ink 60% + blur 30</code><span class="ar">→</span><code class="lt">white 74% + blur 34</code></div>
        <div class="tw"><i style="--d:#1A2038;--l:#FFFFFF"></i><b>卡片 T2</b><code>white 8.8% → 3.2%</code><span class="ar">→</span><code class="lt">white 95% → 74%</code></div>
        <div class="tw"><i style="--d:#232A44;--l:#FFFFFF"></i><b>浮层 T3</b><code>white 14%</code><span class="ar">→</span><code class="lt">white 100% → 86%</code></div>
        <div class="tw"><i style="--d:#3A4560;--l:#D7E2F4"></i><b>玻璃描边</b><code>white 55% → cyan 22%</code><span class="ar">→</span><code class="lt">#FFF → 冷灰 38%</code></div>
        <div class="tw"><i style="--d:#F7F9FF;--l:#0C1526"></i><b>文字主</b><code>#F7F9FF</code><span class="ar">→</span><code class="lt">#0C1526</code></div>
        <div class="tw"><i style="--d:#B9C4DA;--l:#39445E"></i><b>文字次</b><code>white 75%</code><span class="ar">→</span><code class="lt">ink 80%</code></div>
        <div class="tw"><i style="--d:#79839A;--l:#7C8699"></i><b>文字弱</b><code>white 34%</code><span class="ar">→</span><code class="lt">ink 40%</code></div>
        <div class="tw"><i style="--d:#2A3352;--l:#E3EAF5"></i><b>分割线</b><code>white 7%</code><span class="ar">→</span><code class="lt">ink 7%</code></div>
        <div class="tw"><i style="--d:#333C58;--l:#FFFFFF"></i><b>按钮面</b><code>white 17% → 6%</code><span class="ar">→</span><code class="lt">white 100% → 92%</code></div>
        <div class="tw"><i style="--d:#1E2438;--l:#FFFFFF"></i><b>输入框</b><code>white 5%</code><span class="ar">→</span><code class="lt">white 80%</code></div>
      </div>
    </div>

    <div class="tc">
      <h3>语义色<span>Semantic</span></h3>
      <div class="body">
        __SEMANTIC__
        <div class="code" style="margin-top:9px"><b>:root</b>{ --blue:#0A84FF; --green:#30D158; --red:#FF453A }<br>
<b>:root[data-theme=light]</b>{ <i>--blue:#0A6BF0</i>; <i>--green:#22A24C</i>; <i>--red:#D93A2E</i> }</div>
      </div>
    </div>
  </div>

  <div class="zgrid">
    <div class="tc">
      <h3>玻璃层级<span>Material · Light</span></h3>
      <div class="body">
        <div class="stage">
        <div class="tier t1"><b>T1</b>侧栏 / 顶栏<em>white 62% · blur 34</em></div>
        <div class="tier t2"><b>T2</b>内容卡片<em>white 95→74% · blur 20</em></div>
        <div class="tier t3"><b>T3</b>浮层 / 弹窗<em>white 100→86% · blur 36</em></div>
        </div>
        <div class="eng">
          <p>· 浅色下模糊要更重（34–36），否则卡片会糊成一片。</p>
          <p>· 投影换成冷调 <code>rgba(23,48,96,.42)</code>，永不使用纯黑。</p>
        </div>
      </div>
    </div>

    <div class="tc">
      <h3>组件浅色规格<span>Components</span></h3>
      <div class="body">
        <div class="cells">
          <div class="cell"><span class="cap">主按钮 · 胶囊 34</span><button class="btn primary" style="pointer-events:none;height:30px;padding:0 12px;font-size:11px">一键上线</button></div>
          <div class="cell"><span class="cap">状态胶囊 · 24</span><div class="pill ok"><span class="pd"></span>上线成功</div></div>
          <div class="cell"><span class="cap">范围勾选 · 30</span><div class="sc on" style="padding:0 11px 0 9px;height:28px;border-radius:10px;font-size:11px"><span class="bx">__CHECK__</span>代码</div></div>
          <div class="cell"><span class="cap">阶段条 · 6 / 间距 7</span><div class="pipe" style="width:100%"><div class="seg-b ok"></div><div class="seg-b ok"></div><div class="seg-b run"></div><div class="seg-b off"></div></div></div>
          <div class="cell"><span class="cap">版本号 · mono 12</span><div class="ver">v3.8.2</div></div>
          <div class="cell"><span class="cap">终端 · 保持深色</span><div class="termp" style="width:100%;padding:6px 9px;font-size:8.5px">$ git fetch --all<br><span class="e">fatal: dubious ownership</span></div></div>
        </div>
      </div>
    </div>

    <div class="tc">
      <h3>切换与降级<span>Handoff</span></h3>
      <div class="body">
        <div class="code"><b>:root</b>{ <b>--glass-2</b>:rgba(255,255,255,.088);
  <b>--ink</b>:#F7F9FF }
<b>:root[data-theme=light]</b>{ <i>--glass-2</i>:rgba(255,255,255,.95);
  <i>--ink</i>:#0C1526 }</div>
        <div class="eng">
          <p>· 组件不写死颜色，全部引用 <code>--glass-* / --ink-* / --blue</code> 等 12 个变量。</p>
          <p>· 根节点加 <code>color-scheme: light dark</code>，跟随系统 <code>prefers-color-scheme</code>。</p>
          <p>· <code>backdrop-filter</code> 失效时浅色降级为 <code>#F7FAFF</code> 实底，描边保留。</p>
          <p>· 文字对比度两套均 ≥ 4.5:1；语义色只换明度，不换色相。</p>
        </div>
      </div>
    </div>
  </div>

  <div class="note-strip">
    <div class="n"><b>01</b><p><strong>为什么要两套语义色</strong>#30D158 在白底上对比不足，压到 #22A24C 才可读；色相不变，状态记忆不乱。</p></div>
    <div class="n"><b>02</b><p><strong>玻璃靠高光，不靠白度</strong>浅色卡片几乎全白，层次来自 1px 顶边高光 + 底边冷灰描边 + 冷投影三层。</p></div>
    <div class="n"><b>03</b><p><strong>终端保持深色</strong>浅色界面里的深色终端是刻意留的锚点，也让 red/green 输出有足够对比。</p></div>
  </div>
</div>
"""

SEMANTIC = [
    ("主操作", "#0A84FF", "#0A6BF0", "#0A84FF", "#0A6BF0", "按钮 / 进行中"),
    ("成功", "#30D158", "#22A24C", "#30D158", "#22A24C", "上线成功 / 在线"),
    ("警告", "#FF9F0A", "#E08600", "#FF9F0A", "#E08600", "回滚 / 观察"),
    ("失败", "#FF453A", "#D93A2E", "#FF453A", "#D93A2E", "失败 / 告警"),
    ("强调", "#BF5AF2", "#8B3FD6", "#BF5AF2", "#8B3FD6", "品牌 / 次级高亮"),
    ("数据", "#64D2FF", "#0A84FF", "#64D2FF", "#0A84FF", "图表 / 链接"),
    ("蓝字·胶囊", "#9FD2FF", "#0A5FC8", "#9FD2FF", "#0A5FC8", "品牌 / 进行中"),
    ("红字·告警", "#FF9A93", "#C0271C", "#FF9A93", "#C0271C", "失败 / 回滚"),
]

sem_html = "".join(sw(n, d, l, db, lb) for n, d, l, db, lb, _ in SEMANTIC)

DOC = """<!DOCTYPE html>
<html lang="zh-CN" data-canvas-width="1440" data-canvas-height="960" style="width:1440px;height:960px;">
<head>
<meta charset="UTF-8">
<title>浅色主题 Token 对照 · LinguaOps Liquid Glass</title>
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

if __name__ == "__main__":
    body = BODY.replace("__SEMANTIC__", sem_html).replace("__CHECK__", build.icon("check", 10))
    html = DOC.replace("__CSS__", build.CSS + light.LIGHT_CSS + theme_css).replace("__BODY__", body)
    path = os.path.join(build.OUT, "04-theme.html")
    open(path, "w", encoding="utf-8").write(html)
    print("written 04-theme.html", len(html))
