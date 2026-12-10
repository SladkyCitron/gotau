#!/usr/bin/env python3

import json
import os
import sys
from pathlib import Path


def markdown(value):
    return str(value).replace("|", r"\|").replace("\r", " ").replace("\n", " ")


def main():
    report = Path(
        sys.argv[1] if len(sys.argv) > 1 else "lint-results/golangci-lint.json"
    )
    summary = Path(os.environ["GITHUB_STEP_SUMMARY"])
    lines = []

    if not report.is_file():
        lines.append("## Lint report was not generated.")
    else:
        issues = json.loads(report.read_text()).get("Issues") or []

        if not issues:
            lines.append("## No issues.")
        else:
            count = len(issues)
            noun = "issue" if count == 1 else "issues"

            lines.extend(
                (
                    f"## {count} {noun}.",
                    "",
                    "| Location | Linter | Issue |",
                    "| --- | --- | --- |",
                )
            )

            issues.sort(
                key=lambda issue: (
                    issue.get("Pos", {}).get("Filename", ""),
                    issue.get("Pos", {}).get("Line", 0),
                    issue.get("Pos", {}).get("Column", 0),
                    issue.get("FromLinter", ""),
                    issue.get("Text", ""),
                )
            )

            for issue in issues[:25]:
                pos = issue.get("Pos") or {}
                location = f"{pos.get('Filename', '')}:{pos.get('Line', 0)}"
                linter = issue.get("FromLinter", "")
                text = issue.get("Text", "")

                if len(text) > 300:
                    text = text[:297] + "..."

                lines.append(
                    f"| `{markdown(location)}` | "
                    f"`{markdown(linter)}` | "
                    f"{markdown(text)} |"
                )

            if count > 25:
                lines.extend(
                    (
                        "",
                        f"_Showing only 25 of {count} issues._",
                    )
                )

    with summary.open("a") as output:
        output.write("\n".join(lines) + "\n")


if __name__ == "__main__":
    main()
