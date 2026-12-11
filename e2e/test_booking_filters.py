"""Bookings board filters: branch, vehicle type, booking type, customer, pickup dates; clear; count badge."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    pg = br.new_page(viewport={'width': 1440, 'height': 1000}); pg.on('pageerror', lambda e: errs.append(str(e)))
    pg.goto(B + '/login'); pg.get_by_label('Email').fill('admin@demo.ailogistic.in'); pg.get_by_label('Password').fill('demo-password-1')
    pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500)
    expect.set_options(timeout=8000)
    pg.goto(B + '/bookings'); pg.wait_for_load_state('networkidle')
    rows = lambda: pg.locator('main li', has_text='→').count()
    total = rows()
    pg.get_by_role('button', name='Filters').click()
    box = pg.get_by_role('group', name='Filters')
    ok('filters open', box.is_visible())
    def settle(): pg.wait_for_timeout(900)

    box.get_by_label('Origin branch').select_option(label='Mumbai Hub'); settle()
    texts = pg.locator('main li', has_text='→').all_inner_texts()
    ok('origin branch', texts and all(t.startswith('Mumbai Hub') for t in texts), len(texts))
    ok('badge counts filters', pg.get_by_role('button', name=re.compile('Filters')).inner_text().strip().endswith('1'))
    ok('in the address', 'origin=BRN-' in pg.url)
    box.get_by_label('Vehicle type').select_option(label='Tempo 14 ft'); settle()
    ok('no match message', pg.get_by_text('No request matches these filters.').count() == 1 and rows() == 0)
    box.get_by_role('button', name='Clear filters').click(); settle()
    ok('clear brings everything back', rows() == total, f'{rows()} of {total}')

    box.get_by_label('Customer').fill('meridian'); settle()
    want = int(sql("select count(*) from booking_requests r left join users u on u.code = r.customer_code where u.full_name = 'Meridian Foods'"))
    ok('customer', rows() == want and want > 0, f'{rows()} vs {want}')
    box.get_by_label('Customer').fill(''); settle()

    tomorrow = sql("select to_char((now() at time zone 'Asia/Kolkata')::date + 1, 'YYYY-MM-DD')")
    box.get_by_label('Pickup from').fill(tomorrow); box.get_by_label('Pickup to').fill(tomorrow); settle()
    want = int(sql(f"select count(*) from booking_requests where (appointment_time at time zone 'Asia/Kolkata')::date = '{tomorrow}'"))
    ok('pickup day', rows() == want, f'{rows()} vs {want}')
    box.get_by_role('button', name='Clear filters').click(); settle()

    box.get_by_label('Booking type').select_option(label='System defaults'); settle()
    want = int(sql("select count(*) from booking_requests where booking_type_code is null"))
    ok('booking type: system defaults', rows() == min(want, 20), f'{rows()} vs {want}')
    pg.screenshot(path=SHOTS + '/booking-filters.png')

    # Phone: the filters stack and nothing scrolls sideways
    pg.set_viewport_size({'width': 390, 'height': 844}); pg.wait_for_timeout(300)
    ok('phone: no sideways scroll', pg.evaluate('document.documentElement.scrollWidth') <= 390)
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
