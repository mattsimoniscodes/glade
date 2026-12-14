"""Regression coverage for replay compatibility and provenance."""
import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
import unittest
from contextlib import redirect_stdout
from unittest.mock import patch

import replay_chunk

HERE = Path(__file__).resolve().parent


def write_manifest(root, ids):
    root.mkdir()
    (root / 'Probe.cls').write_text('@IsTest class Probe { @IsTest static void observe() {} }\n')
    manifest = root / 'manifest-chunk-00.jsonl'
    with manifest.open('w') as output:
        for probe in ids:
            print(json.dumps({'id': probe, 'kind': 'apex-test', 'channel': 'exception',
                              'entry': 'Probe.observe', 'normalize': {}, 'sources': ['Probe.cls']}), file=output)
    return manifest


class ReplayChunkTest(unittest.TestCase):
    def test_lead_dml_message_compares_generated_id_prefix(self):
        # Chunk 01 on grid-retriage-int6, loose-0a83691bfce80cc9306407fc,
        # APIs 50–68. The probe truncates the DML message with left(60).
        row = {'probe': 'loose-0a83691bfce80cc9306407fc', 'version': '62.0',
               'kind': 'apex-test', 'org_shape': 'default-776ab313ef43976d'}
        message = ('Assertion Failed: uraCase=10|uraLead=10|updCase=System.DmlException|'
                   'updLead=System.DmlException:Update failed. First exception on row 0 with id ')
        native = {'method': 'run', 'status': 'fail', 'exception_type': 'System.AssertException',
                  'message': message + '00Q123456789'}
        candidate = dict(native, message=message + '00Q987654321')

        def compare(current=candidate, **key_changes):
            key_row = dict(row, **key_changes)
            key = key_row['probe'], key_row['version']
            glade = dict(key_row, status='observed', outcome=[current])
            return replay_chunk.compare_rows([dict(key_row, native=[native])], {key: glade})[key]

        self.assertEqual(compare(), 'equal')
        for current in (
            dict(candidate, method='neighbor'),
            dict(candidate, status='pass'),
            dict(candidate, exception_type='System.TypeException'),
            dict(candidate, message=candidate['message'].replace('uraLead=10', 'uraLead=11')),
            dict(candidate, message=candidate['message'].replace(
                'updCase=System.DmlException', 'updCase=System.SecurityException')),
            dict(candidate, message=message + '001987654321'),
            dict(candidate, message=message + '00Q98765432'),
            dict(candidate, message=message + '00Q987654321 more'),
            dict(candidate, message=message + '<lead-id-prefix>'),
        ):
            with self.subTest(current=current):
                self.assertEqual(compare(current), 'different')
        for changes in ({'probe': 'neighbor'}, {'version': '69.0'},
                        {'org_shape': 'default'}, {'kind': 'apex-anon'}):
            with self.subTest(changes=changes):
                self.assertEqual(compare(**changes), 'different')

    def test_incompatible_capture_is_not_compared(self):
        cases = [
            ('kind-mismatch', 'apex-test', 'default', 'apex-anon', 'default'),
            ('shape-mismatch', 'apex-test', 'default', 'apex-test', 'default-extra-metadata'),
        ]
        for probe, native_kind, native_shape, kind, shape in cases:
            with self.subTest(probe=probe):
                row = {'probe': probe, 'version': '67.0', 'kind': native_kind,
                       'org_shape': native_shape, 'native': {'success': False}}
                key = (probe, '67.0')
                # Equal outcomes must still be rejected when capture metadata differs.
                glade = {'kind': kind, 'org_shape': shape, 'status': 'observed',
                         'outcome': row['native']}
                self.assertEqual(replay_chunk.compare_rows([row], {key: glade}),
                                 {key: 'incompatible-capture'})

    def test_build_binary_only_uses_committed_source(self):
        with TemporaryDirectory() as tmp:
            repo = Path(tmp)
            subprocess.run(['git', 'init', '--quiet', repo], check=True)
            tracked = repo / 'main.go'
            tracked.write_text('package main\n')
            (repo / '.gitignore').write_text('ignored.go\n')
            subprocess.run(['git', '-C', repo, 'add', 'main.go', '.gitignore'], check=True)
            subprocess.run(['git', '-C', repo, '-c', 'user.name=Test', '-c',
                            'user.email=test@example.invalid', 'commit', '--quiet',
                            '-m', 'Pinned source'], check=True)
            sha = subprocess.check_output(['git', '-C', repo, 'rev-parse', 'HEAD'], text=True).strip()
            tracked.write_text('package changed\n')
            (repo / 'untracked.go').touch()
            (repo / 'ignored.go').touch()

            run = subprocess.run

            def inspect_build(cmd, **kwargs):
                if Path(cmd[1]).name != 'build-oracle-glade.py':
                    return run(cmd, **kwargs)
                source = Path(cmd[2])
                self.assertEqual((source / 'main.go').read_text(), 'package main\n')
                self.assertFalse((source / 'untracked.go').exists())
                self.assertFalse((source / 'ignored.go').exists())
                Path(cmd[4]).write_bytes(b'built from pinned source')

            binary = repo / 'glade'
            with patch.object(replay_chunk, 'REPO', repo), patch.object(replay_chunk, 'SHA', sha), \
                 patch.object(subprocess, 'run', side_effect=inspect_build):
                replay_chunk.build_binary(binary)
            self.assertEqual(binary.read_bytes(), b'built from pinned source')

    def test_stale_observations_cannot_pass_or_overwrite_full_replay(self):
        with TemporaryDirectory() as tmp:
            work = Path(tmp)
            full = work / '00'
            controls = full / 'controls'
            cache = controls / 'out' / 'glade-s0of1.jsonl'
            cache.parent.mkdir(parents=True)
            binary = full / 'glade-9ac0d7e264'
            binary.write_text('#!/bin/sh\nexit 3\n')
            binary.chmod(0o700)
            full_outputs = {full / 'results-00.jsonl': '{"verdict":"fail"}\n',
                            full / 'summary-00.json': '{"counts":{"fail":1}}\n'}
            for path, contents in full_outputs.items():
                path.write_text(contents)

            ids = ('first-control', 'second-control')
            root = work / 'oracle-root'
            write_manifest(root, ids)
            chunks = work / 'chunks'
            chunks.mkdir()
            with (chunks / 'chunk-00.jsonl').open('w') as chunk, cache.open('w') as output:
                for probe in ids:
                    row = {'probe': probe, 'version': '50.0', 'kind': 'apex-test',
                           'org_shape': 'default'}
                    print(json.dumps(dict(row, control=True, native=[], glade_before=[])), file=chunk)
                    print(json.dumps(dict(row, status='observed', outcome=[], binding={})), file=output)

            failing_build = b'#!/bin/sh\nexit 2\n'

            def build(path):
                self.assertNotEqual(path, binary)
                path.write_bytes(failing_build)
                path.chmod(0o700)

            # Exercise the real Git guard in a clean checkout. The stale-cache
            # regression must also run on descendants that changed product code.
            repo = work / 'repo'
            subprocess.run(['git', 'init', '--quiet', repo], check=True)
            subprocess.run(['git', '-C', repo, '-c', 'user.name=Test',
                            '-c', 'user.email=test@example.invalid', 'commit', '--quiet',
                            '--allow-empty', '-m', 'Test baseline'], check=True)
            sha = subprocess.check_output(['git', '-C', repo, 'rev-parse', 'HEAD'], text=True).strip()
            argv = ['replay_chunk.py', '00', '--controls-only', '--work', str(work)]
            with (patch.object(sys, 'argv', argv), redirect_stdout(io.StringIO()),
                  patch.object(replay_chunk, 'REPO', repo), patch.object(replay_chunk, 'SHA', sha),
                  patch.object(replay_chunk, 'HERE', work), patch.object(replay_chunk, 'ROOT', root),
                  patch.object(replay_chunk, 'build_binary', side_effect=build) as builder):
                with self.assertRaisesRegex(SystemExit, 'control rows did not pass'):
                    replay_chunk.main()
                builder.assert_called_once()
            summary = json.loads((controls / 'summary-00.json').read_text())
            self.assertEqual(summary['binary_sha256'], hashlib.sha256(failing_build).hexdigest())
            self.assertEqual(summary['counts'], {'control-harness-error': 2})
            for line in (controls / 'results-00.jsonl').read_text().splitlines():
                self.assertIsNone(json.loads(line)['glade_now'])
            self.assertEqual([json.loads(line)['status'] for line in cache.read_text().splitlines()],
                             ['observed', 'observed', 'harness-error', 'harness-error'])
            for path, contents in full_outputs.items():
                self.assertEqual(path.read_text(), contents)

    @unittest.skipUnless(sys.platform.startswith('linux'), 'requires Linux file-size limits')
    def test_replay_resumes_after_short_cache_append(self):
        import resource
        import signal

        with TemporaryDirectory() as tmp:
            work = Path(tmp)
            binary = work / 'glade'
            binary.write_text("""#!/bin/sh
case "$1" in
    check) echo '{"status":"passed","diagnostics":[]}' ;;
    test) echo '{"status":"failed","tests":[{"status":"compile_error"}]}' ;;
esac
""")
            binary.chmod(0o700)
            ids = work / 'ids.txt'
            ids.write_text('append-control\n')
            manifest = write_manifest(work / 'oracle-root', ['append-control'])
            cache = work / 'glade-s0of1.jsonl'
            results = work / 'results.jsonl'
            command = [sys.executable, HERE / 'tools/oracle-glade-fast.py',
                       manifest, '--binary', binary, '--ids', ids]
            subprocess.run(command + ['--versions', '50.0', '--results', work / 'glade-method.jsonl'], check=True)
            (work / 'glade-debug.jsonl').write_text('{"class":"Probe","method":"observe","debug":[]}\n')
            command += ['--out-dir', work]
            subprocess.run(command + ['--versions', '50.0', '--results', results], check=True, capture_output=True)
            prior = cache.read_bytes()
            self.assertEqual(json.loads(prior)['status'], 'observed')
            with self.assertRaises(subprocess.CalledProcessError):
                subprocess.run(command + ['--versions', '51.0', '--results', cache], check=True, capture_output=True)
            self.assertEqual(cache.read_bytes(), prior)

            cache.write_bytes(prior.removesuffix(b'\n'))
            limit = len(prior) + 128

            def limit_output():
                signal.signal(signal.SIGXFSZ, signal.SIG_IGN)
                resource.setrlimit(resource.RLIMIT_FSIZE, (limit, limit))

            command += ['--versions', '50.0,51.0', '--results', results]
            interrupted = subprocess.run(command, preexec_fn=limit_output, capture_output=True)
            self.assertEqual(interrupted.returncode, 1)
            self.assertIn(b'File too large', interrupted.stderr)
            partial = cache.read_bytes()
            self.assertEqual(len(partial), limit)
            self.assertEqual(partial.splitlines(keepends=True)[0], prior)
            self.assertFalse(partial.endswith(b'\n'))

            other_cache = work / 'glade-s1of2.jsonl'
            other_tail = b'{"outcome": "\xc3'
            other_cache.write_bytes(other_tail)
            for expected_new in (1, 0):
                resumed = subprocess.run(command, capture_output=True)
                self.assertEqual(resumed.returncode, 0, resumed.stderr.decode())
                self.assertIn(f': {expected_new} pairs in '.encode(), resumed.stdout)
                lines = cache.read_bytes().splitlines(keepends=True)
                self.assertEqual(len(lines), 2)
                self.assertEqual(lines[0], prior)
                self.assertEqual(other_cache.read_bytes(), other_tail)
                self.assertEqual(results.read_bytes(), b''.join(lines))
                self.assertEqual([(row['version'], row['status']) for row in map(json.loads, lines)],
                                 [('50.0', 'observed'), ('51.0', 'observed')])

            other_cache.write_bytes(lines[1].removesuffix(b'\n'))
            cache.write_bytes(lines[0])
            resumed = subprocess.run(command, check=True, capture_output=True)
            self.assertIn(b': 0 pairs in ', resumed.stdout)
            self.assertEqual(cache.read_bytes(), lines[0])
            self.assertEqual(other_cache.read_bytes(), lines[1].removesuffix(b'\n'))
            self.assertEqual(results.read_bytes(), b''.join(lines))

            damaged = json.loads(lines[1])
            del damaged['version']
            other_cache.write_text(json.dumps(damaged) + '\n')
            with self.assertRaises(subprocess.CalledProcessError):
                subprocess.run(command, check=True, capture_output=True)


if __name__ == '__main__':
    unittest.main()
