"""Runs the browser suites one by one, each on fresh demo data (reset.sh). Exit code 1 if any suite fails.

    python e2e/run.py                      # every suite
    python e2e/run.py test_demo_flow.py    # one suite
"""
import os
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
SUITES = ['test_demo_flow.py', 'test_edit_request.py', 'test_edit_lists.py', 'test_excel_import.py',
          'test_sign_out.py', 'test_booking_config.py', 'test_manual_vehicle.py', 'test_branch_location.py', 'test_pagination.py', 'test_pagination_detail.py', 'test_rebroadcast.py', 'test_allocation_criteria.py', 'test_allocation_rules.py', 'test_request_extras.py', 'test_booking_filters.py', 'test_offer_wording.py', 'test_expiry_reasons.py', 'test_demo_reset.py', 'test_layout.py']

failed = []
for suite in sys.argv[1:] or SUITES:
    print(f'\n=== {suite}', flush=True)
    subprocess.run(['bash', os.path.join(HERE, 'reset.sh')], check=True)
    started = time.time()
    code = subprocess.run([sys.executable, os.path.join(HERE, suite)], cwd=HERE).returncode
    print(f'=== {suite}: {"passed" if code == 0 else "FAILED"} in {time.time() - started:.0f}s', flush=True)
    if code != 0:
        failed.append(suite)

print('\nFailed: ' + ', '.join(failed) if failed else '\nAll suites passed')
sys.exit(1 if failed else 0)
