"""Replay exact probe/version keys and compare them to the original chunk receipts."""
from pathlib import Path
import runpy
import sys


if __name__ == '__main__':
    tools = Path(__file__).resolve().parents[1] / 'advisor/oracle/fold11-deployment'
    sys.path.insert(0, str(tools))
    runpy.run_path(str(tools / Path(__file__).name), run_name='__main__')
