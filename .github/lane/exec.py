#!/usr/bin/env python3
"""exec.py <plan.json> <idx> <outdir> <name>: run one job's lanes concurrently; entries within a lane run in order. Writes <name>.L<l>.E<e>.{json.gz,rc,meta}, <name>.L<l>.err."""
import gzip, json, os, subprocess, sys, threading, time
plan, idx, out, name = sys.argv[1], int(sys.argv[2]), sys.argv[3], sys.argv[4]
job = json.load(open(plan))['jobs'][idx]
def lane(li, ents):
    for ei, e in enumerate(ents):
        base = '%s/%s.L%d.E%d' % (out, name, li, ei)
        cmd = ['go', 'test', '-count=1', '-json', '-timeout=' + e['timeout']] + e.get('flags', []) + (['-run', e['run']] if e.get('run') else []) + e['pkg']
        t0 = time.time()
        with gzip.open(base + '.json.gz', 'wb', compresslevel=1) as gz, open('%s/%s.L%d.err' % (out, name, li), 'ab') as er:
            p = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=er)
            for chunk in iter(lambda: p.stdout.read(1 << 20), b''): gz.write(chunk)
            rc = p.wait()
        open(base + '.rc', 'w').write('%d\n' % rc)
        open(base + '.meta', 'w').write('name=%s\nlane=%d\nentry=%d\npkgs=%s\nrun_bytes=%d\nwall=%d\nrc=%d\n' % (name, li, ei, ' '.join(e['pkg']), len(e.get('run') or ''), time.time() - t0, rc))
ts = [threading.Thread(target=lane, args=(i, l)) for i, l in enumerate(job['lanes'])]
[t.start() for t in ts]; [t.join() for t in ts]
