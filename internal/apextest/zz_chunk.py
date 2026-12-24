#!/usr/bin/env python3
"""chunk.py <test binary> <-test.* flags>: run the binary's selected top-level tests in many short processes.
Prints go test -v output (one process's output at a time) and exits 0 only if every listed test ended PASS or SKIP.
A test without a verdict is rerun once alone, then reported as failed with NOT-FINISHED.
zz_chunk.json in the working directory (written by chunkrun.sh) may set max_n, max_s, weights {name: seconds} and alone [names].
Each process gets GOMEMLIMIT = free memory at start / processes at once, at most 3 GiB.
Env (tests/tuning): CHUNK_MAX_S=40 CHUNK_MAX_N=15 CHUNK_PAR CHUNK_PROC_TIMEOUT=3600 CHUNK_TOKENS=/tmp/glade-chunk-tokens"""
import fcntl, json, os, re, signal, subprocess, sys, tempfile, time

E = os.environ
VERDICT = re.compile(r'^--- (PASS|FAIL|SKIP): ([^\s/]+)', re.M)

def seconds(text):
    """Go duration (1h40m0s, 500ms) to seconds."""
    unit = {'h': 3600, 'm': 60, 's': 1, 'ms': 1e-3, 'us': 1e-6, 'µs': 1e-6, 'ns': 1e-9}
    return sum(float(n) * unit[u] for n, u in re.findall(r'([\d.]+)(ms|us|µs|ns|h|m|s)', text))

def host():
    """(cores, available memory in GiB)"""
    cores = len(os.sched_getaffinity(0)) if hasattr(os, 'sched_getaffinity') else os.cpu_count()
    try:
        avail = int(re.search(r'MemAvailable:\s+(\d+)', open('/proc/meminfo').read()).group(1)) / 1048576
    except OSError:
        out = subprocess.run(['/usr/bin/vm_stat'], capture_output=True, text=True).stdout
        page = int(re.search(r'page size of (\d+)', out).group(1))
        avail = page * sum(int(x) for x in re.findall(r'Pages (?:free|inactive|speculative):\s+(\d+)', out)) / 2**30
    return cores or 1, avail

def parallel(cores, avail_gib):
    return max(1, min(cores // 2, int(avail_gib // 2)))

def token(n):
    """One of n host-wide tokens (all chunk runs on a host share them), or None."""
    d = E.get('CHUNK_TOKENS', '/tmp/glade-chunk-tokens')
    try:
        os.makedirs(d, exist_ok=True)
        for i in range(n):
            f = open(f'{d}/{i}', 'a')
            try:
                fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
                return f
            except OSError:
                f.close()
    except OSError:
        pass
    return None

def pack(names, weight, max_s, max_n, alone=()):
    """Longest first; a chunk holds at most max_s recorded seconds or max_n tests (a longer test is alone,
    and so is every name in alone: tests known to hold much live memory)."""
    names, big = list(names), set(alone)
    chunks, cur, total = [[n] for n in sorted(big.intersection(names))], [], 0.0
    for n in sorted(set(names) - big, key=lambda n: (-weight(n), n)):
        if cur and (total + weight(n) > max_s or len(cur) >= max_n):
            chunks.append(cur)
            cur, total = [], 0.0
        cur.append(n)
        total += weight(n)
    if cur:
        chunks.append(cur)
    return sorted(chunks, key=lambda c: -sum(map(weight, c)))

def mem_limit_mib(avail_gib, procs):
    return max(1024, min(3072, int(avail_gib * 1024 / procs)))

def config():
    try:
        return json.load(open('zz_chunk.json'))
    except (OSError, ValueError):
        return {}

def weights(extra={}):
    try:
        d = {e['name']: e['durationMillis'] / 1000 for e in json.load(open('testdata/shard_durations.json'))['tests']}
    except (OSError, ValueError, KeyError):
        d = {}
    v = sorted(d.values())
    fallback = v[(len(v) - 1) // 2] if v else 1.0
    d.update(extra)
    return lambda n: d.get(n, fallback)

def tree_rss_mib(pids):
    """Resident memory of the given processes and their descendants now (Linux only, else 0)."""
    kids, rss = {}, {}
    try:
        for p in os.listdir('/proc'):
            if p.isdigit():
                try:
                    f = open(f'/proc/{p}/stat').read().rsplit(')', 1)[1].split()
                except OSError:
                    continue
                kids.setdefault(int(f[1]), []).append(int(p))
                rss[int(p)] = int(f[21]) * os.sysconf('SC_PAGE_SIZE')
    except OSError:
        return 0
    todo, total = list(pids), 0
    while todo:
        p = todo.pop()
        total += rss.get(p, 0)
        todo += kids.get(p, [])
    return total / 2**20

def descendants(pid):
    out = subprocess.run(['ps', '-A', '-o', 'pid=,ppid='], capture_output=True, text=True).stdout.split()
    kids = {}
    for p, pp in zip(out[::2], out[1::2]):
        kids.setdefault(int(pp), []).append(int(p))
    found, todo = [], [pid]
    while todo:
        p = todo.pop()
        found.append(p)
        todo += kids.get(p, [])
    return found

def kill(p):
    for pid in descendants(p.pid):
        try:
            os.kill(pid, signal.SIGKILL)
        except OSError:
            pass

def main(argv):
    binary, flags = argv[0], {}
    for a in argv[1:]:
        k, _, v = a.lstrip('-').partition('=')
        flags[k] = v if _ else 'true'
    run = flags.pop('test.run', '') or '.'
    skip = flags.pop('test.skip', '')
    limit = seconds(flags.pop('test.timeout', '') or '0s')
    for k in ('test.paniconexit0', 'test.v', 'test.count', 'test.testlogfile'):
        flags.pop(k, None)
    env = {k: v for k, v in E.items() if k != 'GLADE_APEXTEST_SHARD'}
    env.update(GOGC='100', GOMAXPROCS='2')
    start = time.time()
    deadline = start + limit - min(60, limit / 10) if limit else None

    top, _, sub = run.partition('/')
    def listed(pattern):
        r = subprocess.run([binary, f'-test.list={pattern}'], capture_output=True, text=True, env=env, timeout=600)
        if r.returncode:
            sys.exit(f'chunk: -test.list failed rc={r.returncode}\n{r.stdout}{r.stderr}')
        return [n for n in r.stdout.split() if re.fullmatch(r'(Test|Example|Fuzz)\w*', n)]
    names = sorted(set(listed(top)))
    if skip and '/' not in skip:
        names = sorted(set(names) - set(listed(skip)))
    if not names:
        print('testing: warning: no tests to run\nPASS')
        return 0

    cores, avail = host()
    cap = int(E.get('CHUNK_PAR') or parallel(cores, avail))
    conf = config()
    weight = weights(conf.get('weights', {}))
    max_s = float(E.get('CHUNK_MAX_S') or conf.get('max_s', 40))
    max_n = int(E.get('CHUNK_MAX_N') or conf.get('max_n', 15))
    env['GOMEMLIMIT'] = f'{mem_limit_mib(avail, cap)}MiB'
    queue = [(c, False) for c in pack(names, weight, max_s, max_n, conf.get('alone', ()))]
    print(f'CHUNK-PLAN tests={len(names)} processes={len(queue)} parallel={cap} cores={cores} avail_gib={avail:.1f} memlimit={env["GOMEMLIMIT"]} max_n={max_n} max_s={max_s:.0f}', flush=True)
    proc_limit = float(E.get('CHUNK_PROC_TIMEOUT', 3600))
    passthrough = [f'-{k}={v}' for k, v in flags.items()]
    result, running, started, peak_child, peak_total, crashes, bad_exit, last_mem = {}, {}, 0, 0.0, 0.0, 0, 0, 0.0
    tmp = tempfile.mkdtemp(prefix='chunk-')

    while queue or running:
        late = deadline and time.time() > deadline
        while queue and not late and len(running) < cap:
            tk = token(max(1, cores // 2))
            if running and (tk is None or host()[1] < 2):
                if tk:
                    tk.close()
                break
            chunk, alone = queue.pop(0)
            started += 1
            pattern = '^(' + '|'.join(chunk) + ')$' + ('/' + sub if sub else '')
            t = min(proc_limit, max(1, deadline - time.time())) if deadline else proc_limit
            out = open(f'{tmp}/{started}', 'w+b')
            p = subprocess.Popen([binary, '-test.v=true', f'-test.run={pattern}', '-test.count=1', f'-test.timeout={t:.3f}s', *passthrough],
                                 stdout=out, stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL, env=env)
            running[p.pid] = dict(p=p, chunk=chunk, alone=alone, out=out, token=tk, end=time.time() + t + min(30, t), t0=time.time(), n=started)
        if time.time() - last_mem > 5:
            last_mem = time.time()
            peak_total = max(peak_total, tree_rss_mib(running))
        time.sleep(0.2)
        for pid in list(running):
            j = running[pid]
            got, status, usage = os.wait4(pid, os.WNOHANG)
            if not got:
                if time.time() > j['end'] or (deadline and time.time() > deadline + min(30, limit / 20)):
                    kill(j['p'])
                continue
            del running[pid]
            rc = os.waitstatus_to_exitcode(status)
            j['p'].returncode = rc
            if j['token']:
                j['token'].close()
            mib = usage.ru_maxrss / (1048576 if sys.platform == 'darwin' else 1024)
            peak_child = max(peak_child, mib)
            j['out'].seek(0)
            text = j['out'].read().decode('utf-8', 'replace')
            j['out'].close()
            os.unlink(f'{tmp}/{j["n"]}')
            lines = text.rstrip('\n').split('\n') if text else []
            while lines and lines[-1] in ('PASS', 'FAIL'):
                lines.pop()
            if lines:
                print('\n'.join(lines))
            done = {}
            for verdict, name in VERDICT.findall(text):
                if name in j['chunk'] and done.get(name) != 'FAIL':
                    done[name] = verdict
            result.update(done)
            missing = [n for n in j['chunk'] if n not in done]
            print(f'CHUNK-PROCESS {j["n"]} rc={rc} tests={len(j["chunk"])} unfinished={len(missing)} wall_s={time.time() - j["t0"]:.0f} peak_mib={mib:.0f} first={j["chunk"][0]}', flush=True)
            if missing:
                crashes += 1
                if j['alone']:
                    for n in missing:
                        result[n] = 'NOT-FINISHED'
                        print(f'--- FAIL: {n} (0.00s)\n    NOT-FINISHED: no verdict in its chunk or alone (rc={rc})', flush=True)
                else:
                    queue[:0] = [([n], True) for n in missing]
            elif rc and 'FAIL' not in done.values():
                bad_exit += 1
                print(f'FAIL chunk process {j["n"]} exited {rc} with no failed test: {",".join(j["chunk"])}', flush=True)
        if late and not running:
            break
    os.rmdir(tmp)
    for n in names:
        if n not in result:
            result[n] = 'NOT-FINISHED'
            print(f'--- FAIL: {n} (0.00s)\n    NOT-FINISHED: the run\'s time limit came first')
    count = {v: sum(1 for r in result.values() if r == v) for v in ('PASS', 'SKIP', 'FAIL', 'NOT-FINISHED')}
    for n in names:
        if result[n] == 'NOT-FINISHED':
            print(f'CHUNK-NOT-FINISHED {n}')
    print(f'CHUNK-SUMMARY listed={len(names)} pass={count["PASS"]} skip={count["SKIP"]} fail={count["FAIL"]} not_finished={count["NOT-FINISHED"]} '
          f'processes={started} parallel={cap} crashed={crashes} peak_child_mib={peak_child:.0f} peak_total_mib={peak_total:.0f} wall_s={time.time() - start:.0f}')
    bad = count['FAIL'] or count['NOT-FINISHED'] or bad_exit
    print('FAIL' if bad else 'PASS', flush=True)
    return 1 if bad else 0

if __name__ == '__main__':
    sys.exit(main(sys.argv[1:]))
