"""Tests for the deployment phase of an Apex test replay."""
from collections import Counter
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from replay_chunk import load

glade = load('oracle-glade')


class DeploymentGateTest(unittest.TestCase):
    def test_component_failures_stop_method_selection(self):
        errors = [
            {'file': 'classes/Unused.cls', 'message': 'Invalid type: Missing',
             'line': 3, 'column': 12, 'code': 'GLADESEMA019'},
            {'file': 'flows/Unavailable.flow-meta.xml', 'message': 'Action unavailable'},
        ]
        report = {'status': 'failed', 'diagnostics': [dict(error, severity='error') for error in errors]}
        with patch.object(glade, 'json_command', return_value=(1, report)) as command:
            self.assertEqual(glade.run_test('glade', Path('project'), {}, '50.0'),
                             {'success': False, 'errors': errors})
            command.assert_called_once_with('glade', 'check', '--project', 'project', '--json',
                                            env=dict(os.environ, GLADE_ORACLE_DEPLOY_CHECK='1'))

    def test_nonterminal_check_is_a_harness_error(self):
        with patch.object(glade, 'json_command', return_value=(2, {'status': 'failed'})):
            with self.assertRaisesRegex(RuntimeError, 'compile outcome'):
                glade.run_test('glade', Path('project'), {}, '50.0')


@unittest.skipUnless(os.environ.get('GLADE_ORACLE_BINARY'), 'requires a built oracle overlay')
class DeploymentOverlayTest(unittest.TestCase):
    conformance = Path(__file__).resolve().parents[1] / 'internal/apextest/testdata/conformance'

    def check_fixture(self, api, classes, triggers=None, class_apis=None):
        with tempfile.TemporaryDirectory() as tmp:
            project = Path(tmp)
            (project / 'sfdx-project.json').write_text(json.dumps({
                'sourceApiVersion': api,
                'packageDirectories': [{'path': 'force-app', 'default': True}],
            }))
            for directory, extension, kind, sources, apis in (
                ('classes', '.cls', 'ApexClass', classes, class_apis or {}),
                ('triggers', '.trigger', 'ApexTrigger', triggers or {}, {}),
            ):
                target = project / 'force-app/main/default' / directory
                if sources:
                    target.mkdir(parents=True)
                for name, source in sources.items():
                    (target / (name + extension)).write_text(source)
                    (target / (name + extension + '-meta.xml')).write_text(
                        f'<{kind} xmlns="http://soap.sforce.com/2006/04/metadata">'
                        f'<apiVersion>{apis.get(name, api)}</apiVersion>'
                        f'<status>Active</status></{kind}>')
            result = glade.check_metadata(os.environ['GLADE_ORACLE_BINARY'], project, component_errors=True)
            self.assertFalse(result['success'])
            return result['errors']

    def test_dependency_failures_match_native_compile_gate(self):
        data = json.loads((self.conformance / 'compile_gate.json').read_text())
        rows = {row['id']: row for row in data['rows']}
        for case, api in (
            ('GATE2-09', '62.0'),
            ('GATE4-02', '62.0'),
            ('GATE4-01', '62.0'),
            ('GATE4-01', '67.0'),
            ('GATE4-01R', '62.0'),
            ('GATE4-01R', '67.0'),
            ('GATE2-05', '62.0'),
            ('GATE2-05S', '62.0'),
            ('GATE2-05P', '62.0'),
            ('GATE2-05P', '67.0'),
        ):
            with self.subTest(case=case, api=api):
                row = rows[case]
                errors = self.check_fixture(api, row['classes'], class_apis=row.get('classApis'))
                self.assertEqual(
                    Counter((Path(e['file']).stem, e['line'], e['message']) for e in errors),
                    Counter((e['name'], e['line'], e['problem']) for e in row['native'][api]['compile']),
                )

    def test_case131_trigger_dependencies_point_to_own_references(self):
        rows = json.loads((self.conformance / 'source_boundary/case131/cases.json').read_text())
        row = next(r for r in rows if (r['api'], r['id'], r['route']) ==
                   ('62.0', 'invalid-public', 'checkOnly'))
        errors = self.check_fixture(row['api'], row['classes'], row['triggers'])
        self.assertEqual(
            Counter((Path(e['file']).stem, e['line'], e['column'], e['message']) for e in errors),
            Counter((e['fullName'], e['lineNumber'], e['columnNumber'], e['problem'])
                    for e in row['native']['failures']),
        )
