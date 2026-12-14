#!/usr/bin/env python3
"""Build the candidate from a read-only checkout with the oracle test debug hook."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile


def replace_once(source, old, new):
    if source.count(old) != 1:
        raise ValueError('candidate changed at the oracle debug hook; review the overlay')
    return source.replace(old, new)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('checkout', type=Path)
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    checkout = args.checkout.resolve()
    binary = args.out.resolve()
    binary.parent.mkdir(parents=True, exist_ok=True)
    runner = 'internal/apextest/runner.go'
    cli = 'internal/gladecli/test_command.go'
    exec_cli = 'internal/gladecli/cli.go'
    with tempfile.TemporaryDirectory(prefix='oracle-glade-build-', dir=binary.parent) as tmp:
        root = Path(tmp)
        deployment = Path(__file__).resolve().parent / 'overlay/deployment.go.txt'
        deployment_source = deployment.read_text()
        dependency_scope = checkout / 'internal/apextest/compile_gate_dependency_scope.go'
        # The pinned replay source predates trigger dependency locations and
        # uses the root diagnostic range. Only newer checkouts have this hook.
        scope = dependency_scope.read_text() if dependency_scope.is_file() else ''
        if 'func compileGateDependentProblem(' in scope:
            deployment_source = (
                Path(__file__).resolve().parents[2]
                / 'advisor/oracle/fold11-deployment/tools/overlay/deployment.go.txt'
            ).read_text()
        elif 'func compileGateTriggerDependencyProblem(' in scope:
            deployment_source = replace_once(deployment_source, '// ORACLE_TRIGGER_DEPENDENCY_LOCATION',
                                             '''if _, position := compileGateTriggerDependencyProblem(index, excluded.File, excluded.DependsOn, sources); position != nil {
			location = &diagnostic.Range{Start: *position, End: *position}
		}''')
        deployment_replacement = root / 'oracle_deployment.go'
        deployment_replacement.write_text(deployment_source)
        subprocess.run(['gofmt', '-w', deployment_replacement], check=True)
        replacements = {str(checkout / 'internal/apextest/oracle_deployment.go'): str(deployment_replacement)}
        for path in (runner, cli, exec_cli):
            original = checkout / path
            replacement = root / Path(path).name
            source = original.read_text()
            if path == runner:
                source = replace_once(source, 'debugSink func(class, method string, lines []string)',
                                      'debugSink func(class, method string, lines []string)\n'
                                      '\tOracleDebugSink func(class, method string, lines []string)')
                source = replace_once(source, '\tif opts.debugSink != nil {',
                                      '\tif opts.OracleDebugSink != nil {\n'
                                      '\t\topts.OracleDebugSink(testCase.ClassName, testCase.MethodName, result.Debug)\n'
                                      '\t}\n\tif opts.debugSink != nil {')
            elif path == cli:
                source = replace_once(source, '\tdurationHistory, err := loadCLIDurationHistory(durationHistoryPath)',
                                      '''	if path := os.Getenv("GLADE_ORACLE_TEST_DEBUG_FILE"); path != "" {
		file, openErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if openErr != nil {
			return testreport.Run{}, openErr
		}
		defer file.Close()
		testOpts.OracleDebugSink = func(class, method string, lines []string) {
			// Encode writes a whole record. os.File supports concurrent writes.
			_ = json.NewEncoder(file).Encode(map[string]any{"class": class, "method": method, "debug": lines})
		}
	}
	durationHistory, err := loadCLIDurationHistory(durationHistoryPath)''')
            else:
                deploy_hook = '\tresult = withProjectSourceWarnings(result, p)'
                source = replace_once(source, deploy_hook, '''	if os.Getenv("GLADE_ORACLE_DEPLOY_CHECK") == "1" && result.HasErrors() {
		diags, err := apextest.OracleDeploymentDiagnostics(index, &buildArtifacts, result.Diagnostics)
		if err != nil {
			return sema.Result{}, err
		}
		result.Summary.Diagnostics += len(diags) - len(result.Diagnostics)
		result.Diagnostics = diags
	}
''' + deploy_hook)
                source = replace_once(source, '\tresult, execErr := machine.Execute(program)',
                                      '''	if os.Getenv("GLADE_ORACLE_COMPILE_ONLY") == "1" {
		fmt.Fprintln(w, "oracle anonymous compilation passed")
		return nil
	}
	result, execErr := machine.Execute(program)''')
            replacement.write_text(source)
            subprocess.run(['gofmt', '-w', replacement], check=True)
            replacements[str(original)] = str(replacement)
        overlay = root / 'overlay.json'
        overlay.write_text(json.dumps({'Replace': replacements}))
        env = dict(os.environ, CGO_ENABLED='1', GOWORK='off')
        env.setdefault('GOMAXPROCS', '2')
        temporary_binary = root / 'glade'
        subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-overlay', overlay,
                        '-o', temporary_binary, './cmd/glade'],
                       cwd=checkout, check=True, env=env)
        temporary_binary.replace(binary)


if __name__ == '__main__':
    main()
