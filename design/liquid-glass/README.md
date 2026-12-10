# LinguaOps · Liquid Glass 高保真设计稿

针对服务治理平台 `/#/releases`、`/#/deploy` 两个真实页面重做的视觉稿，按 iOS 27 流光玻璃（Liquid Glass）风格整理，用于交付全栈实现。

## 文件

| 文件 | 内容 |
| --- | --- |
| `01-releases.html` / `01.png` | 发布流水：统计条 + 分段筛选 + 实时发布行（灰度 3/5）+ 展开阶段卡 + 回滚/失败行 + 洞察栏（近 7 日、环境矩阵、发布纪律、最近回滚） |
| `02-deploy.html` / `02.png` | 一键上线：目标卡（主机信息 / 四件套范围 / 版本号 / 一键上线）+ 上线记录（成功、失败展开含真实终端输出）+ 目标健康 / 纪律 / 最近成功 |
| `03-spec.html` / `03.png` | 设计规范（暗色基线）：色板、玻璃三层、字阶、圆角间距、组件解剖、状态语义、动效、工程落地 |
| `01-releases-light.html` / `01-releases-light.png` | 发布流水 · 浅色主题 |
| `02-deploy-light.html` / `02-deploy-light.png` | 一键上线 · 浅色主题 |
| `04-theme.html` / `04-theme.png` | 浅色主题 Token 对照：表面/文字、语义色、玻璃三层、组件、切换与降级 |
| `05-icons.html` / `05-icons.png` | 手绘图标库总览：24 枚 × 46/19/15/10px 四档实测 |
| `icons_hand.py` | 手绘图标库（全部路径自绘，翻译 `rect_path / circ / bow / tri` 等几何函数生成） |
| `build.py` | 生成 01、02（共享 CSS；图标来自 `icons_hand`） |
| `spec_build.py` | 生成 03（复用 build.py 的 CSS） |
| `light.py` | 生成浅色版 01/02（追加 `LIGHT_CSS` 覆盖层 + 近白色值重映射） |
| `theme_build.py` | 生成 04 Token 对照板 |
| `icons_build.py` | 生成 05 图标总览 |

## 图标

24 枚全部自绘，不使用系统符号（SF Symbols 等），24×24 网格：

- 描边随尺寸自适应：≥17px 用 1.7，14–16px 用 2.0，≤12px 用 2.3
- 四角半径 0.93–1.05 倍刻意错开，边线中段外弓 0.3px，避免机械对齐
- 圆用两段椭圆弧拼成（横纵半径微差）；刷新/路径类箭头在小尺寸下用实心三角，保证 15px 可辨
- 剪影重画：火箭直立、钟口带弓、齿轮换滑轨、云+上传箭头、折角纸、手绘圆柱

## 主题

两套主题共用一套结构与尺寸，只换变量：暗色为基线，浅色通过 `LIGHT_CSS` 覆盖层实现。

| 令牌 | Dark | Light |
| --- | --- | --- |
| 画布底 | `#06091A` | `#E9EEF9` |
| 窗口玻璃 | ink 60% + blur 30 | white 74% + blur 34 |
| 卡片 T2 | white 8.8% → 3.2% | white 95% → 74% |
| 文字主 | `#F7F9FF` | `#0C1526` |
| 蓝 / 绿 / 红 | `#0A84FF` `#30D158` `#FF453A` | `#0A6BF0` `#22A24C` `#D93A2E` |

浅色下语义色只压明度、不换色相；投影改冷调 `rgba(23,48,96,.42)`，不用纯黑；终端保持深色作对比锚点。

## 规格

- 画布 1440×960；应用窗口 1400×900（四周边距 20，圆角 30）
- 侧栏 252 / 内容区 1148；主列 728 + 洞察列 344，间距 20
- HTML 为固定画布，无 JS、无外部资源，字体使用系统 SF Pro / PingFang SC
- 仓库内 PNG 为 2 倍导出（2880×1920），CSS 1px 对应 2 个物理像素

## 数据来源

文案与数值取自本机运行中的 8787 实例（2026-12-10 13:06 前后）：

- `/api/releases?limit=40`：6 条发布记录、每阶段耗时与明细
- `/api/deploy/jobs`：上线任务；失败阶段为「代码同步 exit 128」，终端片段即其真实 output
- `/api/deploy/targets`：阿里云香港 ECS、`/opt/waiyu-baodian`、`main` 分支
- 预检输出：Linux 5.15.0-204、Node 24.24.0、npm 11.21.3、磁盘 3.9G/40G

> 为覆盖状态展示，「统一 API 网关 灰度 3/5」一条为进行中示例行，其余记录与耗时均按真实数据换算。

## 重新生成

```bash
python3 build.py && python3 spec_build.py && python3 light.py && python3 theme_build.py && python3 icons_build.py
CH="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
for f in 01-releases 02-deploy 03-spec; do
  n=${f%%-*}
  "$CH" --headless=new --disable-gpu --hide-scrollbars \
    --force-device-scale-factor=2 --window-size=1440,960 \
    --screenshot=$n.png "file://$PWD/$f.html"
done
"$CH" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=2 \
  --window-size=1440,960 --screenshot=01-releases-light.png "file://$PWD/01-releases-light.html"
"$CH" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=2 \
  --window-size=1440,960 --screenshot=02-deploy-light.png "file://$PWD/02-deploy-light.html"
"$CH" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=2 \
  --window-size=1440,960 --screenshot=04-theme.png "file://$PWD/04-theme.html"
"$CH" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=2 \
  --window-size=1440,960 --screenshot=05-icons.png "file://$PWD/05-icons.html"
```

## 工程落地要点

- 玻璃层次：暗色 T1 白 6% → T2 白 9% → T3 白 14%；浅色 T1 白 62% → T2 白 95→74% → T3 白 100→86%
- 每张卡片的玻璃描边用 `1px 渐变 + mask-composite: exclude`，不要用纯色 border；浅色下顶边纯白、底边冷灰
- 主按钮为胶囊：顶层内高光 + 蓝色外发光，hover 抬升 1px，按下 `scale(.97)`
- 状态一律「颜色 + 文字 + 形状」三重表达；失败行额外给左侧红条
- `backdrop-filter` 不可用时降级为实底（暗 `rgba(12,16,32,.92)` / 浅 `#F7FAFF`），保留描边与投影
- 深浅切换走 `:root[data-theme=light]` 覆盖 12 个变量 + `color-scheme: light dark`，组件内不写死颜色
