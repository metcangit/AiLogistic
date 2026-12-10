# Browser tests

Playwright (Python) runs the real dashboard against the real API, the way the demo is given. CI runs every suite
on each push to main and on pull requests; each suite starts from fresh demo data.

| Suite | What it checks |
| --- | --- |
| `test_demo_flow.py` | The 16 Dec demo script, parts 1 to 6 (18 steps) |
| `test_edit_request.py` | Edit a request before anyone accepts; Copy as new request |
| `test_edit_lists.py` | Edit and Switch on/off on every master and settings list |
| `test_excel_import.py` | Import from Excel on every list |
| `test_sign_out.py` | Sign out while a side panel is open |
| `test_offer_wording.py` | No screen says "bid" |
| `test_layout.py` | Every screen at phone, tablet and desktop width |

## Run on your Mac

Needs a disposable PostgreSQL database (never the demo one: every suite empties it), Python 3, and the
dashboard running on http://localhost:3000.

```
cd backend && go build -o /tmp/e2e-bin/api ./cmd/api && go build -o /tmp/e2e-bin/seed-admin ./cmd/seed-admin && go build -o /tmp/e2e-bin/seed-demo ./cmd/seed-demo && cd ..
python3 -m pip install -r e2e/requirements.txt && python3 -m playwright install chromium
export E2E_BIN=/tmp/e2e-bin E2E_DATABASE_URL='postgres://logistics:<password>@localhost:25432/logistics_e2e?sslmode=disable' TZ=Asia/Kolkata
python3 e2e/run.py                     # or: python3 e2e/run.py test_demo_flow.py
```

Times are typed and checked in India time, so run with `TZ=Asia/Kolkata`. Screenshots land in `e2e/screenshots/`.
