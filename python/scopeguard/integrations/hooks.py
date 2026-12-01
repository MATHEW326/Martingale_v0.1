"""Python-side adapters for forwarding typed findings to external tools."""

from collections.abc import Callable, Iterable

from ..models import Finding

FindingConsumer = Callable[[Finding], None]


def emit_findings(findings: Iterable[Finding], consumer: FindingConsumer) -> int:
    """Send findings to a consumer without exposing the Go bridge."""
    count = 0
    for finding in findings:
        consumer(finding)
        count += 1
    return count
