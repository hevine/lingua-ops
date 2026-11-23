#!/usr/bin/env python3
"""Edge Neural TTS —— 常驻 HTTP 封装（供 LinguaOps 服务治理台纳管）。

为什么需要这一层
----------------
edge-tts 7.3.1 在「外语学习宝典」仓库原本是「按需 spawn 的一次性子进程」
（scripts/edge_tts_synth.py：stdin 收 JSON、stdout 吐 mp3、用完即退），
既不常驻也不监听端口。而治理台按「常驻 PID + 端口探活」观测服务，两者
之间需要这一层薄封装，把语音合成引擎提升为可被监控的一等公民服务。

口径（重要，已写进 docs/ONBOARDING.md 第 11 节）
------------------------------------------------
* GET /health | /healthz —— 只报本地就绪，绝不联网，恒 200，且必须在平台
  探针超时（probeClient = 1500ms）内返回。引擎可 import、版本可读即就绪。
* GET /status —— 运行时长、合成成功/失败计数、最近一次耗时、在线状态
  （由最近一次合成结果推断，不主动联网）。这是治理台「运行时长/异常」
  维度的观测来源，与 /health 的「本地就绪」是两件事。
* POST /tts | /v1/audio/speech —— {"text","voice","rate"} -> audio/mpeg，
  真正调用 edge_tts.Communicate.stream()。需要访问微软 Edge 语音端点；
  离线/超时返回 503 + JSON，并打一条 ERROR 日志（被平台 stdout 捕获，
  出现在日志页），但不影响 /health：外网不可达不等于服务挂了。
* GET /voices —— 列出可用嗓音；联网失败回落内置常用清单。

由平台 managed 模式 fork（解释器必须用装了 edge-tts 的 .voice-venv）：

  .voice-venv/bin/python edge-neural-tts.py --port 8109

自检：--probe 只打印版本后退出，不联网、不监听（接入单第 5 节用）。
"""
from __future__ import annotations

import argparse
import asyncio
import importlib.metadata as _md
import json
import logging
import os
import signal
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

try:
    import edge_tts
except Exception as exc:  # noqa: BLE001 - 启动即失败要给出可读原因
    print(f"ERROR edge_tts 不可导入: {type(exc).__name__}: {exc}", file=sys.stderr, flush=True)
    sys.exit(2)

try:
    ENGINE_VERSION = _md.version("edge-tts")
except Exception:
    ENGINE_VERSION = getattr(edge_tts, "__version__", "unknown")

DEFAULT_VOICE = "zh-CN-XiaoxiaoNeural"
FALLBACK_VOICES = [
    "zh-CN-XiaoxiaoNeural", "zh-CN-YunxiNeural", "zh-CN-YunjianNeural",
    "en-US-AvaNeural", "en-US-GuyNeural", "en-GB-SoniaNeural",
    "ja-JP-NanamiNeural", "ko-KR-SunHiNeural",
]
SYNTH_TIMEOUT = float(os.environ.get("TTS_SYNTH_TIMEOUT", "10"))

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s %(levelname)s %(message)s",
    stream=sys.stdout,
)
LOG = logging.getLogger("edge-neural-tts")

try:
    sys.stdout.reconfigure(line_buffering=True)  # 让平台 pump 立刻拿到日志行
except Exception:
    pass


class State:
    """平台要观测的运行时数据，全部本地生成、确定、无需联网。"""

    def __init__(self) -> None:
        self.started = time.time()
        self.lock = threading.Lock()
        self.ok = 0
        self.failed = 0
        self.last_ms: int | None = None
        self.online: bool | None = None

    def snapshot(self) -> dict:
        with self.lock:
            return {
                "engine": "edge-tts",
                "version": ENGINE_VERSION,
                "uptimeSec": int(time.time() - self.started),
                "synthOk": self.ok,
                "synthFailed": self.failed,
                "lastSynthMs": self.last_ms,
                "online": self.online,
                "defaultVoice": DEFAULT_VOICE,
                "synthTimeoutSec": SYNTH_TIMEOUT,
            }

    def record(self, ok: bool, ms: int) -> None:
        with self.lock:
            self.last_ms = ms
            if ok:
                self.ok += 1
                self.online = True
            else:
                self.failed += 1
                self.online = False


STATE = State()


async def _synthesize(text: str, voice: str, rate: str) -> bytes:
    buf = bytearray()
    comm = edge_tts.Communicate(text, voice, rate=rate)
    async for chunk in comm.stream():
        if chunk.get("type") == "audio" and chunk.get("data"):
            buf.extend(chunk["data"])
    if not buf:
        raise RuntimeError("引擎返回空音频（文本为空或被上游拒绝）")
    return bytes(buf)


async def _list_voices() -> list[str]:
    voices = await edge_tts.list_voices()
    return [v["ShortName"] for v in voices]


class Handler(BaseHTTPRequestHandler):
    server_version = "EdgeNeuralTTS/1.0"
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt: str, *args) -> None:
        LOG.info("%s %s", self.address_string(), fmt % args)

    def _send(self, code: int, body: bytes, ctype: str) -> None:
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def _json(self, code: int, obj: dict) -> None:
        self._send(code, json.dumps(obj, ensure_ascii=False).encode("utf-8"),
                   "application/json; charset=utf-8")

    # ---- 健康 / 状态：不联网，恒快 ----
    def _health(self) -> None:
        s = STATE.snapshot()
        self._json(200, {
            "status": "ok", "engine": s["engine"], "version": s["version"],
            "uptimeSec": s["uptimeSec"], "voice": DEFAULT_VOICE,
        })

    def _status(self) -> None:
        self._json(200, STATE.snapshot())

    def do_GET(self) -> None:
        path = self.path.split("?", 1)[0].rstrip("/") or "/"
        if path in ("/health", "/healthz"):
            self._health()
        elif path == "/status":
            self._status()
        elif path == "/":
            self._json(200, {
                "service": "Edge Neural TTS",
                "engine": "edge-tts",
                "version": ENGINE_VERSION,
                "endpoints": ["/health", "/status", "/voices", "POST /tts"],
            })
        elif path == "/voices":
            try:
                names = asyncio.run(asyncio.wait_for(_list_voices(), timeout=6))
                self._json(200, {"source": "live", "voices": names})
            except Exception as exc:
                LOG.warning("list_voices 联网不可用，回落内置清单: %s", type(exc).__name__)
                self._json(200, {"source": "fallback", "voices": FALLBACK_VOICES,
                                 "note": "联网不可用，回落内置清单"})
        else:
            self._json(404, {"error": "not found", "path": path})

    # ---- 合成 ----
    def do_POST(self) -> None:
        path = self.path.split("?", 1)[0].rstrip("/")
        if path not in ("/tts", "/v1/audio/speech"):
            self._json(404, {"error": "not found", "path": path})
            return
        try:
            length = int(self.headers.get("Content-Length", "0") or "0")
        except ValueError:
            length = 0
        if length <= 0 or length > 65536:
            self._json(400, {"error": "请求体须为 1..65536 字节的 JSON"})
            return
        try:
            req = json.loads(self.rfile.read(length).decode("utf-8"))
        except Exception as exc:
            self._json(400, {"error": f"JSON 解析失败: {exc}"})
            return
        text = (req.get("text") or req.get("input") or "").strip()
        voice = req.get("voice") or DEFAULT_VOICE
        rate = req.get("rate") or "+0%"
        if not text:
            self._json(400, {"error": "text/input 不能为空"})
            return

        started = time.time()
        try:
            audio = asyncio.run(asyncio.wait_for(
                _synthesize(text, voice, rate), timeout=SYNTH_TIMEOUT))
            ms = int((time.time() - started) * 1000)
            STATE.record(True, ms)
            LOG.info("synth ok voice=%s chars=%d bytes=%d ms=%d",
                     voice, len(text), len(audio), ms)
            self._send(200, audio, "audio/mpeg")
        except Exception as exc:  # noqa: BLE001 - 失败原因要完整进日志与响应
            ms = int((time.time() - started) * 1000)
            STATE.record(False, ms)
            reason = f"{type(exc).__name__}: {exc}"
            LOG.error("synth failed voice=%s chars=%d ms=%d reason=%s",
                      voice, len(text), ms, reason)
            self._json(503, {
                "error": "语音合成失败（多为外网不可达或上游拒绝）",
                "reason": reason,
                "hint": "本地引擎已就绪；/health 仍为 ok。检查能否访问微软 Edge 语音端点。",
            })


def _bye(signum, _frame) -> None:
    LOG.info("received signal %s, shutting down", signum)
    raise SystemExit(0)


def main() -> int:
    ap = argparse.ArgumentParser(description="Edge Neural TTS 常驻封装")
    ap.add_argument("--host", default="127.0.0.1")
    ap.add_argument("--port", type=int, default=int(os.environ.get("TTS_PORT", "8109")))
    ap.add_argument("--probe", action="store_true",
                    help="只打印 edge-tts 版本后退出，不联网、不监听")
    args = ap.parse_args()
    if args.probe:
        print(f"edge-tts {ENGINE_VERSION}")
        return 0

    signal.signal(signal.SIGTERM, _bye)
    signal.signal(signal.SIGINT, _bye)

    httpd = ThreadingHTTPServer((args.host, args.port), Handler)
    httpd.daemon_threads = True
    LOG.info("Edge Neural TTS ready: engine=edge-tts version=%s host=%s port=%d "
             "health=/health voice=%s synthTimeout=%ss",
             ENGINE_VERSION, args.host, args.port, DEFAULT_VOICE, SYNTH_TIMEOUT)
    try:
        httpd.serve_forever(poll_interval=0.4)
    except (KeyboardInterrupt, SystemExit):
        pass
    finally:
        httpd.server_close()
        LOG.info("Edge Neural TTS stopped")
    return 0


if __name__ == "__main__":
    sys.exit(main())
