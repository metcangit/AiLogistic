"""Booking config form: name, Yes/No settings, custom settings and "most vendors who can accept" (no approval, times or vehicle-details fields)."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    def page(who):
        pg = br.new_page(viewport={'width': 1440, 'height': 900}); pg.on('pageerror', lambda e: errs.append(str(e)))
        pg.goto(B + '/login'); pg.get_by_label('Email').fill(who); pg.get_by_label('Password').fill('demo-password-1')
        pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500); return pg
    expect.set_options(timeout=8000)

    a = page('admin@demo.ailogistic.in')
    a.goto(B + '/masters/booking-types'); a.wait_for_load_state('networkidle')
    a.get_by_role('button', name='Edit Vendor-priced offers').click()
    form = a.locator('form').first
    gone = [l for l in ['Approval', 'Request open for (minutes)', 'Each offer open for (minutes)', 'Vehicle details after approval', 'Vehicle details due within (hours)']
            if form.get_by_label(l, exact=True).count()]
    ok('approval, times and vehicle-details fields removed', not gone, gone)
    ok('built-in Yes/No rows not listed', form.locator('dl').count() == 0, form.locator('dl').all_inner_texts())
    a.get_by_label('Most vendors who can accept').fill('2')
    a.get_by_role('button', name='Save booking type').click()
    expect(a.get_by_text('Booking type saved.')).to_be_visible()
    row = a.locator('main tr', has_text='Vendor-priced offers').inner_text()
    ok('table shows max accepts only', 'up to 2 accepts' in row and 'open 60 min' not in row, row.replace('\n', ' | '))
    ok('saved; old per-config values cleared', sql("select max_bid_responses||' '||coalesce(approval_mode,'-')||' '||coalesce(request_expiry_min::text,'-') "
                                                   "from booking_types where name='Vendor-priced offers'") == '2 - -')
    a.screenshot(path=SHOTS + '/booking-config-form.png', full_page=True)

    d = page('dispatcher@demo.ailogistic.in')
    d.goto(B + '/bookings'); d.wait_for_load_state('networkidle')
    d.get_by_role('button', name='New booking request').click()
    dlg = d.get_by_role('dialog')
    ok('new bookings use the bidding toggle', dlg.get_by_role('switch', name='Support bidding').is_checked()
       and dlg.get_by_label('Booking type').count() == 0)
    rq, of = dlg.get_by_label('Request open for (minutes)'), dlg.get_by_label('Each offer open for (minutes)')
    got = (rq.input_value(), of.input_value(), rq.get_attribute('placeholder'), of.get_attribute('placeholder'))
    ok('times start empty, showing the defaults', got == ('', '', '60', '15'), got)
    ok('no approval choice (the allocation rule decides)', dlg.get_by_label('Approval').count() == 0)
    for label, value in [('Origin branch', 'Delhi Hub'), ('Destination branch', 'Jaipur Depot'), ('Vehicle type', 'Tempo 14 ft'), ]:
        dlg.get_by_label(label).select_option(label=value)
    dlg.get_by_label('Customer').fill('Meridian Foods'); dlg.get_by_label('Base rate (INR)').fill('18000')
    dlg.get_by_role('button', name=re.compile('Create and send')).click()
    msg = d.get_by_text(re.compile(r'BKR-\d+ created and sent')); expect(msg).to_be_visible()
    code = re.search(r'BKR-\d+', msg.inner_text()).group(0)
    ok('request saved without a booking type and with default times', sql(
        f"select (booking_type_code is null)||' '||vehicle_details_required||' '||expiry_in_min||' '||bid_expiry_in_min "
        f"from booking_requests where code='{code}'") == 'true true 60 15', code)
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
