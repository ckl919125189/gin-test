#!/usr/bin/env python3
"""Convert CodeQL SARIF output into a Markdown vulnerability report."""

from __future__ import annotations

import argparse
import html
import json
import os
import sys
from collections import Counter
from dataclasses import dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Any
from urllib.parse import unquote, urlparse


SEVERITIES = ("Critical", "High", "Medium", "Low", "Note", "Unknown")
SEVERITY_RANK = {severity: rank for rank, severity in enumerate(SEVERITIES)}


@dataclass(frozen=True)
class Finding:
    severity: str
    rule_id: str
    title: str
    message: str
    location: str
    help_uri: str


def clean_text(value: Any) -> str:
    """Collapse whitespace so values cannot break the Markdown layout."""
    if value is None:
        return ""
    return " ".join(str(value).split())


def markdown_text(value: Any) -> str:
    """Escape untrusted SARIF text for a Markdown table or paragraph."""
    escaped = html.escape(clean_text(value), quote=False)
    return escaped.replace("|", r"\|")


def markdown_code(value: Any) -> str:
    """Render a short value as safe inline code."""
    return f"`{markdown_text(value).replace('`', '&#96;')}`"


def safe_url(value: Any) -> str:
    """Only allow HTTP(S) links from SARIF metadata."""
    url = clean_text(value)
    parsed = urlparse(url)
    if parsed.scheme in {"http", "https"} and parsed.netloc:
        return url
    return ""


def message_text(message: Any) -> str:
    if isinstance(message, dict):
        return clean_text(message.get("text") or message.get("markdown"))
    return clean_text(message)


def rule_index(run: dict[str, Any], result: dict[str, Any]) -> int | None:
    value = result.get("ruleIndex")
    if isinstance(value, int) and value >= 0:
        return value
    return None


def collect_rules(run: dict[str, Any]) -> list[dict[str, Any]]:
    tool = run.get("tool") or {}
    driver = tool.get("driver") or {}
    rules = list(driver.get("rules") or [])
    for extension in tool.get("extensions") or []:
        rules.extend(extension.get("rules") or [])
    return [rule for rule in rules if isinstance(rule, dict)]


def find_rule(
    run: dict[str, Any],
    rules: list[dict[str, Any]],
    result: dict[str, Any],
) -> dict[str, Any]:
    index = rule_index(run, result)
    if index is not None and index < len(rules):
        return rules[index]

    rule_id = clean_text(result.get("ruleId"))
    if rule_id:
        for rule in rules:
            if clean_text(rule.get("id")) == rule_id:
                return rule
    return {}


def numeric_security_severity(*objects: dict[str, Any]) -> float | None:
    for obj in objects:
        properties = obj.get("properties") or {}
        raw = properties.get("security-severity")
        if raw is None:
            continue
        try:
            return float(raw)
        except (TypeError, ValueError):
            continue
    return None


def finding_severity(
    result: dict[str, Any],
    rule: dict[str, Any],
) -> str:
    score = numeric_security_severity(result, rule)
    if score is not None:
        if score >= 9.0:
            return "Critical"
        if score >= 7.0:
            return "High"
        if score >= 4.0:
            return "Medium"
        if score > 0.0:
            return "Low"

    level = clean_text(result.get("level") or rule.get("defaultConfiguration", {}).get("level")).lower()
    if level == "error":
        return "High"
    if level == "warning":
        return "Medium"
    if level == "note":
        return "Low"
    return "Unknown"


def finding_location(result: dict[str, Any]) -> str:
    locations = result.get("locations") or []
    if not locations or not isinstance(locations[0], dict):
        return "repository"

    physical = locations[0].get("physicalLocation") or {}
    artifact = physical.get("artifactLocation") or {}
    uri = clean_text(artifact.get("uri"))
    if not uri:
        return "repository"

    if uri.startswith("file://"):
        uri = unquote(urlparse(uri).path)
    else:
        uri = unquote(uri)
    uri = uri.removeprefix("./").removeprefix("/")

    region = physical.get("region") or {}
    line = region.get("startLine")
    column = region.get("startColumn")
    if isinstance(line, int) and line > 0:
        uri = f"{uri}:{line}"
        if isinstance(column, int) and column > 0:
            uri = f"{uri}:{column}"
    return uri


def read_findings(path: Path) -> tuple[list[Finding], list[dict[str, Any]]]:
    with path.open(encoding="utf-8") as stream:
        sarif = json.load(stream)

    findings: list[Finding] = []
    tools: list[dict[str, Any]] = []
    for run in sarif.get("runs") or []:
        if not isinstance(run, dict):
            continue

        tool = run.get("tool") or {}
        driver = tool.get("driver") or {}
        tools.append(
            {
                "name": clean_text(driver.get("name")) or "CodeQL",
                "version": clean_text(driver.get("semanticVersion") or driver.get("version")),
            }
        )

        rules = collect_rules(run)
        for result in run.get("results") or []:
            if not isinstance(result, dict):
                continue
            rule = find_rule(run, rules, result)
            rule_id = clean_text(
                result.get("ruleId")
                or rule.get("id")
                or "CodeQL finding"
            )
            title = message_text(rule.get("shortDescription"))
            if not title:
                title = message_text(rule.get("name")) or rule_id

            findings.append(
                Finding(
                    severity=finding_severity(result, rule),
                    rule_id=rule_id,
                    title=title,
                    message=message_text(result.get("message")) or "No message provided.",
                    location=finding_location(result),
                    help_uri=safe_url(rule.get("helpUri")),
                )
            )

    findings.sort(
        key=lambda finding: (
            SEVERITY_RANK[finding.severity],
            finding.rule_id.lower(),
            finding.location.lower(),
            finding.message.lower(),
        )
    )
    return findings, tools


def scan_files(sarif_dir: Path) -> list[Path]:
    if not sarif_dir.is_dir():
        raise ValueError(f"SARIF directory does not exist: {sarif_dir}")
    files = sorted(
        path
        for path in sarif_dir.rglob("*")
        if path.is_file()
        and (path.name.endswith(".sarif") or path.name.endswith(".sarif.json"))
    )
    if not files:
        raise ValueError(f"No SARIF files were found under: {sarif_dir}")
    return files


def current_context() -> dict[str, str]:
    repository = os.getenv("GITHUB_REPOSITORY", "")
    server_url = os.getenv("GITHUB_SERVER_URL", "https://github.com").rstrip("/")
    run_id = os.getenv("GITHUB_RUN_ID", "")
    ref_name = os.getenv("GITHUB_HEAD_REF") or os.getenv("GITHUB_REF_NAME") or "unknown"
    sha = os.getenv("GITHUB_SHA") or "unknown"
    workflow_url = ""
    if repository and run_id:
        workflow_url = f"{server_url}/{repository}/actions/runs/{run_id}"
    return {
        "repository": repository or "unknown",
        "ref": ref_name,
        "sha": sha,
        "short_sha": sha[:12],
        "workflow_url": workflow_url,
        "generated_at": datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M:%S UTC"),
    }


def severity_table(counts: Counter[str], total: int) -> list[str]:
    header = "| " + " | ".join(SEVERITIES) + " | Total |"
    divider = "| " + " | ".join("---:" for _ in range(len(SEVERITIES) + 1)) + " |"
    values = "| " + " | ".join(str(counts[severity]) for severity in SEVERITIES) + f" | {total} |"
    return [header, divider, values]


def render_report(
    findings: list[Finding],
    tools: list[dict[str, Any]],
    context: dict[str, str],
) -> str:
    counts = Counter(finding.severity for finding in findings)
    tool_versions = sorted(
        {
            f"{tool['name']} {tool['version']}".strip()
            for tool in tools
            if tool.get("name")
        }
    )

    lines = [
        "# CodeQL 漏洞扫描报告",
        "",
        f"- 仓库：{markdown_code(context['repository'])}",
        f"- 分支或标签：{markdown_code(context['ref'])}",
        f"- 提交：{markdown_code(context['short_sha'])}",
        f"- 生成时间：{context['generated_at']}",
        f"- 扫描语言与规则：Go / `security-extended`",
        f"- 分析工具：{markdown_text(', '.join(tool_versions) or 'CodeQL')}",
    ]
    if context["workflow_url"]:
        lines.append(f"- 工作流运行：[查看本次扫描]({context['workflow_url']})")

    lines.extend(
        [
            "",
            "## 概要",
            "",
            *severity_table(counts, len(findings)),
            "",
            "严重程度优先使用 CodeQL 规则提供的 `security-severity` 分值："
            "Critical ≥ 9.0、High ≥ 7.0、Medium ≥ 4.0、Low > 0；"
            "缺少分值时回退到 SARIF level。",
            "",
        ]
    )

    if not findings:
        lines.extend(
            [
                "本次扫描未发现 `security-extended` 查询集报告的问题。",
                "",
                "该结果只覆盖 CodeQL 支持的静态分析风险，不能替代依赖漏洞扫描、"
                "运行时测试、基础设施扫描或人工安全评审。",
            ]
        )
        return "\n".join(lines) + "\n"

    rule_counts = Counter((finding.severity, finding.rule_id) for finding in findings)
    lines.extend(
        [
            "## 规则统计",
            "",
            "| 严重程度 | 规则 | 数量 |",
            "| --- | --- | ---: |",
        ]
    )
    for (severity, rule_id), count in sorted(
        rule_counts.items(),
        key=lambda item: (SEVERITY_RANK[item[0][0]], item[0][1].lower()),
    ):
        lines.append(
            f"| {severity} | {markdown_code(rule_id)} | {count} |"
        )

    lines.extend(["", "## 漏洞详情", ""])
    for number, finding in enumerate(findings, start=1):
        lines.extend(
            [
                f"### {number}. [{finding.severity}] {markdown_text(finding.title)}",
                "",
                f"- 规则：{markdown_code(finding.rule_id)}",
                f"- 位置：{markdown_code(finding.location)}",
                f"- 描述：{markdown_text(finding.message)}",
            ]
        )
        if finding.help_uri:
            lines.append(f"- 修复说明：[CodeQL 查询文档]({finding.help_uri})")
        lines.append("")

    lines.extend(
        [
            "---",
            "",
            "报告仅覆盖 CodeQL 静态分析结果。依赖漏洞、容器镜像、基础设施配置、"
            "运行时行为和业务授权漏洞需要由其他安全检查补充。",
        ]
    )
    return "\n".join(lines) + "\n"


def render_summary(
    findings: list[Finding],
    context: dict[str, str],
    report_name: str,
) -> str:
    counts = Counter(finding.severity for finding in findings)
    lines = [
        "## CodeQL 安全扫描",
        "",
        f"- 提交：`{context['short_sha']}`",
        f"- 规则集：Go / `security-extended`",
        f"- 问题总数：**{len(findings)}**",
        f"- 严重程度：Critical {counts['Critical']}，High {counts['High']}，"
        f"Medium {counts['Medium']}，Low {counts['Low']}，"
        f"Note {counts['Note']}，Unknown {counts['Unknown']}",
        f"- 完整报告：Actions 产物中的 `{report_name}`，"
        "Code Scanning 结果位于仓库 Security 页面。",
    ]
    if findings:
        lines.extend(["", "| 严重程度 | 规则 | 位置 |", "| --- | --- | --- |"])
        for finding in findings[:10]:
            lines.append(
                f"| {finding.severity} | {markdown_code(finding.rule_id)} | "
                f"{markdown_code(finding.location)} |"
            )
        if len(findings) > 10:
            lines.append(f"\n仅展示前 10 条，其余 {len(findings) - 10} 条见完整报告。")
    else:
        lines.append("\n本次扫描未发现 CodeQL 报告的问题。")
    return "\n".join(lines) + "\n"


def write_text(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Generate a Markdown vulnerability report from CodeQL SARIF files."
    )
    parser.add_argument("--sarif-dir", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--summary-output", type=Path)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        sarif_files = scan_files(args.sarif_dir)
        findings: list[Finding] = []
        tools: list[dict[str, Any]] = []
        for sarif_file in sarif_files:
            file_findings, file_tools = read_findings(sarif_file)
            findings.extend(file_findings)
            tools.extend(file_tools)
    except (OSError, ValueError, json.JSONDecodeError) as error:
        print(f"CodeQL report generation failed: {error}", file=sys.stderr)
        return 1

    findings.sort(
        key=lambda finding: (
            SEVERITY_RANK[finding.severity],
            finding.rule_id.lower(),
            finding.location.lower(),
            finding.message.lower(),
        )
    )
    context = current_context()
    report = render_report(findings, tools, context)
    write_text(args.output, report)
    if args.summary_output:
        write_text(
            args.summary_output,
            render_summary(findings, context, args.output.name),
        )

    print(
        f"Generated {args.output} from {len(sarif_files)} SARIF file(s): "
        f"{len(findings)} finding(s)."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
