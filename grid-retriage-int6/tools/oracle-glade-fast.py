#!/usr/bin/env python3
"""Replay named Apex assertion methods sharing a staged test class."""
import argparse
from collections import defaultdict
import datetime
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

import oracle_common as common
import oracle_shard as shard
from oracle_metadata import class_sources, project_config, stage_dependencies, write_classes

spec = importlib.util.spec_from_file_location('oracle_glade', Path(__file__).with_name('oracle-glade.py'))
glade = importlib.util.module_from_spec(spec)
spec.loader.exec_module(glade)

RUNNER_FILES = ('oracle-glade-fast.py', 'oracle-glade.py', 'oracle_shard.py', 'oracle_common.py', 'oracle_metadata.py')
ERRORS = (ValueError, RuntimeError, KeyError, TypeError, OSError, subprocess.TimeoutExpired)


def replay_unit(binary, root, definition, version, probes, run_test):
    """Yield (probe, status, outcome) for one staged project."""
    first = probes[0]
    with tempfile.TemporaryDirectory(prefix='glade-oracle-') as tmp:
        try:
            project = Path(tmp)
            srcroot = project / 'force-app/main/default'
            srcroot.mkdir(parents=True)
            project_config(project, version, definition)
            write_classes(srcroot, class_sources(root, first), version)
            stage_dependencies(root, first, srcroot)
        except ERRORS as exc:
            # A single-probe run records its own staging failure. Shared staging
            # failures abort the unit before it can publish any method results.
            if len(probes) > 1:
                raise
            yield first, 'harness-error', {'error': common.scrub(str(exc))}
            return
        memo, original = {}, glade.json_command

        def once(binary_path, *args, **kwargs):
            if args not in memo:
                memo[args] = original(binary_path, *args, **kwargs)
            return memo[args]
        glade.json_command = once
        try:
            for probe in probes:
                try:
                    yield probe, 'observed', run_test(binary, project, probe, version)
                except ERRORS as exc:
                    yield probe, 'harness-error', {'error': common.scrub(str(exc))}
        finally:
            glade.json_command = original


def resume_rows(out, cache_files, bindings, versions):
    latest, separator = {}, ''
    for path in cache_files:
        owned = path == out
        with path.open('r+b' if owned else 'rb') as stream:
            while line := stream.readline():
                try:
                    row = json.loads(line)
                except (json.JSONDecodeError, UnicodeDecodeError):
                    if line.endswith(b'\n'):
                        raise
                    if owned:
                        stream.truncate(stream.tell() - len(line))
                    break
                if owned and not line.endswith(b'\n'):
                    separator = '\n'
                if isinstance(row, dict) and 'binding' not in row:
                    continue
                key = row['probe'], row['version']
                if key[1] not in versions or key[0] not in bindings or row['binding'] != bindings[key[0]]:
                    continue
                if row.get('captured_at', '') >= latest.get(key, {}).get('captured_at', ''):
                    latest[key] = row
    return latest, separator


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('manifest', type=Path)
    parser.add_argument('--binary', type=Path, required=True)
    parser.add_argument('--versions', required=True)
    parser.add_argument('--out-dir', type=Path)
    parser.add_argument('--ids', type=Path, required=True)
    parser.add_argument('--results', type=Path, required=True)
    args = parser.parse_args()
    probes = common.load_manifest(args.manifest)
    root = args.manifest.resolve().parent
    versions = args.versions.split(',') if args.out_dir else [args.versions]
    if len(set(versions)) != len(versions) or any(version not in common.VERSIONS for version in versions):
        parser.error('--versions must select distinct supported API versions')
    wanted = set(args.ids.read_text().split())
    probes = [p for p in probes if p['id'] in wanted]
    binary = args.binary.resolve(strict=True)
    cache = {}
    units = defaultdict(list)
    for probe in probes:
        class_name, _ = common.test_entry(probe)
        # Share a class run only when all staged sources and requirements match.
        key = (class_name.lower(), tuple(probe['sources']), common.requirements_key(probe))
        units[key].append(probe)
    base = {'binary': hashlib.sha256(binary.read_bytes()).hexdigest(), 'path': 'fast-deploy' if args.out_dir else 'fast',
            'runner': hashlib.sha256(b''.join(Path(__file__).with_name(n).read_bytes() for n in RUNNER_FILES)).hexdigest()}
    bindings = {p['id']: dict(base, manifest=shard.probe_fingerprint(root, p, cache), shapes=shard.shape_hash(p))
                for group in units.values() for p in group}
    latest = {}
    if args.out_dir:
        out = args.out_dir / 'glade-s0of1.jsonl'
        cache_files = sorted(args.out_dir.glob('glade-*.jsonl'))
        if args.results.resolve() == out.resolve() or (args.results.exists() and any(args.results.samefile(p) for p in cache_files)):
            parser.error('--results must be separate from the replay cache')
        args.out_dir.mkdir(parents=True, exist_ok=True)
        latest, separator = resume_rows(out, cache_files, bindings, versions)

    def capture(run_test):
        for group in units.values():
            for version in versions:
                pending = [p for p in group if latest.get((p['id'], version), {}).get('status') != 'observed']
                if not pending:
                    continue
                mark = time.monotonic()
                for probe, status, outcome in replay_unit(
                        binary, root, common.shape_definition(group[0]), version, pending, run_test):
                    yield {
                        'probe': probe['id'], 'version': version, 'kind': probe['kind'],
                        'org_shape': common.org_shape(probe), 'status': status, 'outcome': outcome,
                        'captured_at': datetime.datetime.now(datetime.timezone.utc).isoformat(),
                        'elapsed_seconds': round(time.monotonic() - mark, 3), 'binding': bindings[probe['id']],
                    }

    if args.out_dir:
        count, started = 0, time.monotonic()
        with out.open('a', encoding='utf-8') as stream:
            for row in capture(glade.run_test):
                print(separator + json.dumps(row, sort_keys=True), file=stream)
                separator = ''
                latest[row['probe'], row['version']] = row
                count += row['status'] == 'observed'
            stream.flush()
            os.fsync(stream.fileno())
        print(f'{out.name}: {count} pairs in {time.monotonic() - started:.0f}s', flush=True)
    else:
        for row in capture(glade.run_test_method):
            latest[row['probe'], row['version']] = row
    with args.results.open('w', encoding='utf-8') as output:
        for _, row in sorted(latest.items()):
            print(json.dumps(row, sort_keys=True), file=output)


if __name__ == '__main__':
    try:
        main()
    except (ValueError, RuntimeError, OSError) as exc:
        print('oracle-glade-fast: ' + str(common.scrub(str(exc))), file=sys.stderr)
        sys.exit(1)
