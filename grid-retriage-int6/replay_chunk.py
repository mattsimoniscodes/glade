#!/usr/bin/env python3
"""Replay one grid chunk against Glade built at 9ac0d7e264 and emit per-row pass/fail.

Usage: python3 grid-retriage-int6/replay_chunk.py NN [--controls-only] [--work DIR]
Run from anywhere inside the repo. Writes results-NN.jsonl (one line per selected row)
and summary-NN.json under DIR/NN, or under DIR/NN/controls for a controls-only run.
Control rows (control=true) are equal in the original grid;
any control that fails means the harness, not the code, changed.
"""
import argparse, collections, hashlib, importlib.util, json, os, subprocess, sys, tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = Path(subprocess.check_output(['git', '-C', str(HERE), 'rev-parse', '--show-toplevel'], text=True).strip())
SHA = '9ac0d7e264cc97c62f9f663b9ea0ac109b2b3271'
TOOLS = HERE / 'tools'
ROOT = HERE / 'oracle-root'


def load(name):
    sys.path.insert(0, str(TOOLS))
    spec = importlib.util.spec_from_file_location(name.replace('-', '_'), TOOLS / f'{name}.py')
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def build_binary(binary):
    # Isolate the build inputs from tracked, untracked and ignored working files.
    with tempfile.TemporaryDirectory(prefix='grid-glade-source-') as source:
        archive_cmd = ['git', '-C', str(REPO), 'archive', SHA]
        with subprocess.Popen(archive_cmd, stdout=subprocess.PIPE) as archive:
            subprocess.run(['tar', '-x', '-C', source], stdin=archive.stdout, check=True)
            if archive.wait():
                raise subprocess.CalledProcessError(archive.returncode, archive_cmd)
        subprocess.run([sys.executable, str(TOOLS / 'build-oracle-glade.py'), source,
                        '--out', str(binary)], check=True)


def compare_rows(rows, glade):
    diffmod = load('oracle-diff')
    native = {(r['probe'], r['version']): {'kind': r['kind'], 'org_shape': r['org_shape'],
                                          'status': 'observed', 'outcome': r['native']} for r in rows}
    details = diffmod.compare(native, glade, record_incompatible=True)
    return {(d['probe'], d['version']): d['status'] for d in details}



def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('chunk')
    ap.add_argument('--controls-only', action='store_true')
    ap.add_argument('--work', default=os.environ.get('WORK', str(Path.home() / 'grid-int6-work')))
    args = ap.parse_args()
    n = args.chunk
    chunk_work = Path(args.work) / n
    work = chunk_work / 'controls' if args.controls_only else chunk_work
    work.mkdir(parents=True, exist_ok=True)

    # 1. Pin the Glade source tree while allowing campaign inputs and tooling.
    head = subprocess.check_output(['git', '-C', str(REPO), 'rev-parse', 'HEAD'], text=True).strip()
    subprocess.run(['git', '-C', str(REPO), 'merge-base', '--is-ancestor', SHA, head], check=True)
    changed = subprocess.check_output(['git', '-C', str(REPO), 'diff', '--name-only', SHA,
                                       '--', '.', ':(top,exclude,glob)grid-retriage-int6/**',
                                       ':(top,exclude,glob)advisor/oracle/**'], text=True).strip()
    if changed:
        sys.exit(f'code differs from {SHA}: {changed.splitlines()[:5]}')

    with (HERE / 'chunks' / f'chunk-{n}.jsonl').open(encoding='utf-8') as stream:
        rows = [json.loads(line) for line in stream]
    if args.controls_only:
        rows = [r for r in rows if r['control']]

    # Replay per version (oracle-glade-fast resumes from its out dir).
    out = work / 'out'
    by_version = collections.defaultdict(set)
    for r in rows:
        by_version[r['version']].add(r['probe'])
    glade = {}
    with tempfile.TemporaryDirectory(dir=work) as tmp:
        # Each invocation owns the executable it hashes and runs.
        binary = Path(tmp) / 'glade'
        build_binary(binary)
        binary_sha = hashlib.sha256(binary.read_bytes()).hexdigest()
        ids = Path(tmp) / 'ids.txt'
        selected = Path(tmp) / 'selected.jsonl'
        for version in sorted(by_version):
            ids.write_text('\n'.join(sorted(by_version[version])) + '\n')
            subprocess.run([sys.executable, str(TOOLS / 'oracle-glade-fast.py'), str(ROOT / f'manifest-chunk-{n}.jsonl'),
                            '--binary', str(binary), '--out-dir', str(out), '--versions', version,
                            '--ids', str(ids), '--results', str(selected)], check=True)
            with selected.open(encoding='utf-8') as stream:
                for line in stream:
                    row = json.loads(line)
                    glade[row['probe'], row['version']] = row

    status_of = compare_rows(rows, glade)

    results = []
    counts = collections.Counter()
    for r in rows:
        k = (r['probe'], r['version'])
        st = status_of[k]
        replay = glade.get(k, {})
        verdict = {'equal': 'pass', 'different': 'fail'}.get(st, 'harness-error')
        counts[('control-' if r['control'] else '') + verdict] += 1
        results.append({'probe': r['probe'], 'version': r['version'], 'kind': r['kind'], 'control': r['control'],
                        'org_shape': r['org_shape'], 'glade_kind': replay.get('kind'),
                        'glade_org_shape': replay.get('org_shape'), 'verdict': verdict,
                        'compare_status': st, 'glade_before': r['glade_before'],
                        'glade_now': replay['outcome'] if replay.get('status') == 'observed' else None})
    with open(work / f'results-{n}.jsonl', 'w') as f:
        for x in results:
            f.write(json.dumps(x, sort_keys=True, default=str) + '\n')
    summary = {'chunk': n, 'binary_sha256': binary_sha, 'glade_sha': SHA, 'counts': dict(counts)}
    with (work / f'summary-{n}.json').open('w', encoding='utf-8') as stream:
        json.dump(summary, stream, indent=1, sort_keys=True)
    print(json.dumps(summary, sort_keys=True))
    if counts.get('control-fail') or counts.get('control-harness-error'):
        sys.exit('control rows did not pass: harness problem, do not trust this chunk')


if __name__ == '__main__':
    main()
