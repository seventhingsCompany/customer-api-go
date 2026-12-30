#!/usr/bin/env python3
"""Compares this SDK with the API description. Needs only Python 3.9+.

    python3 contract/check.py            SDK source against contract/api.json
    python3 contract/check.py --live     contract/api.json against the published API
    python3 contract/check.py --update [FILE]
                                         rewrite contract/api.json from FILE, or from
                                         the published API

contract/map.json says where each schema and enum lives in this SDK, which
operations are implemented, and which deviations are intended. A new operation,
schema, property or enum value fails the check until the SDK or the map covers it.

check.py and api.json are identical in the Go, PHP, Python and TypeScript SDKs.
Change them in all four.
"""

from __future__ import annotations

import json
import re
import sys
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
LIVE_URL = "https://api.seventhings.com/customer-api.json"
METHODS = ("get", "post", "put", "patch", "delete")


def strip(node, keep_keys=False):
    """Drops prose and examples, so only changes of the contract show up."""
    if isinstance(node, list):
        return [strip(n) for n in node]
    if not isinstance(node, dict):
        return node
    return {
        k: strip(v, keep_keys=k in ("properties", "schemas", "paths") and not keep_keys)
        for k, v in node.items()
        if keep_keys or k not in ("description", "summary", "example", "examples", "tags")
    }


def reduce_spec(spec):
    return {
        "version": spec["info"]["version"],
        "paths": strip(spec["paths"], keep_keys=True),
        "schemas": strip(spec["components"]["schemas"], keep_keys=True),
    }


def fetch():
    request = urllib.request.Request(LIVE_URL, headers={"User-Agent": "sdk-contract-check"})
    with urllib.request.urlopen(request, timeout=60) as response:
        return reduce_spec(json.load(response))


def flatten(node, path=""):
    if isinstance(node, dict) and node:
        return {k: v for key, n in node.items() for k, v in flatten(n, f"{path} > {key}").items()}
    return {path: json.dumps(node, sort_keys=True)}


def diff(old, new):
    a, b = (flatten({"paths": s["paths"], "schemas": s["schemas"]}) for s in (old, new))
    for key in sorted(a.keys() | b.keys()):
        if a.get(key) != b.get(key):
            yield f"{key[3:]}: {a.get(key, '(none)')} -> {b.get(key, '(none)')}"


def enums(spec):
    """All enums as {name: values}; FieldType*.name is one enum split over schemas."""
    found = {}
    for name, schema in spec["schemas"].items():
        if "enum" in schema:
            found[name] = schema["enum"]
        for prop, value in schema.get("properties", {}).items():
            values = value.get("enum") or value.get("items", {}).get("enum")
            if values:
                key = "FieldType.name" if re.match(r"FieldType\w", name) else f"{name}.{prop}"
                found.setdefault(key, []).extend(values)
    return found


def declaration(target):
    """Source of "file" or "file#Name": Name's declaration up to its closing line."""
    file, _, name = target.partition("#")
    text = (ROOT / file).read_text(encoding="utf-8")
    if not name:
        return text
    if file.endswith(".go") and not re.search(rf"^type {name} struct", text, re.M):
        return "\n".join(re.findall(rf"^\s+\w+\s+{name}\s*=.*$", text, re.M))
    lines = text.splitlines()
    head = re.compile(rf"^(export )?(type|class|interface|function|const|def) {name}\b")
    start = next((i for i, line in enumerate(lines) if head.match(line)), None)
    if start is None:
        raise SystemExit(f"contract/map.json: {name} not found in {file}")
    end = start + 1
    python = file.endswith(".py")
    while end < len(lines) and not (
        re.match(r"[^\s)]", lines[end]) if python else re.match(r"\}", lines[end])
    ):
        end += 1
    return "\n".join(lines[start:end])


def has_name(source, name):
    n = re.escape(name)
    return (
        re.search(rf"""["'`]{n}["'`,]|\.{n}\b|^\s*{n}\??:|\{{ {n}\b|, {n}: """, source, re.M)
        is not None
    )


def has_value(source, value):
    return re.search(rf"""["'`]{re.escape(str(value))}["'`]""", source) is not None


def check_sdk(spec, config):
    problems = []
    implemented = set(config["operations"])
    operations = {
        op["operationId"]: f"{method.upper()} {path}"
        for path, item in spec["paths"].items()
        for method, op in item.items()
        if method in METHODS
    }
    for op_id in operations.keys() - implemented:
        problems.append(f"operation not implemented: {operations[op_id]} ({op_id})")
    for op_id in implemented - operations.keys():
        problems.append(f"operation no longer in the API: {op_id}")

    allowed = config["allowed"]
    unused = set(allowed)

    def missing(kind, key, value, targets, test):
        source = "\n".join(declaration(t) for t in targets)
        if test(source, value):
            return
        if f"{key}.{value}" in allowed:
            unused.discard(f"{key}.{value}")
            return
        problems.append(f"{kind} missing in {', '.join(targets)}: {key}.{value}")

    def covered(kind, key):
        mapping = config[kind]
        if key in mapping:
            return mapping[key]
        if key in allowed:
            unused.discard(key)
        else:
            problems.append(f"{kind[:-1]} not in contract/map.json: {key}")
        return []

    schemas = {n: s["properties"] for n, s in spec["schemas"].items() if s.get("properties")}
    for name, props in schemas.items():
        if re.match(r"Field(Type|Value|Attribute|Relation)\w", name):
            continue  # Generic {type, value} pairs; their enums are checked below.
        targets = covered("schemas", name)
        for prop in props if targets else ():
            missing("property", name, prop, targets, has_name)
        for key in (k for k in config["schemas"] if k.startswith(f"{name}@")):
            for prop in props:  # A second type for the same schema, e.g. its input.
                missing("property", key, prop, config["schemas"][key], has_name)
    for name, values in enums(spec).items():
        if re.match(r"Field(Value|Attribute|Relation)\w", name):
            continue  # Kept as plain strings on purpose.
        targets = covered("enums", name)
        for value in values if targets else ():
            missing("enum value", name, value, targets, has_value)

    problems += [f"contract/map.json: allowed entry not needed: {key}" for key in unused]
    return sorted(problems)


def main(args):
    stored_file = HERE / "api.json"
    if args[:1] == ["--update"]:
        new = reduce_spec(json.loads(Path(args[1]).read_text())) if args[1:] else fetch()
        stored_file.write_text(json.dumps(new, indent=1, ensure_ascii=False) + "\n", "utf-8")
        print(f"contract/api.json is now {new['version']}")
        return 0
    stored = json.loads(stored_file.read_text(encoding="utf-8"))
    if args == ["--live"]:
        live = fetch()
        problems = list(diff(stored, live))
        subject = (
            f"contract/api.json ({stored['version']}) and the published API ({live['version']})"
        )
    elif not args:
        config = json.loads((HERE / "map.json").read_text(encoding="utf-8"))
        problems = check_sdk(stored, config)
        subject = f"SDK and API description {stored['version']}"
    else:
        print(__doc__)
        return 2
    for problem in problems:
        print(problem)
    print(f"{subject}: {len(problems) or 'no'} difference(s)")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
