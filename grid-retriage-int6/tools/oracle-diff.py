"""Compare grid replays with their native observations."""
import collections
import json
import re

from oracle_common import VERSIONS


_LEAD_DML_PROBE = 'loose-0a83691bfce80cc9306407fc'
_LEAD_DML_SHAPE = 'default-776ab313ef43976d'
_LEAD_DML_ID = re.compile(
    r'(?<=\|updLead=System\.DmlException:Update failed\. First exception on row 0 with id )'
    r'00Q[A-Za-z0-9]{9}\Z'
)


def lead_dml_outcome(outcome):
    if not isinstance(outcome, list) or len(outcome) != 1 or not isinstance(outcome[0], dict):
        return None
    row = outcome[0]
    message = row.get('message')
    if (row.get('method'), row.get('status'), row.get('exception_type')) != (
        'run', 'fail', 'System.AssertException'
    ) or not isinstance(message, str):
        return None
    # The probe retains only the first 60 characters of the DML message.
    normalized, count = _LEAD_DML_ID.subn('<lead-id-prefix>', message)
    if count:
        return [dict(row, message=normalized)]
    return None


def ranges(versions):
    nums = sorted(int(v.split('.')[0]) for v in versions)
    groups = []
    for n in nums:
        if groups and n == groups[-1][-1] + 1:
            groups[-1].append(n)
        else:
            groups.append([n])
    return [f'{g[0]}.0' if len(g) == 1 else f'{g[0]}.0–{g[-1]}.0' for g in groups]


def compare(native, glade, *, record_incompatible=False):
    details = []
    for key in sorted(native.keys() | glade.keys(), key=lambda k: (k[0], int(k[1].split('.')[0]))):
        n, g = native.get(key), glade.get(key)
        if n and g and (n['kind'], n['org_shape']) != (g['kind'], g['org_shape']):
            if not record_incompatible:
                raise ValueError(f'incompatible kind or org shape for {key}')
            status = 'incompatible-capture'
        elif n is None or g is None:
            status = 'missing-native' if n is None else 'missing-glade'
        elif n['status'] != 'observed' or g['status'] != 'observed':
            status = 'unobserved'
        else:
            native_outcome, glade_outcome = n['outcome'], g['outcome']
            if (key[0] == _LEAD_DML_PROBE and key[1] in VERSIONS
                    and (n['kind'], n['org_shape']) == ('apex-test', _LEAD_DML_SHAPE)):
                native_lead = lead_dml_outcome(native_outcome)
                glade_lead = lead_dml_outcome(glade_outcome)
                if native_lead is not None and glade_lead is not None:
                    native_outcome, glade_outcome = native_lead, glade_lead
            native_value = json.dumps(native_outcome, sort_keys=True, ensure_ascii=False)
            glade_value = json.dumps(glade_outcome, sort_keys=True, ensure_ascii=False)
            status = 'equal' if native_value == glade_value else 'different'
        details.append({'probe': key[0], 'version': key[1], 'kind': (n or g)['kind'], 'status': status})
    return details


def report(details):
    byprobe = collections.defaultdict(list)
    bykind = collections.defaultdict(collections.Counter)
    for d in details:
        byprobe[(d['probe'], d['kind'])].append(d)
        bykind[d['kind']][d['status']] += 1
    lines = ['# Version oracle diff', '', '| Kind | Equal | Different | Missing native | Missing Glade | Missing both | Unobserved | Skipped probes |',
             '| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |']
    for kind, c in sorted(bykind.items()):
        lines.append(f"| {kind} | {c['equal']} | {c['different']} | {c['missing-native']} | {c['missing-glade']} | {c['missing-both']} | {c['unobserved']} | {c['skipped']} |")
    lines += ['', '| Probe | Kind | Different versions | First difference B | Incomplete versions |',
              '| --- | --- | --- | --- | --- |']
    for (probe, kind), rows in sorted(byprobe.items()):
        differing = [r['version'] for r in rows if r['status'] == 'different']
        missing = [r['version'] for r in rows if r['status'] not in ('equal', 'different')]
        b = min(differing, key=lambda v: int(v.split('.')[0])) if differing else '—'
        lines.append(f"| {probe} | {kind} | {', '.join(ranges(differing)) or '—'} | {b} | {', '.join(ranges(missing)) or '—'} |")
    return '\n'.join(lines) + '\n'
