#!/usr/bin/env python3
"""把火山方舟「待接入点」线路绑定到控制台创建的推理接入点（ep-xxxx）。

用法：
  python3 scripts/volc-bind-endpoint.py [--api http://127.0.0.1:8787] [--dry-run] \\
      <官方模型ID>=<ep-接入点ID> [更多...]

示例：
  python3 scripts/volc-bind-endpoint.py \\
      doubao-smart-router-250928=ep-20261215xxxx-abcde \\
      doubao-seed-2-0-code-preview-260215=ep-20261215xxxx-fghij

行为（逐条，幂等）：
  1. 在 /api/pool/lines 里找 providerId=volcano-ark 且
     model=<官方模型ID>（或 params.modelId=<官方模型ID>）的线路；
  2. PATCH 该线路：model=ep-ID，params 合并 {modelId: 官方模型ID,
     endpointId: ep-ID}（保留已有 protocol 等参数）；
  3. 标签去掉旧的「[...]」后缀状态，改为「[专用端点·接入点调用]」；
  4. 启用线路并立刻调 /api/pool/lines/{id}/test 做真实测通，打印结果。

说明：Attach 后调度下发的 candidate.model 即 ep-ID，调用方无需改代码；
若线路仍测通失败（如账号无权限/邀测未开通），脚本会如实报 FAIL，线路保持启用
以便在控制台开通权限后复测。
"""

import argparse
import json
import sys
import urllib.error
import urllib.request


def call(api, method, path, payload=None, timeout=120):
    data = json.dumps(payload).encode() if payload is not None else None
    req = urllib.request.Request(
        api.rstrip("/") + path, data=data, method=method,
        headers={"Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:
            body = r.read().decode()
    except urllib.error.HTTPError as e:
        body = e.read().decode()
        raise SystemExit(f"HTTP {e.code} {method} {path}: {body[:400]}")
    return json.loads(body)


def base_label(label):
    # 去掉历史累积的 [..] 状态标签，保留「方舟 · 模型名」前缀
    idx = label.find(" [")
    return (label[:idx] if idx >= 0 else label).strip()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--api", default="http://127.0.0.1:8787")
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("bindings", nargs="+", metavar="MODEL_ID=EP_ID")
    args = ap.parse_args()

    pairs = []
    for b in args.bindings:
        if "=" not in b:
            raise SystemExit(f"参数格式应为 <官方模型ID>=<ep-接入点ID>，收到: {b}")
        model, ep = b.split("=", 1)
        model, ep = model.strip(), ep.strip()
        if not ep.startswith("ep-"):
            raise SystemExit(f"接入点 ID 应以 ep- 开头，收到: {ep}")
        pairs.append((model, ep))

    lines = call(args.api, "GET", "/api/pool/lines")["data"]["lines"]
    ark = [l for l in lines if l.get("providerId") == "volcano-ark"]

    for model, ep in pairs:
        target = None
        for l in ark:
            params = l.get("params") or {}
            if l.get("model") == model or params.get("modelId") == model:
                target = l
                break
        if target is None:
            print(f"[SKIP] {model}: 池中找不到该火山线路")
            continue

        new_params = dict(target.get("params") or {})
        new_params["modelId"] = model
        new_params["endpointId"] = ep
        patch = {
            "model": ep,
            "params": new_params,
            "label": f"{base_label(target.get('label', ''))} [专用端点·接入点调用]",
            "enabled": True,
        }
        if args.dry_run:
            print(f"[DRY ] {model} -> {ep} | line={target['id']} | label={patch['label']}")
            continue

        call(args.api, "PATCH", f"/api/pool/lines/{target['id']}", patch)
        res = call(args.api, "POST", f"/api/pool/lines/{target['id']}/test", {})["data"]
        ok = "OK  " if res.get("ok") else "FAIL"
        print(f"[{ok}] {model} -> {ep} | {res.get('summary', '')[:160]}")


if __name__ == "__main__":
    main()
