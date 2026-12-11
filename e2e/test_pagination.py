"""Lists show 20 rows a page with Previous/Next; a new search goes back to page 1."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
# 30 extra cities and 25 extra vehicle types so those lists need pages
sql("insert into cities (name, state, country, created_by, updated_by) select 'Paging City '||lpad(i::text,2,'0'), 'Test', 'India', 'e2e', 'e2e' from generate_series(1,30) i")
sql("insert into vehicle_types (name, created_by, updated_by) select 'Paging Type '||lpad(i::text,2,'0'), 'e2e', 'e2e' from generate_series(1,25) i")
cities = int(sql("select count(*) from cities")); vtypes = int(sql("select count(*) from vehicle_types"))
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    pg = br.new_page(viewport={'width': 1440, 'height': 900}); pg.on('pageerror', lambda e: errs.append(str(e)))
    pg.goto(B + '/login'); pg.get_by_label('Email').fill('admin@demo.ailogistic.in'); pg.get_by_label('Password').fill('demo-password-1')
    pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500)
    expect.set_options(timeout=8000)

    pg.goto(B + '/cities'); pg.wait_for_load_state('networkidle')
    pager = pg.get_by_role('navigation', name='Pages')
    ok('cities: 20 rows on page 1', pg.locator('main tbody tr').count() == 20)
    ok('cities: pager says how many', f'1–20 of {cities} cities' in pager.inner_text(), pager.inner_text().replace('\n', ' '))
    ok('cities: Previous is off on page 1', pager.get_by_role('button', name='Previous').is_disabled())
    pager.get_by_role('button', name='Next').click()
    ok('cities: Next shows page 2', f'21–{min(40, cities)} of {cities}' in pager.inner_text() and 'Page 2 of' in pager.inner_text())
    pg.get_by_role('searchbox').fill('Paging City')
    ok('cities: a new search goes back to page 1', '1–20 of 30' in pager.inner_text(), pager.inner_text().replace('\n', ' '))
    pg.get_by_role('searchbox').fill('Paging City 3')
    ok('cities: one page still shows the count, Next off', '1–1 of 1 cities' in pager.inner_text() and pager.get_by_role('button', name='Next').is_disabled()
       and pg.locator('main tbody tr').count() == 1, pager.inner_text().replace('\n', ' '))

    pg.goto(B + '/masters/vehicle-types'); pg.wait_for_load_state('networkidle')
    pager = pg.get_by_role('navigation', name='Pages')
    ok('vehicle types: paged', pg.locator('main tbody tr').count() == 20 and f'of {vtypes} vehicle types' in pager.inner_text())
    pager.get_by_role('button', name='Next').click()
    ok('vehicle types: last page has the rest', pg.locator('main tbody tr').count() == vtypes - 20 and pager.get_by_role('button', name='Next').is_disabled())
    pg.screenshot(path=SHOTS + '/pagination.png', full_page=True)

    # Every full-page table shows its pager, even when everything fits on one page
    for path in ['/branches', '/carriers', '/masters/vehicles', '/masters/booking-types', '/bid-priorities', '/vehicle-capacity',
                 '/masters/expiry-reasons', '/users', '/bookings']:
        pg.goto(B + path); pg.wait_for_load_state('networkidle')
        pager = pg.get_by_role('navigation', name='Pages')
        ok(f'{path}: pager shown, one page', pager.count() == 1 and 'Page 1 of 1' in pager.inner_text()
           and pager.get_by_role('button', name='Next').is_disabled(), pager.inner_text().replace('\n', ' ') if pager.count() else 'no pager')
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
