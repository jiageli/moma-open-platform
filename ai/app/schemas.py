"""Request schemas and input length/safety validation."""
from __future__ import annotations

from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field, field_validator, model_validator

MAX_MESSAGES = 24
MAX_MESSAGE_CHARS = 8000
MAX_TOTAL_CHARS = 32000
MAX_QUERY_CHARS = 4000
MAX_PROBE_PROMPT_CHARS = 1000
MAX_CANDIDATES = 30
MAX_INTENTS = 50


class ChatMessage(BaseModel):
    model_config = ConfigDict(extra="ignore")

    role: Literal["system", "user", "assistant"]
    content: str = Field(min_length=1, max_length=MAX_MESSAGE_CHARS)

    @field_validator("content")
    @classmethod
    def content_not_blank(cls, value: str) -> str:
        if not value or not value.strip():
            raise ValueError("content 不能为空")
        return value


def _validate_message_list(messages: list[ChatMessage], *, max_items: int = MAX_MESSAGES) -> None:
    if len(messages) < 1:
        raise ValueError("messages 至少包含一条消息")
    if len(messages) > max_items:
        raise ValueError(f"messages 最多允许 {max_items} 条")
    total = sum(len(item.content) for item in messages)
    if total > MAX_TOTAL_CHARS:
        raise ValueError(f"messages 总长度不能超过 {MAX_TOTAL_CHARS} 个字符")


class TrialRequest(BaseModel):
    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    messages: list[ChatMessage] = Field(min_length=1, max_length=MAX_MESSAGES)
    modelId: str | None = Field(default=None, max_length=128)
    model_id: str | None = Field(default=None, max_length=128)
    model: str | None = Field(default=None, max_length=128)
    temperature: float = Field(default=0.3, ge=0, le=2)
    maxTokens: int | None = Field(default=None, ge=1, le=4096)
    max_tokens: int | None = Field(default=None, ge=1, le=4096)
    stream: bool = False

    @model_validator(mode="after")
    def validate_total(self) -> "TrialRequest":
        _validate_message_list(self.messages)
        return self

    @property
    def requested_model(self) -> str | None:
        return (self.modelId or self.model_id or self.model or "").strip() or None

    def effective_max_tokens(self, default: int) -> int:
        if self.maxTokens is not None:
            return self.maxTokens
        if self.max_tokens is not None:
            return self.max_tokens
        return max(1, min(4096, default))


class ChatCompletionRequest(BaseModel):
    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    model: str | None = Field(default=None, max_length=128)
    modelId: str | None = Field(default=None, max_length=128)
    messages: list[ChatMessage] = Field(min_length=1, max_length=MAX_MESSAGES)
    temperature: float = Field(default=0.7, ge=0, le=2)
    max_tokens: int | None = Field(default=None, ge=1, le=4096)
    maxTokens: int | None = Field(default=None, ge=1, le=4096)
    stream: bool = False
    stream_options: dict[str, Any] | None = None

    @model_validator(mode="after")
    def validate_total(self) -> "ChatCompletionRequest":
        _validate_message_list(self.messages)
        return self

    @property
    def requested_model(self) -> str | None:
        return (self.model or self.modelId or "").strip() or None

    def effective_max_tokens(self, default: int) -> int:
        if self.max_tokens is not None:
            return self.max_tokens
        if self.maxTokens is not None:
            return self.maxTokens
        return max(1, min(4096, default))


class RoutePreviewRequest(BaseModel):
    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    query: str | None = Field(default=None, max_length=MAX_QUERY_CHARS)
    input: str | None = Field(default=None, max_length=MAX_QUERY_CHARS)
    routePref: Any = None
    route_pref: Any = None
    preferenceId: str | None = Field(default=None, max_length=128)
    candidates: list[Any] | None = None
    ruleCandidates: list[Any] | None = None
    models: list[Any] | None = None
    intents: list[Any] | None = None

    @model_validator(mode="after")
    def validate_route(self) -> "RoutePreviewRequest":
        text = (self.query or self.input or "").strip()
        if not text:
            raise ValueError("query 或 input 不能为空")
        for name, value in (
            ("candidates", self.candidates),
            ("ruleCandidates", self.ruleCandidates),
            ("models", self.models),
        ):
            if value is not None and len(value) > MAX_CANDIDATES:
                raise ValueError(f"{name} 最多允许 {MAX_CANDIDATES} 项")
        if self.intents is not None and len(self.intents) > MAX_INTENTS:
            raise ValueError(f"intents 最多允许 {MAX_INTENTS} 项")
        if isinstance(self.routePref, str) and len(self.routePref) > 1000:
            raise ValueError("routePref 文本不能超过 1000 个字符")
        return self

    @property
    def text(self) -> str:
        return (self.query or self.input or "").strip()

    @property
    def preference(self) -> Any:
        return self.routePref if self.routePref is not None else self.route_pref

    @property
    def candidate_source(self) -> Any:
        if self.candidates is not None:
            return self.candidates
        if self.ruleCandidates is not None:
            return self.ruleCandidates
        return self.models


class ProbeRequest(BaseModel):
    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    modelId: str | None = Field(default=None, max_length=128)
    model_id: str | None = Field(default=None, max_length=128)
    model: str | None = Field(default=None, max_length=128)
    prompt: str | None = Field(default=None, max_length=MAX_PROBE_PROMPT_CHARS)
    messages: list[ChatMessage] | None = None
    maxTokens: int | None = Field(default=None, ge=1, le=1024)
    max_tokens: int | None = Field(default=None, ge=1, le=1024)
    stream: bool = False

    @model_validator(mode="after")
    def validate_probe(self) -> "ProbeRequest":
        if self.prompt is not None and not self.prompt.strip():
            raise ValueError("prompt 不能为空")
        if self.messages is not None:
            _validate_message_list(self.messages, max_items=8)
        return self

    @property
    def requested_model(self) -> str | None:
        return (self.modelId or self.model_id or self.model or "").strip() or None

    def effective_max_tokens(self) -> int:
        if self.maxTokens is not None:
            return self.maxTokens
        if self.max_tokens is not None:
            return self.max_tokens
        return 16
