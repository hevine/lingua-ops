# -*- coding: utf-8 -*-
"""LinguaOps · Liquid Glass 浅色版生成器（复用 build.py 的结构，追加 light 覆盖层）"""
import os
import build

OUT = build.OUT

LIGHT_CSS = r"""
/* ==================== LIGHT THEME ==================== */
:root{
  --blue:#0A6BF0; --cyan:#0A84FF; --green:#1B8F45; --orange:#B26A00; --red:#C82C22;
  --indigo:#4B49D6;
  --ink:#0C1526; --ink2:rgba(14,24,44,.80); --ink3:rgba(14,24,44,.56); --ink4:rgba(14,24,44,.40);
}
html,body{background:#e9eef9}

/* ---------- backdrop ---------- */
.canvas{background:
   radial-gradient(760px 520px at 6% 2%, rgba(10,132,255,.16), transparent 64%),
   radial-gradient(680px 520px at 96% 6%, rgba(191,90,242,.13), transparent 65%),
   radial-gradient(900px 640px at 72% 100%, rgba(100,210,255,.14), transparent 64%),
   radial-gradient(620px 460px at 22% 92%, rgba(255,55,95,.07), transparent 66%),
   linear-gradient(158deg,#eef3fc 0%,#f7f9fe 44%,#e8effa 100%)}
.blob{opacity:.5;filter:blur(104px)}
.b1{background:rgba(10,132,255,.30)}
.b2{background:rgba(191,90,242,.22)}
.b3{background:rgba(100,210,255,.26)}
.b4{background:rgba(255,55,95,.13)}
.streak{background:linear-gradient(90deg,transparent,rgba(255,255,255,.95),rgba(140,185,240,.45),transparent);opacity:.75}
.streak.s2{opacity:.5}
.streak.s3{opacity:.35}

/* ---------- window ---------- */
.app{background:linear-gradient(180deg,rgba(250,252,255,.74),rgba(235,241,251,.84));
  box-shadow:0 70px 130px -60px rgba(23,48,96,.55), 0 0 0 1px rgba(255,255,255,.85),
             0 0 0 1.5px rgba(20,44,92,.07),
             inset 0 1px 0 rgba(255,255,255,1), inset 0 -1px 0 rgba(20,44,92,.05);
  -webkit-backdrop-filter:blur(34px) saturate(150%);backdrop-filter:blur(34px) saturate(150%)}
.app::before{background:linear-gradient(112deg,rgba(255,255,255,.85),rgba(255,255,255,0) 28%,rgba(255,255,255,0) 74%,rgba(168,206,255,.22) 100%)}
.app::after{background:linear-gradient(90deg,transparent,rgba(255,255,255,.95) 20%,rgba(255,255,255,1) 50%,rgba(255,255,255,.9) 82%,transparent)}

/* ---------- rail ---------- */
.rail{border-right:1px solid rgba(20,44,92,.07);
  background:linear-gradient(180deg,rgba(255,255,255,.62),rgba(244,248,255,.34) 56%,rgba(255,255,255,.5))}
.nav-item{color:rgba(14,24,44,.60)}
.nav-item .ic{opacity:.72}
.nav-item.active{color:#0C1526;
  background:linear-gradient(180deg,#fff,rgba(255,255,255,.70));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(10,107,240,.10),0 10px 22px -16px rgba(23,48,96,.55),0 2px 6px -4px rgba(23,48,96,.25)}
.nav-item.active .ic{color:#0A6BF0;filter:none}
.nav-item.active::before{background:linear-gradient(180deg,#5AAFFF,#0A6BF0);box-shadow:0 0 10px rgba(10,107,240,.55)}
.nav-badge{color:rgba(14,24,44,.62);background:rgba(20,44,92,.06);box-shadow:inset 0 0 0 1px rgba(20,44,92,.06)}
.nav-badge.hot{color:#C82C22;background:rgba(255,59,48,.10);box-shadow:inset 0 0 0 1px rgba(255,59,48,.18)}
.rail-foot{border-top:1px solid rgba(20,44,92,.08)}

/* ---------- main ---------- */
.main::before{background:
   radial-gradient(560px 360px at 16% 4%, rgba(10,132,255,.13), transparent 70%),
   radial-gradient(480px 340px at 88% 0%, rgba(191,90,242,.10), transparent 72%),
   radial-gradient(460px 320px at 62% 100%, rgba(100,210,255,.10), transparent 74%)}
.search{color:rgba(14,24,44,.44);background:rgba(255,255,255,.72);
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.09),0 2px 6px -4px rgba(23,48,96,.18)}
.search .kbd{background:rgba(20,44,92,.07);color:rgba(14,24,44,.42)}
.live{color:#127A3C;background:rgba(48,209,88,.12);box-shadow:inset 0 1px 0 rgba(255,255,255,.9),inset 0 0 0 1px rgba(38,175,80,.24)}
.live-dot{box-shadow:0 0 8px rgba(48,209,88,.7)}

/* ---------- glass card ---------- */
.card{background:linear-gradient(180deg,rgba(255,255,255,.95),rgba(255,255,255,.74));
  box-shadow:inset 0 1px 0 #fff, inset 0 -1px 0 rgba(120,165,225,.16),
             0 20px 40px -32px rgba(23,48,96,.42), 0 1px 2px -1px rgba(23,48,96,.10),
             0 0 0 1px rgba(255,255,255,.55)}
.card::before{background:linear-gradient(150deg,#fff 0%,rgba(255,255,255,.92) 20%,rgba(150,180,220,.26) 58%,rgba(115,160,225,.38) 100%)}
.card.soft{background:linear-gradient(180deg,rgba(255,255,255,.78),rgba(255,255,255,.56));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.05),0 14px 30px -26px rgba(23,48,96,.35)}
.card.hero{background:
  radial-gradient(380px 220px at 10% -10%, rgba(10,132,255,.13), transparent 72%),
  linear-gradient(160deg,rgba(255,255,255,.96),rgba(244,249,255,.84) 46%,rgba(255,255,255,.80));
  box-shadow:inset 0 1px 0 #fff, 0 24px 48px -34px rgba(10,107,240,.45), 0 0 0 1px rgba(255,255,255,.6)}
.card.tint-blue{background:linear-gradient(180deg,rgba(10,132,255,.10),rgba(255,255,255,.72))}
.card.tint-red{background:linear-gradient(180deg,rgba(255,69,58,.09),rgba(255,255,255,.72))}
.card.tint-green{background:linear-gradient(180deg,rgba(48,209,88,.10),rgba(255,255,255,.72))}

/* helpers */
.muted{color:rgba(14,24,44,.60)}
.faint{color:rgba(14,24,44,.42)}

/* chips & pills */
.chip{color:rgba(14,24,44,.60);background:rgba(20,44,92,.045);box-shadow:inset 0 0 0 1px rgba(20,44,92,.09)}
.chip.blue{color:#0A5FC8;background:rgba(10,107,240,.09);box-shadow:inset 0 0 0 1px rgba(10,107,240,.22)}
.chip.green{color:#127A3C;background:rgba(48,209,88,.13);box-shadow:inset 0 0 0 1px rgba(38,175,80,.22)}
.chip.orange{color:#9A5B00;background:rgba(255,159,10,.12);box-shadow:inset 0 0 0 1px rgba(255,159,10,.26)}
.pill.ok{color:#127A3C;background:rgba(48,209,88,.14);box-shadow:inset 0 0 0 1px rgba(38,175,80,.28)}
.pill.run{color:#0A5FC8;background:rgba(10,107,240,.11);box-shadow:inset 0 0 0 1px rgba(10,107,240,.28),0 6px 16px -10px rgba(10,107,240,.6)}
.pill.warn{color:#9A5B00;background:rgba(255,159,10,.13);box-shadow:inset 0 0 0 1px rgba(255,159,10,.28)}
.pill.crit{color:#C0271C;background:rgba(255,59,48,.10);box-shadow:inset 0 0 0 1px rgba(255,59,48,.24)}
.pill.idle{color:rgba(14,24,44,.55);background:rgba(20,44,92,.05);box-shadow:inset 0 0 0 1px rgba(20,44,92,.08)}
.pill .pd{box-shadow:none}

/* buttons */
.btn{color:#0C1526;background:linear-gradient(180deg,#fff,rgba(247,250,255,.92));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.10),0 6px 14px -10px rgba(23,48,96,.45)}
.btn.primary{color:#fff;background:linear-gradient(180deg,#4096FF,#0A6BF0 62%,#0A5CD6);
  box-shadow:inset 0 1px 0 rgba(255,255,255,.55),inset 0 0 0 1px rgba(255,255,255,.28),0 12px 26px -12px rgba(10,107,240,.75)}
.btn.ghost{color:rgba(14,24,44,.55);background:transparent}
.btn.danger{color:#C0271C;background:rgba(255,59,48,.07);box-shadow:inset 0 0 0 1px rgba(255,59,48,.20)}
.ifield{color:#0C1526;background:rgba(255,255,255,.80);
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.10)}
.switch{background:rgba(20,44,92,.16);box-shadow:inset 0 0 0 1px rgba(20,44,92,.06)}
.switch.on{background:linear-gradient(180deg,#3D95FF,#0A6BF0);box-shadow:inset 0 0 0 1px rgba(255,255,255,.3),0 4px 12px -4px rgba(10,107,240,.7)}

/* stats & segmented */
.stat{border-left:1px solid rgba(20,44,92,.09)}
.seg{background:rgba(20,44,92,.055);box-shadow:inset 0 1px 2px rgba(23,48,96,.06),inset 0 0 0 1px rgba(20,44,92,.05)}
.seg .s{color:rgba(14,24,44,.56)}
.seg .s.on{color:#0C1526;background:linear-gradient(180deg,#fff,rgba(255,255,255,.82));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.07),0 4px 12px -8px rgba(23,48,96,.5)}

/* release rows */
.rl{background:linear-gradient(180deg,rgba(255,255,255,.96),rgba(255,255,255,.80));
  box-shadow:inset 0 1px 0 #fff,inset 0 -1px 0 rgba(120,165,225,.16),
             0 16px 32px -28px rgba(23,48,96,.45),0 0 0 1px rgba(255,255,255,.55)}
.rl::before{background:linear-gradient(135deg,#fff 0%,rgba(255,255,255,.85) 26%,rgba(160,190,230,.24) 62%,rgba(115,160,225,.34) 100%)}
.rl.running{background:linear-gradient(180deg,rgba(232,243,255,.98),rgba(255,255,255,.82));
  box-shadow:inset 0 1px 0 #fff,0 20px 40px -26px rgba(10,107,240,.35),0 0 0 1px rgba(10,107,240,.14)}
.rl.open{background:linear-gradient(180deg,#fff,rgba(255,255,255,.85))}
.tile{background:linear-gradient(180deg,rgba(255,255,255,.95),rgba(240,245,253,.75));
  box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(20,44,92,.07)}
.tile.ok{color:#127A3C;background:linear-gradient(180deg,rgba(214,247,224,.98),rgba(255,255,255,.85));box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(38,175,80,.18)}
.tile.run{color:#0A5FC8;background:linear-gradient(180deg,rgba(214,235,255,.99),rgba(255,255,255,.86));box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(10,107,240,.18),0 8px 18px -12px rgba(10,107,240,.55)}
.tile.warn{color:#9A5B00;background:linear-gradient(180deg,rgba(255,240,214,.98),rgba(255,255,255,.85));box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(255,159,10,.20)}
.tile.crit{color:#C0271C;background:linear-gradient(180deg,rgba(255,226,224,.98),rgba(255,255,255,.85));box-shadow:inset 0 1px 0 #fff,inset 0 0 0 1px rgba(255,59,48,.18)}
.ver{color:#0A5FC8;background:rgba(10,107,240,.08);box-shadow:inset 0 0 0 1px rgba(10,107,240,.18)}
.pipe .seg-b{background:rgba(20,44,92,.10)}
.pipe .seg-b.ok{background:linear-gradient(90deg,#34C759,#1FA84E);box-shadow:0 1px 4px rgba(31,168,78,.35)}
.pipe .seg-b.run{background:linear-gradient(90deg,#0A6BF0,#40B6FF);box-shadow:0 1px 6px rgba(10,107,240,.45)}
.pipe .seg-b.bad{background:linear-gradient(90deg,#FF5F52,#D93A2E);box-shadow:0 1px 4px rgba(217,58,46,.35)}
.pipe .seg-b.off{background:rgba(20,44,92,.08)}

/* expanded steps */
.steps{background:rgba(20,44,92,.045);box-shadow:inset 0 1px 2px rgba(23,48,96,.05),inset 0 0 0 1px rgba(20,44,92,.05)}
.step{background:rgba(255,255,255,.92);box-shadow:inset 0 0 0 1px rgba(20,44,92,.06),0 2px 6px -4px rgba(23,48,96,.25)}
.step .sl{color:rgba(14,24,44,.78)}
.step .sl .st{color:rgba(14,24,44,.45)}
.step .sd{color:rgba(14,24,44,.50)}
.sdot.off{background:rgba(20,44,92,.22);box-shadow:none}
.note{border-left:2px solid rgba(10,107,240,.45)}

/* side */
.rule .idx{color:#0A6BF0}
.rule b{color:rgba(14,24,44,.80)}
.spark i{background:linear-gradient(180deg,#3D95FF,rgba(10,132,255,.28))}
.spark i.now{background:linear-gradient(180deg,#0A6BF0,#7FC4FF);box-shadow:0 0 12px rgba(64,150,255,.55)}
.envrow{border-top:1px solid rgba(20,44,92,.07)}
.rule{border-top:1px solid rgba(20,44,92,.07)}

/* deploy */
.kv .v{color:rgba(14,24,44,.72)}
.sc{color:rgba(14,24,44,.72);background:rgba(255,255,255,.85);box-shadow:inset 0 0 0 1px rgba(20,44,92,.08)}
.sc .bx{background:rgba(20,44,92,.06);box-shadow:inset 0 0 0 1px rgba(20,44,92,.12)}
.sc.on{color:#0A4FB5;background:rgba(10,107,240,.10);box-shadow:inset 0 0 0 1px rgba(10,107,240,.26)}
.sc.on .bx{background:linear-gradient(180deg,#4096FF,#0A6BF0);color:#fff;box-shadow:0 3px 8px -3px rgba(10,107,240,.8)}
.skip{background:rgba(20,44,92,.035);box-shadow:inset 0 0 0 1px rgba(20,44,92,.05);color:rgba(14,24,44,.48)}
.launch{border-top:1px solid rgba(20,44,92,.09)}
.termp{background:linear-gradient(180deg,#101a30,#0b1425);box-shadow:inset 0 0 0 1px rgba(20,44,92,.18),inset 0 1px 0 rgba(255,255,255,.08),0 12px 28px -20px rgba(16,26,48,.8);
  color:rgba(232,240,255,.72)}
.ring{background:conic-gradient(var(--c) calc(var(--p) * 1%), rgba(20,44,92,.09) 0)}
.ring::after{background:#fff;box-shadow:inset 0 0 0 1px rgba(20,44,92,.06)}
.termp .p{color:#7CC8FF}.termp .e{color:#FF9A93}.termp .o{color:#7BE8A5}.termp .d{color:rgba(232,240,255,.42)}
"""

# 暗色下为反白的浅色六进制色值，浅色模式下需压深
HEXMAP = {
    "#7BF0A3": "#127A3C",
    "#96EFB4": "#127A3C",
    "#A9ECBE": "#127A3C",
    "#8FCBFF": "#0A5FC8",
    "#9FD2FF": "#0A5FC8",
    "#BFE0FF": "#0A5FC8",
    "#B7DCFF": "#0A5FC8",
    "#7FB8FF": "#0A6BF0",
    "#CFE6FF": "#0A5FC8",
    "#FFB4AE": "#C0271C",
    "#FF9A93": "#C0271C",
    "#FFA39C": "#C0271C",
    "#FF8A82": "#C0271C",
    "#FFC46B": "#9A5B00",
    "#FFC97A": "#9A5B00",
    "#FFCD86": "#9A5B00",
    "#30D158": "#22A24C",
    "#64D2FF": "#0A84FF",
    "#FF453A": "#D93A2E",
    "#FF9F0A": "#E08600",
}


def remap(html):
    for k, v in HEXMAP.items():
        html = html.replace(k, v)
    return html


PALE_INK = ("218,230,255", "220,232,255", "226,235,255", "230,238,255", "240,245,255")


def light_page(active, title, sub, body, actions):
    html = build.shell(active, title, sub, body, actions)
    # 暗色下用于文字的近白蓝，换成深墨，避免浅底上看不见
    for t in PALE_INK:
        html = html.replace("rgba(%s," % t, "rgba(14,24,44,")
    html = remap(html)
    # 覆盖层必须最后注入，避免被 remap 改写
    return html.replace("</style>", LIGHT_CSS + "\n</style>", 1)


def fill(body):
    for ph, name, size in [("ICON_RUN", "rocket", 19), ("ICON_OK", "check", 18), ("ICON_WARN", "refresh", 18),
                           ("ICON_MORE", "more", 15), ("ICON_CHEV", "chevron", 14), ("ICON_SERVER", "server", 19),
                           ("ICON_CHECK_S", "check", 10), ("ICON_GIT", "git", 14), ("ICON_X", "x", 17),
                           ("ICON_ROCKET", "rocket", 15)]:
        body = body.replace(ph, build.icon(name, size))
    return body


def main():
    pages = [
        ("01-releases-light", "发布流水", "releases",
         "从构建到健康校验的完整交付轨迹 · 外语学习宝典",
         fill(build.RELEASES_BODY),
         '<button class="btn primary">' + build.icon("plus", 14) + '发起发布</button>'),
        ("02-deploy-light", "一键上线", "deploy",
         "代码 / SDK / 数据 / 配置四件套，经 SSH 推送到阿里云 ECS",
         fill(build.DEPLOY_BODY),
         '<button class="btn">' + build.icon("settings", 14) + '部署目标</button>'),
    ]
    for name, title, active, sub, body, actions in pages:
        html = light_page(active, title, sub, body, build.top_actions(actions))
        path = os.path.join(OUT, name + ".html")
        with open(path, "w", encoding="utf-8") as f:
            f.write(html)
        print("wrote", path, len(html))


if __name__ == "__main__":
    main()
