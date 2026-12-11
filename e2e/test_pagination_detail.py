"""Lists inside pages and panels show 10 at a time with Previous/Next: a carrier's vehicles, a request's history,
allocation rules. Short lists show no pager."""
from common import BASE, SHOTS, finish, sql
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
car = sql("select code from carriers where name='Northline Carriers'")
vt = sql("select code from vehicle_types where name='Tempo 14 ft'")
sql(f"insert into vehicles (registration_number, vehicle_type_code, carrier_code, is_active, created_by, updated_by) "
    f"select 'PG 01 AA '||lpad(i::text,4,'0'), '{vt}', '{car}', true, 'e2e', 'e2e' from generate_series(1,15) i")
vehicles = int(sql(f"select count(*) from vehicles where carrier_code='{car}'"))
req = sql("select code from booking_requests order by code limit 1")
sql(f"insert into booking_histories (booking_request_code, status_code, description, created_by, updated_by, created_at, updated_at) "
    f"select '{req}', status_code, 'Paging step '||i, 'e2e', 'e2e', now() - (i||' minutes')::interval, now() - (i||' minutes')::interval "
    f"from booking_requests, generate_series(1,12) i where code='{req}'")
steps = int(sql(f"select count(*) from booking_histories where booking_request_code='{req}'"))
sql("insert into bid_allocation_rules (name, strategy, customer_code, created_by, updated_by) "
    "select 'Paging rule '||lpad(i::text,2,'0'), 'MANUAL', 'USR-'||lpad((900000+i)::text,6,'0'), 'e2e', 'e2e' from generate_series(1,12) i")
rules = int(sql("select count(*) from bid_allocation_rules"))
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    pg = br.new_page(viewport={'width': 1440, 'height': 1000}); pg.on('pageerror', lambda e: errs.append(str(e)))
    pg.goto(B + '/login'); pg.get_by_label('Email').fill('admin@demo.ailogistic.in'); pg.get_by_label('Password').fill('demo-password-1')
    pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500)
    expect.set_options(timeout=8000)

    pg.goto(B + f'/carriers/{car}'); pg.wait_for_load_state('networkidle')
    pager = pg.get_by_role('navigation', name='Pages')
    ok('carrier: one pager (vehicles only)', pager.count() == 1)
    ok('carrier: 10 vehicles on page 1', f'1–10 of {vehicles} vehicles' in pager.inner_text(), pager.inner_text().replace('\n', ' '))
    pager.get_by_role('button', name='Next').click()
    ok('carrier: Next shows the rest', f'11–{vehicles} of {vehicles}' in pager.inner_text())
    pg.screenshot(path=SHOTS + '/pagination-carrier.png', full_page=True)

    pg.goto(B + f'/bookings?request={req}'); pg.wait_for_load_state('networkidle')
    panel = pg.get_by_role('dialog'); pager = panel.get_by_role('navigation', name='Pages')
    ok('request history: 10 steps a page', f'1–10 of {steps} steps' in pager.inner_text(), pager.inner_text().replace('\n', ' ') if pager.count() else 'no pager')
    ok('request history: newest first on page 1', panel.get_by_text('Paging step 1', exact=True).count() == 1 and panel.get_by_text('Paging step 12', exact=True).count() == 0)
    pager.get_by_role('button', name='Next').click()
    ok('request history: page 2', panel.get_by_text('Paging step 12', exact=True).count() == 1)

    pg.goto(B + '/settings/bid-allocation'); pg.wait_for_load_state('networkidle')
    pager = pg.get_by_role('navigation', name='Pages')
    ok('allocation rules: paged', pager.count() == 1 and f'1–10 of {rules} rules' in pager.inner_text(), pager.inner_text().replace('\n', ' ') if pager.count() else 'no pager')
    ok('allocation rules: default first', pg.locator('li', has_text='Manual approval').count() >= 1)

    pg.goto(B + '/masters/expiry-reasons'); pg.wait_for_load_state('networkidle')
    pager = pg.get_by_role('navigation', name='Pages')
    ok('expiry reasons: pager shows 1–5 of 5', pager.count() == 1 and '1–5 of 5 reasons' in pager.inner_text() and pg.locator('tbody tr').count() == 5)
    pg.goto(B + '/carriers/' + sql("select code from carriers where name='Kaveri Freight'")); pg.wait_for_load_state('networkidle')
    ok('short lists in cards show no pager', pg.get_by_role('navigation', name='Pages').count() == 0)
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
