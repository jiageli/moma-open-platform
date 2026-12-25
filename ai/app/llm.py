"""OpenAI-compatible upstream client with real timing, retry and safe errors."""
from __future__ import annotations

import asyncio
import json
import re
import time
from dataclasses import dataclass, field
from typing import Any, AsyncIterator

import httpx

from .config import Settings

MAX_RESPONSE_BYTES = 4 * 1024 * 1024
RETRY_BACKOFF_SECONDS = 0.15

_SCRUB_PATTERNS = (
    (re.compile(r"sk-[A-Za-z0-9_\-]{6,}"), "[REDACTED]"),
    (re.compile(r"(?i)Bearer\s+[A-Za-z0-9._\-]+"), "Bearer [REDACTED]"),
    (re.compile(r"(?i)(mysql|postgres(?:ql)?)://[^\s\"']+"), r"\1://[REDACTED]"),
    (re.compile(r"(?i)(api[_-]?key|token|secret)\s*[:=]\s*[^\s,;\"']+"), r"\1=[REDACTED]"),
)


def redact_text(text: Any, secret: str = "") -> str:
    value = "" if text is None else str(text)
    if not value:
        return ""
    if secret:
        value = value.replace(secret, "[REDACTED]")
    for pattern, replacement in _SCRUB_PATTERNS:
        value = pattern.sub(replacement, value)
    return value


def redact_reply(text: Any, secret: str = "") -> str:
    value = "" if text is None else str(text)
    if not value:
        return ""
    if secret:
        value = value.replace(secret, "[REDACTED]")
    value = re.sub(r"sk-[A-Za-z0-9_\-]{6,}", "[REDACTED]", value)
    value = re.sub(r"(?i)Bearer\s+[A-Za-z0-9._\-]+", "Bearer [REDACTED]", value)
    return value


def _to_int(value: Any) -> int:
    if isinstance(value, bool):
        return 0
    if isinstance(value, (int, float)):
        return max(0, int(value))
    try:
        return max(0, int(float(str(value))))
    except (TypeError, ValueError):
        return 0


def normalize_usage(raw: Any) -> dict:
    source = raw if isinstance(raw, dict) else {}
    prompt = _to_int(source.get("prompt_tokens", source.get("promptTokens", 0)))
    completion = _to_int(source.get("completion_tokens", source.get("completionTokens", 0)))
    total_raw = source.get("total_tokens", source.get("totalTokens"))
    total = _to_int(total_raw) if total_raw is not None else 0
    if total <= 0:
        total = prompt + completion
    return {
        "promptTokens": prompt,
        "completionTokens": completion,
        "totalTokens": total,
        "prompt_tokens": prompt,
        "completion_tokens": completion,
        "total_tokens": total,
    }


def zero_usage() -> dict:
    return normalize_usage({})


@dataclass
class LLMOutcome:
    ok: bool
    content: str = ""
    model: str = ""
    usage: dict = field(default_factory=zero_usage)
    latency_ms: int = 0
    ttft_ms: int = 0
    finish_reason: str = "stop"
    error_kind: str = ""
    error_message: str = ""
    http_status: int | None = None
    attempts: int = 1


class LLMClient:
    """Async upstream client. A custom httpx transport may be injected in tests."""

    def __init__(self, settings: Settings, transport: httpx.AsyncBaseTransport | None = None):
        self.settings = settings
        self.transport = transport

    def _timeout(self) -> httpx.Timeout:
        settings = self.settings
        return httpx.Timeout(
            timeout=settings.timeout_seconds,
            connect=min(settings.connect_timeout_seconds, settings.timeout_seconds),
            read=settings.timeout_seconds,
            write=min(10.0, settings.timeout_seconds),
            pool=min(10.0, settings.timeout_seconds),
        )

    def _headers(self) -> dict[str, str]:
        headers = {
            "Content-Type": "application/json",
            "Accept": "application/json",
        }
        if self.settings.api_key:
            headers["Authorization"] = f"Bearer {self.settings.api_key}"
        return headers

    def _payload(
        self,
        messages: list[dict],
        temperature: float,
        max_tokens: int,
        stream: bool = False,
    ) -> dict:
        payload: dict[str, Any] = {
            "model": self.settings.model,
            "messages": messages,
            "temperature": temperature,
            "max_tokens": max_tokens,
            "stream": stream,
        }
        return payload

    def _client(self) -> httpx.AsyncClient:
        return httpx.AsyncClient(transport=self.transport, timeout=self._timeout())

    @staticmethod
    def _elapsed_ms(started: float) -> int:
        return max(0, int(round((time.perf_counter() - started) * 1000)))

    def _error(
        self,
        error_kind: str,
        message: str,
        *,
        latency_ms: int = 0,
        http_status: int | None = None,
        attempts: int = 1,
        actual_model: str = "",
    ) -> LLMOutcome:
        return LLMOutcome(
            ok=False,
            content="",
            model=actual_model,
            usage=zero_usage(),
            latency_ms=latency_ms,
            ttft_ms=latency_ms,
            finish_reason="error",
            error_kind=error_kind,
            error_message=redact_text(message, self.settings.api_key),
            http_status=http_status,
            attempts=attempts,
        )

    def _upstream_error_message(self, status_code: int, body: bytes) -> str:
        text = body.decode("utf-8", errors="replace").strip()
        detail = ""
        if text:
            try:
                parsed = json.loads(text)
            except Exception:
                parsed = None
            if isinstance(parsed, dict):
                err = parsed.get("error")
                if isinstance(err, dict):
                    detail = str(err.get("message") or err.get("code") or "")
                elif isinstance(err, str):
                    detail = err
                else:
                    detail = str(parsed.get("message") or parsed.get("detail") or "")
            else:
                detail = text
        detail = " ".join(detail.split())[:240]
        detail = redact_text(detail, self.settings.api_key)
        base = f"上游模型网关返回 HTTP {status_code}"
        return f"{base}：{detail}" if detail else base

    def _parse_completion(
        self,
        body: bytes,
        *,
        latency_ms: int,
        ttft_ms: int,
        attempts: int,
        allow_empty_content: bool = False,
    ) -> LLMOutcome:
        try:
            data = json.loads(body.decode("utf-8", errors="replace"))
        except Exception:
            return self._error(
                "invalid_json",
                "上游模型响应不是合法 JSON",
                latency_ms=latency_ms,
                attempts=attempts,
            )
        if not isinstance(data, dict):
            return self._error(
                "invalid_json",
                "上游模型响应结构不是 JSON 对象",
                latency_ms=latency_ms,
                attempts=attempts,
            )
        error_obj = data.get("error")
        if error_obj and not data.get("choices"):
            message = error_obj.get("message") if isinstance(error_obj, dict) else str(error_obj)
            return self._error(
                "upstream_error",
                f"上游模型返回错误：{message or '未知错误'}",
                latency_ms=latency_ms,
                attempts=attempts,
            )
        choices = data.get("choices")
        if not isinstance(choices, list) or not choices:
            return self._error(
                "invalid_response",
                "上游模型响应缺少 choices",
                latency_ms=latency_ms,
                attempts=attempts,
            )
        first = choices[0] if isinstance(choices[0], dict) else {}
        message = first.get("message") if isinstance(first.get("message"), dict) else {}
        content = message.get("content")
        usage = normalize_usage(data.get("usage"))
        finish_reason = str(first.get("finish_reason") or "stop")
        empty_accepted = allow_empty_content and usage["totalTokens"] > 0 and finish_reason in ("length", "stop")
        if content is None:
            if empty_accepted:
                content = ""
            else:
                return self._error(
                    "invalid_response",
                    "上游模型响应缺少 choices[0].message.content",
                    latency_ms=latency_ms,
                    attempts=attempts,
                )
        if not isinstance(content, str):
            content = str(content)
        if not content.strip():
            if empty_accepted:
                content = ""
            else:
                return self._error(
                    "empty_reply",
                    "上游模型返回空回复",
                    latency_ms=latency_ms,
                    attempts=attempts,
                )
        if usage["totalTokens"] <= 0:
            return self._error(
                "missing_usage",
                "上游模型响应缺少 token 用量",
                latency_ms=latency_ms,
                attempts=attempts,
                actual_model=redact_text(data.get("model") or "", self.settings.api_key),
            )
        model = str(data.get("model") or "").strip() or self.settings.model
        return LLMOutcome(
            ok=True,
            content=content,
            model=model,
            usage=usage,
            latency_ms=latency_ms,
            ttft_ms=ttft_ms,
            finish_reason=finish_reason,
            attempts=attempts,
        )

    async def _complete_once(
        self,
        messages: list[dict],
        temperature: float,
        max_tokens: int,
        measure_ttft: bool,
        attempts: int,
        *,
        allow_empty_content: bool = False,
    ) -> LLMOutcome:
        started = time.perf_counter()
        payload = self._payload(messages, temperature, max_tokens, stream=False)
        url = self.settings.chat_completions_url
        try:
            async with self._client() as client:
                if measure_ttft:
                    request = client.build_request(
                        "POST", url, headers=self._headers(), json=payload
                    )
                    response = await client.send(request, stream=True)
                    try:
                        status_code = response.status_code
                        if status_code < 200 or status_code >= 300:
                            body = await response.aread()
                            latency = max(1, self._elapsed_ms(started))
                            return self._error(
                                "http_error",
                                self._upstream_error_message(status_code, body),
                                latency_ms=latency,
                                http_status=status_code,
                                attempts=attempts,
                            )
                        first_chunk_at: float | None = None
                        chunks: list[bytes] = []
                        size = 0
                        async for chunk in response.aiter_bytes():
                            if not chunk:
                                continue
                            if first_chunk_at is None:
                                first_chunk_at = time.perf_counter()
                            chunks.append(chunk)
                            size += len(chunk)
                            if size > MAX_RESPONSE_BYTES:
                                latency = max(1, self._elapsed_ms(started))
                                return self._error(
                                    "response_too_large",
                                    "上游模型响应体过大，已中止读取",
                                    latency_ms=latency,
                                    attempts=attempts,
                                )
                        now = time.perf_counter()
                        latency = max(1, int(round((now - started) * 1000)))
                        ttft = max(
                            1,
                            int(round(((first_chunk_at or now) - started) * 1000)),
                        )
                        body = b"".join(chunks)
                        return self._parse_completion(
                            body,
                            latency_ms=latency,
                            ttft_ms=min(ttft, latency),
                            attempts=attempts,
                            allow_empty_content=allow_empty_content,
                        )
                    finally:
                        await response.aclose()
                response = await client.post(
                    url, headers=self._headers(), json=payload
                )
                latency = max(1, self._elapsed_ms(started))
                if response.status_code < 200 or response.status_code >= 300:
                    return self._error(
                        "http_error",
                        self._upstream_error_message(response.status_code, response.content),
                        latency_ms=latency,
                        http_status=response.status_code,
                        attempts=attempts,
                    )
                return self._parse_completion(
                    response.content,
                    latency_ms=latency,
                    ttft_ms=latency,
                    attempts=attempts,
                    allow_empty_content=allow_empty_content,
                )
        except httpx.TimeoutException:
            latency = max(1, self._elapsed_ms(started))
            return self._error(
                "timeout",
                f"上游模型响应超时（{self.settings.timeout_seconds:g}s）",
                latency_ms=latency,
                attempts=attempts,
            )
        except httpx.ConnectError:
            latency = max(1, self._elapsed_ms(started))
            return self._error(
                "connect_error",
                "无法连接上游模型网关",
                latency_ms=latency,
                attempts=attempts,
            )
        except httpx.HTTPError:
            latency = max(1, self._elapsed_ms(started))
            return self._error(
                "network_error",
                "上游模型网关网络异常",
                latency_ms=latency,
                attempts=attempts,
            )
        except Exception:
            latency = max(1, self._elapsed_ms(started))
            return self._error(
                "internal_error",
                "AI 服务处理上游响应时发生异常",
                latency_ms=latency,
                attempts=attempts,
            )

    async def complete(
        self,
        messages: list[dict],
        temperature: float,
        max_tokens: int,
        *,
        measure_ttft: bool = False,
        allow_empty_content: bool = False,
    ) -> LLMOutcome:
        if not self.settings.model_configured:
            return LLMOutcome(
                ok=False,
                content="",
                model="",
                usage=zero_usage(),
                latency_ms=0,
                ttft_ms=0,
                finish_reason="error",
                error_kind="missing_key",
                error_message="未配置模型密钥（MOMA_LLM_API_KEY），无法调用真实模型",
                attempts=0,
            )
        attempts = 0
        max_attempts = 1 + max(0, self.settings.max_retries)
        outcome: LLMOutcome | None = None
        while attempts < max_attempts:
            attempts += 1
            outcome = await self._complete_once(
                messages, temperature, max_tokens, measure_ttft, attempts,
                allow_empty_content=allow_empty_content,
            )
            if outcome.ok:
                return outcome
            if outcome.error_kind == "connect_error" and attempts < max_attempts:
                await asyncio.sleep(RETRY_BACKOFF_SECONDS * attempts)
                continue
            return outcome
        if outcome is None:
            outcome = self._error("internal_error", "AI 服务未获得上游响应")
        return outcome

    async def stream_chat(
        self,
        messages: list[dict],
        temperature: float,
        max_tokens: int,
    ) -> AsyncIterator[dict]:
        if not self.settings.model_configured:
            yield {
                "type": "error",
                "error_kind": "missing_key",
                "error_message": "未配置模型密钥（MOMA_LLM_API_KEY），无法调用真实模型",
                "latency_ms": 0,
            }
            return
        started = time.perf_counter()
        payload = self._payload(messages, temperature, max_tokens, stream=True)
        url = self.settings.chat_completions_url
        model = self.settings.model
        usage = zero_usage()
        pieces: list[str] = []
        raw_lines: list[str] = []
        finish_reason = "stop"
        first_token_at: float | None = None
        try:
            async with self._client() as client:
                async with client.stream(
                    "POST", url, headers=self._headers(), json=payload
                ) as response:
                    if response.status_code < 200 or response.status_code >= 300:
                        body = await response.aread()
                        latency = max(1, self._elapsed_ms(started))
                        yield {
                            "type": "error",
                            "error_kind": "http_error",
                            "error_message": self._upstream_error_message(
                                response.status_code, body
                            ),
                            "http_status": response.status_code,
                            "latency_ms": latency,
                        }
                        return
                    async for line in response.aiter_lines():
                        if not line:
                            continue
                        if not line.startswith("data:"):
                            if len(raw_lines) < 200:
                                raw_lines.append(line)
                            continue
                        data_text = line[5:].strip()
                        if data_text == "[DONE]":
                            break
                        try:
                            data = json.loads(data_text)
                        except Exception:
                            continue
                        if not isinstance(data, dict):
                            continue
                        if data.get("error"):
                            err = data.get("error")
                            msg = err.get("message") if isinstance(err, dict) else str(err)
                            latency = max(1, self._elapsed_ms(started))
                            yield {
                                "type": "error",
                                "error_kind": "upstream_error",
                                "error_message": redact_text(
                                    f"上游模型返回错误：{msg or '未知错误'}",
                                    self.settings.api_key,
                                ),
                                "latency_ms": latency,
                            }
                            return
                        if data.get("model"):
                            model = str(data.get("model"))
                        if isinstance(data.get("usage"), dict):
                            usage = normalize_usage(data.get("usage"))
                        choices = data.get("choices") or []
                        if not choices or not isinstance(choices[0], dict):
                            continue
                        choice = choices[0]
                        delta = choice.get("delta") if isinstance(choice.get("delta"), dict) else {}
                        piece = delta.get("content")
                        if isinstance(piece, str) and piece:
                            if first_token_at is None:
                                first_token_at = time.perf_counter()
                            pieces.append(piece)
                            yield {
                                "type": "chunk",
                                "content": piece,
                                "model": model,
                                "finish_reason": choice.get("finish_reason"),
                            }
                        if choice.get("finish_reason"):
                            finish_reason = str(choice.get("finish_reason"))
            content = "".join(pieces)
            if not content.strip() and raw_lines:
                candidate = "\n".join(raw_lines).encode("utf-8")
                parsed = self._parse_completion(
                    candidate,
                    latency_ms=max(1, self._elapsed_ms(started)),
                    ttft_ms=max(1, self._elapsed_ms(started)),
                    attempts=1,
                )
                if parsed.ok:
                    content = parsed.content
                    model = parsed.model
                    usage = parsed.usage
                    finish_reason = parsed.finish_reason
                    yield {"type": "chunk", "content": content, "model": model, "finish_reason": None}
            latency = max(1, self._elapsed_ms(started))
            if not content.strip():
                yield {
                    "type": "error",
                    "error_kind": "empty_reply",
                    "error_message": "上游模型流式返回空回复",
                    "latency_ms": latency,
                }
                return
            ttft = (
                max(1, int(round((first_token_at - started) * 1000)))
                if first_token_at
                else latency
            )
            yield {
                "type": "done",
                "content": content,
                "model": model,
                "usage": usage,
                "latency_ms": latency,
                "ttft_ms": min(ttft, latency),
                "finish_reason": finish_reason,
            }
        except httpx.TimeoutException:
            yield {
                "type": "error",
                "error_kind": "timeout",
                "error_message": f"上游模型响应超时（{self.settings.timeout_seconds:g}s）",
                "latency_ms": max(1, self._elapsed_ms(started)),
            }
        except httpx.ConnectError:
            yield {
                "type": "error",
                "error_kind": "connect_error",
                "error_message": "无法连接上游模型网关",
                "latency_ms": max(1, self._elapsed_ms(started)),
            }
        except httpx.HTTPError:
            yield {
                "type": "error",
                "error_kind": "network_error",
                "error_message": "上游模型网关网络异常",
                "latency_ms": max(1, self._elapsed_ms(started)),
            }
        except Exception:
            yield {
                "type": "error",
                "error_kind": "internal_error",
                "error_message": "AI 服务处理上游响应时发生异常",
                "latency_ms": max(1, self._elapsed_ms(started)),
            }
