from dataclasses import dataclass
from typing import Mapping


@dataclass(frozen=True)
class Baseline:
    status_code: int
    headers: Mapping[str, list[str]]
    body: bytes
    duration_seconds: float

    @classmethod
    def from_payload(cls, payload):
        import base64

        return cls(
            status_code=payload["StatusCode"],
            headers=payload["Headers"],
            body=base64.b64decode(payload.get("Body", "")),
            duration_seconds=payload["Duration"] / 1_000_000_000,
        )


@dataclass(frozen=True)
class Finding:
    probe_name: str
    severity: str
    summary: str
    evidence: str

    @classmethod
    def from_payload(cls, payload):
        return cls(
            probe_name=payload["ProbeName"],
            severity=payload["Severity"],
            summary=payload["Summary"],
            evidence=payload["Evidence"],
        )

    def to_prompt_context(self):
        return f"[{self.severity}] {self.summary}: {self.evidence}"
