"""FastAPI entrypoint for the MoMA AI service."""
from __future__ import annotations

import json
import logging
import time
import uuid
from typing import Any, AsyncIterator

import httpx
from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse, StreamingResponse
from starlette.exceptions import HTTPException as StarletteHTTPException

from .config import Settings
from .llm import LLMClient, normalize_usage, redact_reply, redact_text, zero_usage
from .prompts import BOUNDARY_LABEL, EXECUTION_NOTE, SAFETY_NOTICE
from .schemas import ChatCompletionRequest, ProbeRequest, RoutePreviewRequest, TrialRequest
from .services import (
    BOUNDARY_NOTE,
    BOUNDARY_NOTE_DEGRADED,
    build_chat_messages,
    build_trial_messages,
    make_boundary,
    now_iso,
    run_chat_completion,
    run_intent_route,
    run_probe,
    run_trial,
)

logger = logging.getLogger("moma_ai")

_HTTP_CODES = {
    400: "BAD_REQUEST",
    403: "FORBIDDEN",
    404: "NOT_FOUND",
    405: "METHOD_NOT_ALLOWED",
    413: "PAYLOAD_TOO_LARGE",
    422: "VALIDATION_FAILED",
    429: "RATE_LIMITED",
    500: "INTERNAL",
}


def _request_id(request: Request) -> str:
    state_id = getattr(request.state, "request_id", None)
    if state_id:
        return str(state_id)
    header = (
        request.headers.get("X-Request-Id")
        or request.headers.get("X-Request-ID")
        or request.headers.get("X-Correlation-Id")
        or ""
    ).strip()
    if header:
        return header[:128]
    return "req_" + uuid.uuid4().hex[:20]


def _error_response(
    request: Request,
    status_code: int,
    message: str,
    *,
    code: str | None = None,
    fields: list[dict] | None = None,
    details: Any = None,
) -> JSONResponse:
    request_id = _request_id(request)
    error_code = code or _HTTP_CODES.get(status_code, "INTERNAL")
    body = {
        "error": {
            "code": error_code,
            "message": message,
            "details": details,
            "fields": fields or [],
        },
        "requestId": request_id,
        "timestamp": now_iso(),
        "status": "error",
        "degraded": False,
        "needsReview": True,
        "detail": message,
    }
    response = JSONResponse(status_code=status_code, content=body)
    response.headers["X-Request-Id"] = request_id
    return response


def _sse(payload: Any) -> str:
    return "data: " + json.dumps(payload, ensure_ascii=False) + "\n\n"


def _sse_done() -> str:
    return "data: [DONE]\n\n"


async def _stream_trial(
    req: TrialRequest, settings: Settings, llm: LLMClient
) -> AsyncIterator[str]:
    started = time.perf_counter()
    requested = req.requested_model or settings.model
    if not settings.model_configured:
        reason = "未配置模型密钥（MOMA_LLM_API_KEY），无法调用真实模型"
        yield _sse(
            {
                "reply": "",
                "actualModel": None,
                "configuredModel": settings.model,
                "model": settings.model,
                "modelRequested": requested,
                "status": "degraded",
                "degraded": True,
                "degradedReason": reason,
                "latencyMs": 0,
                "usage": zero_usage(),
                "needsReview": True,
                "boundary": make_boundary(
                    settings, settings.model, real_model=False, note=BOUNDARY_NOTE_DEGRADED
                ),
                "safetyNotice": SAFETY_NOTICE,
            }
        )
        yield _sse_done()
        return
    messages = build_trial_messages(req.messages)
    model = settings.model
    async for event in llm.stream_chat(
        messages,
        temperature=req.temperature,
        max_tokens=req.effective_max_tokens(settings.max_tokens),
    ):
        event_type = event.get("type")
        if event_type == "chunk":
            model = str(event.get("model") or model)
            piece = redact_reply(event.get("content") or "", settings.api_key)
            if not piece:
                continue
            yield _sse(
                {
                    "object": "chat.completion.chunk",
                    "model": model,
                    "choices": [
                        {
                            "index": 0,
                            "delta": {"role": "assistant", "content": piece},
                            "finish_reason": None,
                        }
                    ],
                    "status": "ok",
                    "degraded": False,
                    "needsReview": True,
                }
            )
        elif event_type == "done":
            model = str(event.get("model") or model)
            reply = redact_reply(event.get("content") or "", settings.api_key).strip()
            if not reply:
                reason = "上游模型流式返回空回复，已诚实降级"
                yield _sse(
                    {
                        "reply": "",
                        "actualModel": model,
                        "configuredModel": settings.model,
                        "model": model,
                        "modelRequested": requested,
                        "status": "degraded",
                        "degraded": True,
                        "degradedReason": reason,
                        "latencyMs": event.get("latency_ms") or 0,
                        "usage": zero_usage(),
                        "needsReview": True,
                        "boundary": make_boundary(
                            settings, model, real_model=False, note=BOUNDARY_NOTE_DEGRADED
                        ),
                        "safetyNotice": SAFETY_NOTICE,
                    }
                )
                yield _sse_done()
                return
            yield _sse(
                {
                    "object": "chat.completion.chunk",
                    "model": model,
                    "reply": reply,
                    "actualModel": model,
                    "configuredModel": settings.model,
                    "modelRequested": requested,
                    "choices": [
                        {
                            "index": 0,
                            "delta": {},
                            "finish_reason": event.get("finish_reason") or "stop",
                            "message": {"role": "assistant", "content": reply},
                        }
                    ],
                    "usage": normalize_usage(event.get("usage")),
                    "status": "ok",
                    "degraded": False,
                    "degradedReason": None,
                    "latencyMs": event.get("latency_ms") or 0,
                    "needsReview": True,
                    "boundary": make_boundary(settings, model, real_model=True),
                    "safetyNotice": SAFETY_NOTICE,
                }
            )
            yield _sse_done()
            return
        else:
            reason = redact_text(event.get("error_message") or "上游模型调用失败", settings.api_key)
            yield _sse(
                {
                    "reply": "",
                    "actualModel": None,
                    "configuredModel": settings.model,
                    "model": model,
                    "modelRequested": requested,
                    "status": "degraded",
                    "degraded": True,
                    "degradedReason": reason,
                    "latencyMs": event.get("latency_ms") or 0,
                    "usage": zero_usage(),
                    "needsReview": True,
                    "boundary": make_boundary(
                        settings, model, real_model=False, note=BOUNDARY_NOTE_DEGRADED
                    ),
                    "safetyNotice": SAFETY_NOTICE,
                }
            )
            yield _sse_done()
            return


async def _stream_chat(
    req: ChatCompletionRequest, settings: Settings, llm: LLMClient
) -> AsyncIterator[str]:
    completion_id = "chatcmpl-" + uuid.uuid4().hex[:24]
    created = int(time.time())
    requested = req.requested_model or settings.model
    if not settings.model_configured:
        reason = "未配置模型密钥（MOMA_LLM_API_KEY），无法调用真实模型"
        yield _sse(
            {
                "id": completion_id,
                "object": "chat.completion.chunk",
                "created": created,
                "model": settings.model,
                "modelRequested": requested,
                "choices": [],
                "status": "degraded",
                "degraded": True,
                "degradedReason": reason,
                "needsReview": True,
                "boundary": make_boundary(
                    settings, settings.model, real_model=False, note=BOUNDARY_NOTE_DEGRADED
                ),
                "safetyNotice": SAFETY_NOTICE,
            }
        )
        yield _sse_done()
        return
    messages = build_chat_messages(req.messages)
    model = settings.model
    async for event in llm.stream_chat(
        messages,
        temperature=req.temperature,
        max_tokens=req.effective_max_tokens(settings.max_tokens),
    ):
        event_type = event.get("type")
        if event_type == "chunk":
            model = str(event.get("model") or model)
            piece = redact_reply(event.get("content") or "", settings.api_key)
            if not piece:
                continue
            yield _sse(
                {
                    "id": completion_id,
                    "object": "chat.completion.chunk",
                    "created": created,
                    "model": model,
                    "choices": [
                        {
                            "index": 0,
                            "delta": {"role": "assistant", "content": piece},
                            "finish_reason": None,
                        }
                    ],
                    "status": "ok",
                    "degraded": False,
                    "needsReview": True,
                }
            )
        elif event_type == "done":
            model = str(event.get("model") or model)
            usage = normalize_usage(event.get("usage"))
            yield _sse(
                {
                    "id": completion_id,
                    "object": "chat.completion.chunk",
                    "created": created,
                    "model": model,
                    "modelRequested": requested,
                    "configuredModel": settings.model,
                    "choices": [
                        {
                            "index": 0,
                            "delta": {},
                            "finish_reason": event.get("finish_reason") or "stop",
                        }
                    ],
                    "usage": usage,
                    "status": "ok",
                    "degraded": False,
                    "degradedReason": None,
                    "latencyMs": event.get("latency_ms") or 0,
                    "needsReview": True,
                    "boundary": make_boundary(settings, model, real_model=True),
                    "safetyNotice": SAFETY_NOTICE,
                }
            )
            yield _sse_done()
            return
        else:
            reason = redact_text(event.get("error_message") or "上游模型调用失败", settings.api_key)
            yield _sse(
                {
                    "id": completion_id,
                    "object": "chat.completion.chunk",
                    "created": created,
                    "model": model,
                    "modelRequested": requested,
                    "choices": [],
                    "status": "degraded",
                    "degraded": True,
                    "degradedReason": reason,
                    "needsReview": True,
                    "boundary": make_boundary(
                        settings, model, real_model=False, note=BOUNDARY_NOTE_DEGRADED
                    ),
                    "safetyNotice": SAFETY_NOTICE,
                }
            )
            yield _sse_done()
            return


def create_app(
    settings: Settings | None = None,
    transport: httpx.AsyncBaseTransport | None = None,
) -> FastAPI:
    resolved = settings or Settings.from_env()
    app = FastAPI(
        title="MoMA AI Service",
        description="真实模型在线试用、意图识别与路由预演、模型探测与统一推理服务",
        version=resolved.service_version,
    )
    app.state.settings = resolved
    app.state.llm = LLMClient(resolved, transport=transport)

    @app.middleware("http")
    async def request_context(request: Request, call_next):
        request_id = _request_id(request)
        request.state.request_id = request_id
        started = time.perf_counter()
        try:
            response = await call_next(request)
        except Exception:
            logger.exception(
                "ai_request_error requestId=%s method=%s path=%s",
                request_id,
                request.method,
                request.url.path,
            )
            response = _error_response(
                request, 500, "AI 服务内部错误，请稍后重试"
            )
        response.headers["X-Request-Id"] = request_id
        elapsed = max(0, int(round((time.perf_counter() - started) * 1000)))
        logger.info(
            "ai_request requestId=%s method=%s path=%s status=%s latencyMs=%s",
            request_id,
            request.method,
            request.url.path,
            getattr(response, "status_code", 0),
            elapsed,
        )
        return response

    @app.exception_handler(RequestValidationError)
    async def validation_handler(request: Request, exc: RequestValidationError):
        fields = []
        for item in exc.errors():
            location = [str(part) for part in item.get("loc", []) if part != "body"]
            fields.append(
                {
                    "field": ".".join(location) or "body",
                    "type": str(item.get("type") or "validation_error"),
                    "message": str(item.get("msg") or "参数不合法"),
                }
            )
        return _error_response(
            request,
            422,
            "请求参数校验失败，请检查字段格式与长度限制",
            fields=fields,
        )

    @app.exception_handler(StarletteHTTPException)
    async def http_handler(request: Request, exc: StarletteHTTPException):
        message = str(exc.detail or "请求失败")
        return _error_response(request, exc.status_code, message)

    @app.exception_handler(Exception)
    async def generic_handler(request: Request, exc: Exception):
        logger.error(
            "ai_unhandled_error requestId=%s type=%s",
            _request_id(request),
            type(exc).__name__,
        )
        return _error_response(request, 500, "AI 服务内部错误，请稍后重试")

    async def health(request: Request) -> dict:
        current: Settings = request.app.state.settings
        payload = current.public_summary()
        payload.update(
            {
                "status": "ok" if current.model_configured else "degraded",
                "configured": current.model_configured,
                "capabilities": [
                    "model_trial",
                    "intent_route",
                    "model_probe",
                    "chat_completions",
                ],
                "needsReview": True,
                "boundary": {
                    "label": BOUNDARY_LABEL,
                    "demoData": True,
                    "realModel": False,
                    "needsReview": True,
                    "model": current.model,
                },
                "time": now_iso(),
            }
        )
        return payload

    async def models(request: Request) -> dict:
        current: Settings = request.app.state.settings
        return {
            "object": "list",
            "data": [
                {
                    "id": current.model,
                    "object": "model",
                    "created": int(time.time()),
                    "owned_by": "moma",
                }
            ],
            "status": "ok" if current.model_configured else "degraded",
            "model_configured": current.model_configured,
            "needsReview": True,
        }

    async def trial(req: TrialRequest, request: Request):
        current: Settings = request.app.state.settings
        llm: LLMClient = request.app.state.llm
        if req.stream:
            return StreamingResponse(
                _stream_trial(req, current, llm),
                media_type="text/event-stream",
                headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"},
            )
        return await run_trial(req, current, llm)

    async def intent_route(req: RoutePreviewRequest, request: Request):
        current: Settings = request.app.state.settings
        llm: LLMClient = request.app.state.llm
        return await run_intent_route(req, current, llm)

    async def probe(req: ProbeRequest, request: Request):
        current: Settings = request.app.state.settings
        llm: LLMClient = request.app.state.llm
        return await run_probe(req, current, llm)

    async def chat_completion(req: ChatCompletionRequest, request: Request):
        current: Settings = request.app.state.settings
        llm: LLMClient = request.app.state.llm
        if req.stream:
            return StreamingResponse(
                _stream_chat(req, current, llm),
                media_type="text/event-stream",
                headers={"Cache-Control": "no-cache", "X-Accel-Buffering": "no"},
            )
        return await run_chat_completion(req, current, llm)

    app.add_api_route("/health", health, methods=["GET"], name="health")
    app.add_api_route(
        "/moma-ai/api/v1/health", health, methods=["GET"], name="health_prefixed"
    )
    app.add_api_route("/", health, methods=["GET"], name="root")
    app.add_api_route("/v1/models", models, methods=["GET"], name="models")

    for path in (
        "/v1/trial",
        "/v1/model-trial",
        "/moma-ai/api/v1/model-trial",
        "/moma-ai/api/v1/trial",
    ):
        app.add_api_route(path, trial, methods=["POST"], name="trial_" + path.strip("/").replace("/", "_"))
    for path in (
        "/v1/intent-route",
        "/v1/model-intent-route",
        "/moma-ai/api/v1/intent-route",
        "/moma-ai/api/v1/model-intent-route",
    ):
        app.add_api_route(
            path,
            intent_route,
            methods=["POST"],
            name="intent_" + path.strip("/").replace("/", "_"),
        )
    for path in (
        "/v1/probe",
        "/v1/model-probe",
        "/moma-ai/api/v1/model-probe",
        "/moma-ai/api/v1/probe",
    ):
        app.add_api_route(
            path,
            probe,
            methods=["POST"],
            name="probe_" + path.strip("/").replace("/", "_"),
        )
    for path in (
        "/v1/chat/completions",
        "/moma-ai/api/v1/chat/completions",
    ):
        app.add_api_route(
            path,
            chat_completion,
            methods=["POST"],
            name="chat_" + path.strip("/").replace("/", "_"),
        )

    return app


app = create_app()
