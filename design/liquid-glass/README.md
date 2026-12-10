# LinguaOps · Liquid Glass 高保真设计稿

针对服务治理平台 `/#/releases`、`/#/deploy` 两个真实页面重做的视觉稿，按 iOS 27 流光玻璃（Liquid Glass）风格整理，用于交付全栈实现。

## 文件

| 文件 | 内容 |
| --- | --- |
| `01-releases.html` / `01.png` | 发布流水：统计条 + 分段筛选 + 实时发布行（灰度 3/5）+ 展开阶段卡 + 回滚/失败行 + 洞察栏（近 7 日、环境矩阵、发布纪律、最近回滚） |
| `02-deploy.html` / `02.png` | 一键上线：目标卡（主机信息 / 四件套范围 / 版本号 / 一键上线）+ 上线记录（成功、失败展开含真实终端输出）+ 目标健康 / 纪律 / 最近成功 |
| `03-spec.html` / `03.png` | 设计规范：色板、玻璃三层、字阶、圆角间距、组件解剖、状态语义、动效、工程落地 |
| `build.py` | 生成 01、02（共享 CSS 与图标库） |
| `spec_build.py` | 生成 03（复用 build.py 的 CSS） |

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
python3 build.py && python3 spec_build.py
for f in 01-releases 02-deploy 03-spec; do
  n=${f%%-*}
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    --headless=new --disable-gpu --hide-scrollbars \
    --force-device-scale-factor=2 --window-size=1440,960 \
    --screenshot=$n.png "file://$PWD/$f.html"
done
```

## 工程落地要点

- 玻璃层次：T1 侧栏 / 顶栏（blur 30、白 6%）→ T2 内容卡（blur 18、白 9%）→ T3 浮层（blur 36、白 14%）
- 每张卡片的玻璃描边用 `1px 渐变 + mask-composite: exclude`，不要用纯色 border
- 主按钮为胶囊：顶层内高光 + 蓝色外发光，hover 抬升 1px，按下 `scale(.97)`
- 状态一律「颜色 + 文字 + 形状」三重表达；失败行额外给左侧红条
- `backdrop-filter` 不可用时降级为 `rgba(12,16,32,.92)` 实底，保留描边与投影
