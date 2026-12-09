"""Export an immutable, unsigned snapshot from a quiescent native workspace."""

import argparse
import base64
from datetime import datetime
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

LIMIT = 8 * 1024 * 1024
FILE_LIMIT = 2 * 1024 * 1024
PROFILE = "nexus.scholar.open-project.v1"
HARNESS_COMMIT = "a0191cc6b9d2eb39f2739aad7b4b808b745dc45d"
HARNESS_VERSION = "1.1.0b6"
PROJECT = "project.json"
PROTOCOL = "protocol.json"
REGISTRY = "audit/artifact_registry.json"
RECORDS = "literature/verified.json"
SOURCES = "literature/raw/ris/sources.json"


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"Duplicate JSON member: {key}")
        result[key] = value
    return result


def decode(raw):
    return json.loads(raw.decode("utf-8"), object_pairs_hook=unique_object,
                      parse_constant=lambda value: int(value))


def encode(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True,
                      separators=(",", ":"), allow_nan=False).encode("utf-8")


def sha(raw):
    return "sha256:" + hashlib.sha256(raw).hexdigest()


def read_file(root, name, limit=FILE_LIMIT):
    candidate = root / name
    if candidate.resolve(strict=True) != candidate or not candidate.is_file():
        raise ValueError(f"Expected a regular file inside the workspace: {name}")
    with candidate.open("rb") as handle:
        raw = handle.read(limit + 1)
    if not 0 < len(raw) <= limit:
        raise ValueError(f"Invalid size: {name}")
    return raw


def collect(workspace, artifact_id):
    from scholar_harness import corpus_accept as native
    from scholar_harness.contracts import canonical_fingerprint, deterministic_id
    from scholar_harness.contracts.identifiers import IdentifierKind
    from scholar_harness.contracts.models import CorpusSnapshotArtifact
    from scholar_protocol.canonical import canonical_json
    from scholar_protocol.models import ResearchProtocol

    harness = Path(native.__file__).resolve().parents[2]
    revision = subprocess.check_output(["git", "-C", str(harness), "rev-parse", "HEAD"],
                                       text=True).strip()
    if revision != HARNESS_COMMIT:
        raise ValueError(f"Unsupported harness checkout: {revision}")
    changes = subprocess.check_output(
        ["git", "-C", str(harness), "status", "--porcelain", "--", "src", "pyproject.toml"],
        text=True,
    )
    if changes:
        raise ValueError("Use a clean harness source checkout for this export profile.")

    files = {name: read_file(workspace, name)
             for name in (PROJECT, PROTOCOL, REGISTRY, RECORDS, SOURCES)}
    project = decode(files[PROJECT])
    protocol = ResearchProtocol.model_validate(decode(files[PROTOCOL]))
    protocol_canonical = canonical_json(protocol)
    workspace_id = project["registered_workspace_id"]
    if protocol.project_slug != project["project_id"]:
        raise ValueError("Project and protocol identities disagree.")
    registry = decode(files[REGISTRY])
    if registry["contract_version"] != "1.0.0":
        raise ValueError("Unsupported native registry contract.")
    entries = {key: value for key, value in registry["artifacts"].items()
               if value["artifact_type"] == "corpus_snapshot"}
    if artifact_id is None and len(entries) == 1:
        artifact_id = next(iter(entries))
    if artifact_id not in entries or not re.fullmatch(r"ART-corpus-[a-f0-9]{32}", artifact_id):
        raise ValueError("Select an accepted corpus with --artifact-id when multiple are registered.")
    entry = entries[artifact_id]
    artifact_path = f"artifacts/corpus_snapshot/{artifact_id}.json"
    if entry["path"] != artifact_path:
        raise ValueError("Unexpected corpus artifact path.")
    artifact_raw = files[artifact_path] = read_file(workspace, artifact_path)
    artifact = decode(artifact_raw)
    CorpusSnapshotArtifact.model_validate(artifact)
    if (entry["sha256"] != canonical_fingerprint(artifact) or entry["producer"] != artifact["producer"]
            or entry["run_id"] != artifact["run_id"] or artifact["artifact_id"] != artifact_id
            or artifact["workspace_id"] != workspace_id or artifact["inputs"]
            or artifact["protocol_fingerprint"] != sha(protocol_canonical)):
        raise ValueError("Registry, project, protocol and corpus bindings disagree.")

    source_list = decode(files[SOURCES])
    rows = decode(files[RECORDS])
    if (source_list["schema"] != "nexus.corpus-sources.v1"
            or not 1 <= len(source_list["sources"]) <= 24 or not 1 <= len(rows) <= 5000):
        raise ValueError("A bounded staged native corpus is required.")
    reconstructed = []
    with tempfile.TemporaryDirectory(prefix="nexus-export-read-") as scratch:
        for source in source_list["sources"]:
            key = source["id"]
            fmt = source.get("format") or "ris"
            name = f"literature/raw/ris/{key}.{fmt}"
            if (fmt not in ("ris", "nbib") or not re.fullmatch(r"[a-z0-9-]+-[a-f0-9]{8}", key)
                    or source["stored_as"] != name or name in files):
                raise ValueError("Unexpected native source path.")
            raw = files[name] = read_file(workspace, name)
            if sha(raw) != "sha256:" + source["sha256"] or not key.endswith(source["sha256"][:8]):
                raise ValueError(f"Source hash mismatch: {name}")
            if sum(map(len, files.values())) > LIMIT * 3 // 4:
                raise ValueError("Native payload exceeds the bundle limit.")
            captured = Path(scratch) / (key + "." + fmt)
            captured.write_bytes(raw)
            documents, rejected = native._read_export(captured, key, fmt)
            if len(documents) != source["records"] or rejected != source.get("rejected", []):
                raise ValueError(f"Source record count or diagnostics disagree: {name}")
            for document in documents:
                row = native._verified_row(document)
                row["source_database"] = source["label"]
                reconstructed.append(row)
    if reconstructed != rows:
        raise ValueError("Verified records differ from the captured native source files.")

    run_id = deterministic_id(IdentifierKind.RUN, workspace_id, {
        "operation": "accept-corpus", "protocol_fingerprint": sha(protocol_canonical),
        "records_sha256": canonical_fingerprint(rows),
    })
    # Rebuild against the captured protocol so a concurrent edit cannot alter dedup policy.
    with tempfile.TemporaryDirectory(prefix="nexus-export-protocol-") as scratch:
        (Path(scratch) / PROTOCOL).write_bytes(files[PROTOCOL])
        built = native.build_corpus_snapshot_artifact(
            [native._rebuild_doc(row, row["workspace_id"]) for row in rows],
            workspace_id=workspace_id, run_id=run_id,
            protocol_fingerprint=sha(protocol_canonical),
            created_at=datetime.fromisoformat(artifact["created_at"]),
            deduplicator=native._deduplicator(Path(scratch)),
        ).artifact
    if any(built[key] != artifact[key] for key in
           ("artifact_id", "run_id", "corpus_fingerprint", "data")):
        raise ValueError("Captured sources and protocol do not reproduce the accepted corpus.")
    if any(read_file(workspace, name) != raw for name, raw in files.items()):
        raise ValueError("Workspace changed during export. Retry from a quiescent snapshot.")
    files["protocol.canonical.json"] = protocol_canonical
    return {
        "version": PROFILE, "authentication": "unsigned",
        "harness_commit": revision, "harness_version": HARNESS_VERSION,
        "workspace_id": workspace_id, "artifact_id": artifact_id,
        "files": [{"path": name, "size": len(raw), "sha256": sha(raw)}
                  for name, raw in sorted(files.items())],
    }, {name: base64.b64encode(raw).decode("ascii") for name, raw in files.items()}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("workspace", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--artifact-id")
    args = parser.parse_args()
    workspace = args.workspace.resolve(strict=True)
    output = args.output.resolve()
    if output.is_relative_to(workspace):
        parser.error("Place the bundle outside the native workspace.")
    try:
        manifest, files = collect(workspace, args.artifact_id)
        manifest_raw = encode(manifest)
        identity = sha(manifest_raw)
        raw = encode({"manifest": base64.b64encode(manifest_raw).decode("ascii"),
                      "manifest_sha256": identity, "files": files}) + b"\n"
        if len(raw) > LIMIT:
            raise ValueError("Bundle exceeds 8 MiB.")
        if output.exists() and read_file(output.parent, output.name, LIMIT) == raw:
            print(f"REUSED {identity} {output}")
            return
        with tempfile.NamedTemporaryFile(dir=output.parent, delete=False) as handle:
            staged = Path(handle.name)
            handle.write(raw)
            handle.flush()
            os.fsync(handle.fileno())
        try:
            # Publish a complete file atomically and fail if another result exists.
            os.link(staged, output)
        finally:
            staged.unlink()
        print(f"EXPORTED {identity} {output}")
    except (KeyError, ValueError, OSError) as error:
        parser.exit(1, f"Export refused: {error}\n")


if __name__ == "__main__":
    main()
