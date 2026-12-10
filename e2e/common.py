"""Settings shared by the browser tests. Every value can be changed with an environment variable."""
import os
import subprocess
import sys
import tempfile

# The dashboard (next start or next dev) and the database the API under test uses.
BASE = os.environ.get('E2E_BASE_URL', 'http://localhost:3000')
DATABASE_URL = os.environ.get('E2E_DATABASE_URL', 'postgres://logistics:ci_only@localhost:5432/logistics_e2e?sslmode=disable')
# Screenshots taken by the tests (uploaded by CI when a suite fails).
SHOTS = os.environ.get('E2E_SHOTS', os.path.join(os.path.dirname(__file__), 'screenshots'))
TMP = tempfile.mkdtemp(prefix='e2e-')
os.makedirs(SHOTS, exist_ok=True)


def sql(query: str) -> str:
    """One value (or rows joined by new lines) from the test database."""
    out = subprocess.run(['psql', DATABASE_URL, '-tAc', query], capture_output=True, text=True)
    if out.returncode != 0:
        raise RuntimeError(out.stderr)
    return out.stdout.strip()


def finish(passed: bool) -> None:
    """Ends the suite: exit code 0 when every check passed, 1 otherwise."""
    sys.exit(0 if passed else 1)
