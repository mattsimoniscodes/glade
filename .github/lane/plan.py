#!/usr/bin/env python3
"""plan.py: build the lane job plan (plan.json + matrix output). Balancing input: .github/lane/hist.json (measured seconds of an earlier lane run).
Packages whose measured wall >= SPLIT_MIN are split by top-level test (LPT, discovered with go test -list); the rest run whole, LPT-packed.
TestCPUTimeNativeConformance is split by its API-version subtests (a single 63 min test otherwise). Env: LANE_TARGET (est seconds per job, default 1500)."""
import hashlib, json, math, os, re, statistics, subprocess, sys
T = float(os.environ.get('LANE_TARGET', '1500')); SPLIT_MIN = 900.0; SETUP = 150.0
PAR = {'internal/apextest': 2}; SLOW = 1.3         # apextest top-level tests run one at a time: two concurrent processes per 4-core job
BROWSER = re.compile(r'^(internal/(lwc|lwcruntime|lwcbrowser|gladehome|testdaemon|playground|server|visualforce)(/|$)|cmd/glade$)')
SUBSPLIT = {'TestCPUTimeNativeConformance'}
H = lambda n: 'h' + hashlib.sha1(n.encode()).hexdigest()[:12]
hp = '.github/lane/hist.json'
hist = json.load(open(hp)) if os.path.exists(hp) else {'pkg': {}, 'tests': {}, 'subs': {}}
mod = subprocess.check_output(['go', 'list', '-m'], text=True).strip()
pk = {}
for line in subprocess.check_output(['go', 'list', '-f', '{{.ImportPath}} {{len .TestGoFiles}} {{len .XTestGoFiles}}', './...'], text=True).splitlines():
    ip, a, b = line.split(); rel = ip[len(mod) + 1:] if ip != mod else '.'
    if int(a) + int(b): pk[rel] = ip
split = sorted(p for p in pk if hist['pkg'].get(p, 0) >= SPLIT_MIN and p in hist['tests'])
disc = {}
if split:
    out = subprocess.run(['go', 'test', '-list', '^Test'] + ['./' + p for p in split], capture_output=True, text=True)
    cur = []
    for l in out.stdout.splitlines():
        if re.fullmatch(r'Test\w*', l): cur.append(l)
        elif l.startswith('ok'):
            ip = l.split()[1]; rel = ip[len(mod) + 1:]; disc[rel] = sorted(set(cur)); cur = []
        else: cur = []
    for p in split:
        if not disc.get(p): sys.exit('discovery produced no tests for ' + p + ': ' + out.stderr[-300:])
esc = lambda x: re.sub(r'([\\.+*?()|\[\]{}^$])', r'\\\1', x)
def lpt(items, n):   # items [(w, payload)] -> n bins
    bins = [[0.0, []] for _ in range(n)]
    for w, it in sorted(items, key=lambda x: (-x[0], str(x[1]))):
        b = min(bins, key=lambda b: (b[0], len(b[1]))); b[0] += w; b[1].append(it)
    return bins
jobs = []; subs = {}
for p in split:
    ht = hist['tests'][p]; dflt = statistics.median(ht.values()) if ht else 1.0
    items = []
    for t in disc[p]:
        if t in SUBSPLIT and hist['subs'].get(t):
            lv = {}
            for k, v in hist['subs'][t].items():
                parts = k.split('/')
                key = tuple(parts[1:3]) if parts[1] == 'versioned' and len(parts) > 2 else (parts[1],)
                lv[key] = lv.get(key, 0) + v
            subs[t] = ['/'.join((t,) + k) for k in sorted(lv)]
            for k, w in lv.items(): items.append((w, ('sub', t, k)))
        else: items.append((max(ht.get(H(t), dflt), 0.3), ('t', t)))   # floor: zero-time tests still spread across jobs
    par = PAR.get(p, 1); W = sum(w for w, _ in items) * (SLOW / par if par > 1 else 1)
    n = max(1, math.ceil(W / T))
    for tot, its in lpt(items, n):
        wmap = {str(it): w for w, it in items}
        lb = lpt([(wmap[str(it)], it) for it in its], par)
        est = max(b[0] for b in lb) * (SLOW if par > 1 else 1) + SETUP
        ents = []
        for b in lb:
            tl = sorted(it[1] for it in b[1] if it[0] == 't'); lane = []
            while tl:   # keep each -run argument well under the 128 KiB single-argument limit
                ch, size = [], 0
                while tl and size + len(tl[0]) + 1 < 60000: ch.append(tl.pop(0)); size += len(ch[-1]) + 1
                lane.append({'pkg': ['./' + p], 'run': '^(' + '|'.join(ch) + ')$', 'timeout': '0', 'n': len(ch)})
            sb = {}
            for it in b[1]:
                if it[0] == 'sub': sb.setdefault((it[1], it[2][0] == 'versioned'), []).append(it[2])
            for (t, ver), ks in sorted(sb.items()):
                names = '|'.join(esc(k[-1]) for k in sorted(ks))
                lane.append({'pkg': ['./' + p], 'run': '^%s$/%s^(%s)$' % (t, '^versioned$/' if ver else '', names), 'timeout': '0', 'n': len(ks)})
            ents.append(lane)
        jobs.append({'pkgs': [p], 'lanes': [l for l in ents if l], 'est': est})
rest = [p for p in pk if p not in split]
# scripts has 20 s subprocess timeouts that trip when it shares a 4-core runner with other packages: dedicated job, one package process at a time
if 'scripts' in rest:
    jobs.append({'pkgs': ['scripts'], 'lanes': [[{'pkg': ['./scripts'], 'run': None, 'timeout': '90m', 'n': 1, 'flags': ['-p', '1']}]], 'est': hist['pkg'].get('scripts', 600.0) + SETUP})
rest_dedicated = 0
for pool, sel in (('b', [p for p in rest if BROWSER.search(p)]), ('n', [p for p in rest if not BROWSER.search(p) and p != 'scripts'])):
    if not sel: continue
    items = [(hist['pkg'].get(p, 30.0), p) for p in sel]
    n = max(1, math.ceil(sum(w for w, _ in items) / T))
    for tot, ps in lpt(items, n): jobs.append({'pkgs': sorted(ps), 'lanes': [[{'pkg': ['./' + x for x in sorted(ps)], 'run': None, 'timeout': '90m', 'n': len(ps)}]], 'est': tot + SETUP})
jobs.sort(key=lambda j: -j['est'])
cnt = {}
for i, j in enumerate(jobs):
    base = 'apextest' if j['pkgs'] == ['internal/apextest'] else j['pkgs'][0].replace('internal/', '').replace('/', '-') if len(j['pkgs']) == 1 else ('rest-b' if any(BROWSER.search(x) for x in j['pkgs']) else 'rest-n')
    cnt[base] = cnt.get(base, 0) + 1; j['name'] = '%s-%d' % (base, cnt[base]); j['idx'] = i
    j['browser'] = int(any(BROWSER.search(x) for x in j['pkgs'])); j['node'] = int(j['pkgs'] != ['internal/apextest'])
plan = {'version': 2, 'jobs': jobs, 'disc': disc, 'subs': subs, 'split': split, 'rest': rest}
os.makedirs('lane-plan', exist_ok=True); json.dump(plan, open('lane-plan/plan.json', 'w'))
matrix = [{'name': j['name'], 'idx': j['idx'], 'node': j['node'], 'browser': j['browser'], 'os': 'ubuntu-24.04' if j['browser'] else 'ubuntu-latest'} for j in jobs]
print('jobs=%d est_total=%ds est_max=%ds' % (len(jobs), sum(j['est'] for j in jobs), jobs[0]['est']), file=sys.stderr)
for j in jobs: print('  %-22s est %5ds lanes=%d pkgs=%s' % (j['name'], j['est'], len(j['lanes']), ','.join(j['pkgs'])[:60]), file=sys.stderr)
if os.environ.get('GITHUB_OUTPUT'):
    open(os.environ['GITHUB_OUTPUT'], 'a').write('matrix=' + json.dumps(matrix, separators=(',', ':')) + '\n')
