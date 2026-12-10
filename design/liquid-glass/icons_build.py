# -*- coding: utf-8 -*-
"""生成 05-icons.html：手绘图标库总览"""
import os
import build
import light
from icons_hand import ICONS

CN = {
    "grid": ("总览", "四格 · 半径不等"),
    "server": ("服务清单", "双层机架 + 指示灯"),
    "topology": ("依赖拓扑", "三节点 + 弯曲连线"),
    "pool": ("模型池", "三层叠板"),
    "logs": ("日志中心", "折角纸 + 两行字"),
    "rocket": ("发布流水", "直立火箭 · 自绘轮廓"),
    "deploy": ("一键上线", "云 + 下行箭头"),
    "bell": ("事件与告警", "钟体 + 钟舌"),
    "settings": ("平台设置", "双滑轨 + 旋钮"),
    "search": ("搜索", "镜片 + 手绘手柄"),
    "refresh": ("刷新", "开口圆 + 实心箭头"),
    "plus": ("新增", "横竖各一笔"),
    "more": ("更多", "三点 · 半径微差"),
    "chevron": ("展开", "单笔折角"),
    "check": ("通过", "两段对勾"),
    "clock": ("耗时", "表盘 + 分针"),
    "play": ("运行", "圆角三角"),
    "shield": ("安全", "盾 + 对勾"),
    "cpu": ("算力", "芯片 + 八脚"),
    "disk": ("磁盘", "手绘圆柱"),
    "terminal": ("终端", "窗口 + 提示符"),
    "git": ("版本库", "三节点分支"),
    "lock": ("锁定", "锁体 + 锁梁"),
    "x": ("失败", "交叉两笔"),
}

ORDER = ["grid", "server", "topology", "pool", "logs", "rocket",
         "deploy", "bell", "settings", "search", "refresh", "plus",
         "more", "chevron", "check", "clock", "play", "shield",
         "cpu", "disk", "terminal", "git", "lock", "x"]

css = r"""
.head{position:relative;z-index:2;display:flex;align-items:flex-end;gap:16px;padding:30px 30px 18px}
.head h1{font-size:26px;font-weight:650;letter-spacing:-.4px;color:#0C1526}
.head p{font-size:11.5px;color:rgba(14,24,44,.52);margin-top:6px}
.grid{position:relative;z-index:2;display:grid;grid-template-columns:repeat(6,1fr);gap:12px;padding:0 30px}
.cell{position:relative;border-radius:18px;padding:13px 12px 12px;
  background:linear-gradient(180deg,rgba(255,255,255,.96),rgba(255,255,255,.76));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.055),0 14px 28px -26px rgba(23,48,96,.40)}
.cell::before{content:"";position:absolute;inset:0;border-radius:inherit;padding:1px;pointer-events:none;
  background:linear-gradient(150deg,#fff,rgba(255,255,255,.85) 26%,rgba(150,180,220,.22) 62%,rgba(115,160,225,.30));
  -webkit-mask:linear-gradient(#000 0 0) content-box,linear-gradient(#000 0 0);
  -webkit-mask-composite:xor;mask-composite:exclude}
.big{height:58px;display:flex;align-items:center;gap:12px;color:#0A6BF0}
.sizes{display:flex;align-items:center;gap:9px;margin-left:auto;color:rgba(14,24,44,.55)}
.cell b{display:block;font-size:11px;font-weight:600;color:#0C1526;margin-top:9px}
.cell span.cap{display:block;font-size:9.5px;color:rgba(14,24,44,.45);margin-top:2px;height:12px}
.cell code{display:block;font-family:var(--mono);font-size:9px;color:rgba(14,24,44,.4);margin-top:5px}
.note{position:relative;z-index:2;display:grid;grid-template-columns:repeat(3,1fr);gap:12px;padding:16px 30px 0}
.note div{display:flex;gap:10px;padding:11px 14px;border-radius:16px;background:rgba(255,255,255,.66);
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.06)}
.note b{font-family:var(--mono);font-size:10px;color:#0A6BF0;padding-top:1px}
.note p{font-size:10px;color:rgba(14,24,44,.58);line-height:1.55}
.note strong{display:block;font-size:11px;font-weight:600;color:#0C1526;margin-bottom:3px}
"""


def cell(k):
    name, desc = CN[k]
    return (f'<div class="cell"><div class="big">{build.icon(k, 46)}'
            f'<div class="sizes">{build.icon(k, 19)}{build.icon(k, 15)}{build.icon(k, 10)}</div></div>'
            f'<b>{name}</b><span class="cap">{desc}</span><code>{k}</code></div>')


body = f"""
<div class="head">
  <div>
    <h1>手绘图标库 · 24 × 24</h1>
    <p>全部路径逐笔自绘，未调用任何系统符号；统一 1.7 描边、圆头、边线极轻外弓</p>
  </div>
  <div class="spacer"></div>
  <span class="chip">24 枚 · 含 10px 适配</span>
  <span class="chip blue">Hand-drawn</span>
</div>

<div class="grid">
{''.join(cell(k) for k in ORDER)}
</div>

<div class="note">
  <div><b>01</b><p><strong>描边随尺寸走</strong>≥17px 用 1.7；14–16px 用 2.0；≤12px 用 2.3，保证 10px 下不糊。</p></div>
  <div><b>02</b><p><strong>不对称是刻意的</strong>四角半径 0.93–1.05 倍互相错开，边线中段外弓 0.3px，机械对齐一眼可辨。</p></div>
  <div><b>03</b><p><strong>轮廓即语义</strong>火箭直立、钟口带弓、齿轮换成滑轨——不复用系统符号的既有剪影。</p></div>
</div>
"""

DOC = """<!DOCTYPE html>
<html lang="zh-CN" data-canvas-width="1440" data-canvas-height="960" style="width:1440px;height:960px;">
<head><meta charset="UTF-8"><title>手绘图标库 · LinguaOps</title><style>__CSS__</style></head>
<body style="width:1440px;height:960px;">
<main data-canvas-root style="width:1440px;height:960px;">
  <div class="canvas">
    <div class="blob b1" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b2" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b3" data-canvas-decoration="true" aria-hidden="true"></div><div class="blob b4" data-canvas-decoration="true" aria-hidden="true"></div>
    <div class="streak" data-canvas-decoration="true" aria-hidden="true"></div><div class="streak s2" data-canvas-decoration="true" aria-hidden="true"></div><div class="streak s3" data-canvas-decoration="true" aria-hidden="true"></div>
    <div class="app">__BODY__</div>
  </div>
  <div data-canvas-bottom-safe-area="40" style="height:40px;margin-top:920px;"></div>
</main>
</body>
</html>"""

if __name__ == "__main__":
    html = DOC.replace("__CSS__", build.CSS + light.LIGHT_CSS + css).replace("__BODY__", body)
    p = os.path.join(build.OUT, "05-icons.html")
    open(p, "w", encoding="utf-8").write(html)
    print("written 05-icons.html", len(html))
