# OpenRouter BYOK 绑定 Google AI Studio Key（解 Gemma 4 31B 上游 429）

> 日期：2026-12-26
> 适用线路：`google/gemma-4-31b-it:free`（面板标签 `OpenRouter · Gemma 4 31B IT【需开代理】【上游限流停用】`）
> 前置：OpenRouter 统一 Key 已填入治理台「OpenRouter（需开代理）」tab，代理链路已打通（其余 OpenRouter 线路测通通过）

## 1. 背景：为什么需要 BYOK

2026-12-26 面板测通时，`google/gemma-4-31b-it:free` 与 `z-ai/glm-5.3:free` 均报 HTTP 429。用已存 Key 直连 OpenRouter 复测，完整错误为：

```json
{
  "error": {
    "message": "Provider returned error",
    "code": 429,
    "metadata": {
      "raw": "google/gemma-4-31b-it:free is temporarily rate-limited upstream. Please retry shortly, or add your own provider key to use your own limits: https://openrouter.ai/workspaces/default/byok",
      "provider_name": "Google AI Studio",
      "is_byok": false,
      "provider_error_code": "429",
      "limit_source": "upstream_provider_shared_pool"
    }
  }
}
```

关键是 `limit_source: upstream_provider_shared_pool` + `is_byok: false`：**OpenRouter 的 Google AI Studio 共享池被限流**，不是 Key、代理或线路配置错误。BYOK（Bring Your Own Key）把自己的 Google AI Studio Key 挂到 OpenRouter 的 `google-ai-studio` provider 下，该模型的请求就改用你自己的 Google 账号额度与限速，绕开共享池。

> 注意：BYOK 只解决 `google-ai-studio` 这一个 provider。`z-ai/glm-5.3:free` 的上游是 Decart（`provider_error_code: overloaded`），要救它需另绑对应 provider 的 Key，不在本文范围。

## 2. 步骤 A：获取 Google AI Studio API Key

1. 打开 <https://aistudio.google.com/apikey>，用 Google 账号登录（需开代理）。
2. 点击 **Create API key**，建议选 **Create API key in new project**（独立项目方便单独看配额和随时吊销）。
3. 复制生成的 Key（`AIza...` 开头）。**不要发到聊天里，也不要写入项目文件**——它只需要在浏览器里粘贴一次。
4. 在同一页面点 **Get started / View quotas** 确认该项目的免费层可用模型与 RPM / RPD 上限；Gemma 4 系列在免费层内，但按项目计额，每日太平洋时间零点重置。

> 免费层提示词可能被 Google 用于改进产品（AI Studio 页面会标注 *Content used to improve our products*）。若不能接受，需改用付费层或不用这条线。

## 3. 步骤 B：在 OpenRouter 绑定 BYOK

1. 打开 <https://openrouter.ai/integrations>（或 `https://openrouter.ai/settings/integrations`）进入 workspace 的 BYOK 设置。
2. 在 provider 列表中找到 **Google AI Studio**（slug 为 `google-ai-studio`），点进去；**不要选 Google Vertex AI**，后者要的是 GCP service account JSON，不是 `AIza...` Key。
3. 粘贴第 2 步的 Key 并保存。
4. 把新建的 Key 放在 **Prioritized** 区（默认行为：优先于 OpenRouter 共享容量使用）。若它落在 **Fallback** 区，拖到 Prioritized。
5. 建议配置两项（可选但推荐）：
   - **This key applies to**：限定到 `google/gemma-4-31b-it:free`（或需要的 Gemma 4 模型），避免影响其他模型的路由。
   - **Shared capacity fallback**：选 **`Never use shared capacity for models this key applies to`**。这样你自己的 Google 额度耗尽时直接报错，不会静默回退到本来就 429 的共享池，省掉无谓重试与冷却。
6. 保存后无需改动应用代码：消费方仍然用同一个 OpenRouter API Key 调 `https://openrouter.ai/api/v1`，OpenRouter 在路由层把该请求切到你的 Google Key。

## 4. 步骤 C：回治理台启用并验收

1. 在治理台面板找到 `OpenRouter · Gemma 4 31B IT【需开代理】【上游限流停用】`，去掉 `【上游限流停用】` 后缀并重新启用（或只启用、留着标签也行，标签不影响调度）。
2. 点 **测通**，期望 `200 · chat 探针通过（max_tokens=1）`。
3. 若仍失败，去 OpenRouter **Activity** → 点该次请求 → **View Raw Metadata**，看 `provider_responses`：
   - `is_byok: true` 且 `200` → 绑定成功，走的是自己的 Key；
   - `401` → Google Key 无效或已吊销；
   - `403` → Key 权限/项目未启用对应模型；
   - `429` → 这次是**你自己 Google 项目的免费层额度/限速**用尽，不是 OpenRouter 共享池，需等重置或升付费层。

## 5. 费用与额度

| 项 | 说明 |
|---|---|
| Google AI Studio 免费层 | 有免费额度，按模型设 RPM / TPM / RPD，按项目计，非无限；超额需绑付款账号 |
| OpenRouter BYOK 通道费 | 官方文档：自有 Key usage 正常按 OpenRouter 标价的 5% 计，从 OpenRouter credits 扣；Pay-as-you-go 计划每月含 $25,000 list-price 推理免收额度，日常用量基本落在免收区间 |
| OpenRouter 账户余额 | 不要为负；余额为负时连 `:free` 模型也会报 402 |

## 6. 风险与回滚

- Google 免费层不承诺永久免费，且提示词可能用于改进产品；这条线只适合做免费兜底，不要放调度高位（当前优先级 1610，在全部启用线路之后）。
- 不想继续用时：在 OpenRouter BYOK 页删除该 Key，或在治理台停用该线路即可；两边互不影响。
- 代理要求不变：治理台 Go 探针认 `HTTPS_PROXY`，消费方 Node 22 原生 `fetch` 不认，需 undici `EnvHttpProxyAgent` 或 Node 24 `NODE_USE_ENV_PROXY=1`。

## 7. 服务侧代理配置（2026-12-26 已落地）

绑定 BYOK 后还差一层：OpenRouter 会把客户端地区信息回传给 Google AI Studio，而治理台/消费方进程默认不走浏览器用的系统代理，从北京联通出口会报 `400 User location is not supported for the API use`。本机系统代理由 Clash Verge（`verge-mih`）监听 `127.0.0.1:7897`，出口为 US / Los Angeles。

已给三份 `.env` 追加（大小写都设，避免 curl 等工具优先读小写变量）：

```bash
HTTPS_PROXY=http://127.0.0.1:7897
HTTP_PROXY=http://127.0.0.1:7897
https_proxy=http://127.0.0.1:7897
http_proxy=http://127.0.0.1:7897
NO_PROXY=127.0.0.1,localhost,::1,open.bigmodel.cn,ark.cn-beijing.volces.com,ws-ds0kl07eyajkjn3m.cn-beijing.maas.aliyuncs.com,tokenhub.tencentmaas.com,spark-api-open.xf-yun.com,api.siliconflow.cn,api.qnaigc.com,api.xiaomimimo.com,maas.qianwenaiapi.com
no_proxy=<同上>
```

- **治理台 `lingua-ops/.env`**：Go `http.DefaultTransport` 自动读 `HTTPS_PROXY`；`NO_PROXY` 确保国内厂商与本地 8787 不走代理。
- **两个消费方 `.env`**：额外加 `NODE_USE_ENV_PROXY=1`。Node 22.23.4 已内置 undici `EnvHttpProxyAgent`（实测启动日志出现 `[UNDICI-EHPA] Warning` 即生效），无需改代码或安装 undici 包；Node 24 亦原生支持。
- **重启注意**：`waiyu-baodian` 要求 Node 24.12.0（`/usr/local/bin/node`），沙箱 PATH 里可能有 v22 抢先，启动需带 `PATH=/usr/local/bin:$PATH npm start`。
- **验收结果**：治理台探针 `glm-4-flash` 594ms、`openrouter/free` 1809ms、`google/gemma-4-26b-a4b-it:free` 688ms 均 200；`google/gemma-4-31b-it:free` 仍偶发 Google 免费层 `503 high demand`，暂保持停用待恢复。
- **依赖提醒**：若关闭 Clash Verge 或切换代理节点到不支持地区，海外线路会失效；`NO_PROXY` 列表需随新增国内厂商域名同步维护。

## 8. 参考

- OpenRouter BYOK 官方文档：<https://openrouter.ai/docs/guides/overview/auth/byok>
- OpenRouter BYOK 设置入口：<https://openrouter.ai/integrations>
- Google AI Studio API Key：<https://aistudio.google.com/apikey>
- 本项目交接卡：`AGENTS/HANDOFF.md` C-010（2026-12-26 实测排障记录）
