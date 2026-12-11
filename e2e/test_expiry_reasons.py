"""Bid expiry reasons: a request or offer that closes without a booking shows why, and admins can reword or switch off a reason."""
from common import BASE, SHOTS, finish, sql
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    def page(who, w=1440):
        pg = br.new_page(viewport={'width': w, 'height': 1000}); pg.on('pageerror', lambda e: errs.append(str(e)))
        pg.goto(B + '/login'); pg.get_by_label('Email').fill(who); pg.get_by_label('Password').fill('demo-password-1')
        pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500); return pg
    expect.set_options(timeout=8000)

    d = page('dispatcher@demo.ailogistic.in')
    def new_request(customer):
        d.goto(B + '/bookings'); d.wait_for_load_state('networkidle')
        d.get_by_role('button', name='New booking request').click(); dlg = d.get_by_role('dialog')
        for label, value in [('Origin branch', 'Delhi Hub'), ('Destination branch', 'Jaipur Depot'), ('Vehicle type', 'Tempo 14 ft')]:
            dlg.get_by_label(label).select_option(label=value)
        dlg.get_by_label('Customer').fill(customer); dlg.get_by_label('Base rate (INR)').fill('15000')
        dlg.get_by_role('button', name=re.compile('Create and send')).click()
        msg = d.get_by_text(re.compile(r'BKR-\d+ created and sent')); expect(msg).to_be_visible()
        return re.search(r'BKR-\d+', msg.inner_text()).group(0)
    def cancel(code):
        d.goto(B + f'/bookings?request={code}'); d.wait_for_load_state('networkidle')
        panel = d.get_by_role('dialog')
        panel.get_by_role('button', name='Cancel request').click(); panel.get_by_role('button', name='Confirm cancel').click()
        expect(panel.get_by_text(f'{code} cancelled.')).to_be_visible()
        d.reload(); d.wait_for_load_state('networkidle')
        return d.get_by_role('dialog').inner_text()

    # Cancelled by the dispatcher.
    c1 = new_request('Reason Test One')
    panel = cancel(c1)
    ok('request panel says why it closed', 'Closed because' in panel and 'Request cancelled' in panel)
    ok('reason saved on request and offers', sql(f"select expiry_reason_code from booking_requests where code='{c1}'") == 'REQUEST_CANCELLED'
       and sql(f"select count(*) from booking_bids where booking_request_code='{c1}' and expiry_reason_code is distinct from 'REQUEST_CANCELLED'") == '0')
    ok('history names the reason', sql(f"select count(*) from booking_histories where booking_request_code='{c1}' and description like '%Reason: Request cancelled.%'") != '0')
    d.screenshot(path=SHOTS + '/expiry-reason-panel.png')

    # Deadline passes: run the expiry job from Booking operations.
    c2 = new_request('Reason Test Two')
    sql(f"update booking_requests set expiry_datetime = now() - interval '1 minute' where code='{c2}'")
    d.goto(B + '/settings/booking-operations'); d.wait_for_load_state('networkidle')
    d.get_by_role('button', name='Run expiry job now').click(); expect(d.get_by_text(re.compile(r'Updated \d+ booking request'))).to_be_visible()
    d.goto(B + f'/bookings?request={c2}'); d.wait_for_load_state('networkidle')
    panel = d.get_by_role('dialog').inner_text()
    ok('expired request shows Deadline passed', 'Deadline passed' in panel, sql(f"select coalesce(expiry_reason_code,'-') from booking_requests where code='{c2}'"))
    ok('offer table shows the reason under the status', d.get_by_role('dialog').locator('td', has_text='Deadline passed').count() >= 1)

    # The vendor sees why its offer closed.
    email = sql(f"""select u.email from booking_bids b join users u on u.carrier_code = b.vendor_code
                     where b.booking_request_code='{c1}' and u.role = 'vendor' and u.is_active order by u.email limit 1""")
    if email:
        v = page(email)
        v.goto(B + '/my-bids'); v.wait_for_load_state('networkidle')
        v.goto(B + '/my-bids?tab=CLOSED'); v.wait_for_load_state('networkidle')
        ok('vendor list shows the reason', v.get_by_text('Request cancelled').count() >= 1, email)
        v.screenshot(path=SHOTS + '/expiry-reason-vendor.png'); v.close()
    else:
        ok('vendor account for the offer found', False)

    # Admin rewords a reason, then switches it off.
    a = page('admin@demo.ailogistic.in')
    a.goto(B + '/masters/expiry-reasons'); a.wait_for_load_state('networkidle')
    rows = a.locator('tbody tr')
    ok('five reasons listed', rows.count() == 5, str(rows.count()))
    ok('Masters tab is there', a.get_by_role('link', name='Expiry reasons').count() >= 1)
    a.screenshot(path=SHOTS + '/expiry-reasons-list.png')
    a.get_by_role('button', name='Edit Request cancelled').click(); dlg = a.get_by_role('dialog')
    dlg.get_by_label('Name').fill('Called off by dispatcher'); dlg.get_by_role('button', name='Save reason').click()
    expect(a.get_by_text('Expiry reason saved.')).to_be_visible()
    c3 = new_request('Reason Test Three')
    ok('new name is used', 'Called off by dispatcher' in cancel(c3))

    a.get_by_role('button', name='Edit Called off by dispatcher').click(); dlg = a.get_by_role('dialog')
    dlg.get_by_label('Record this reason').uncheck(); dlg.get_by_role('button', name='Save reason').click()
    expect(a.get_by_text('Inactive')).to_be_visible()
    c4 = new_request('Reason Test Four')
    panel = cancel(c4)
    ok('switched-off reason is not recorded', 'Closed because' not in panel and sql(f"select coalesce(expiry_reason_code,'-') from booking_requests where code='{c4}'") == '-')
    d.goto(B + f'/bookings?request={c3}'); d.wait_for_load_state('networkidle')
    ok('earlier requests keep their reason', 'Called off by dispatcher' in d.get_by_role('dialog').inner_text())

    # Dispatcher can view but not edit.
    d.goto(B + '/masters/expiry-reasons'); d.wait_for_load_state('networkidle')
    ok('dispatcher sees the list without Edit', d.locator('tbody tr').count() == 5 and d.get_by_role('button', name=re.compile('^Edit')).count() == 0)
    ok('no page errors', not errs, '; '.join(errs[:3]))
    br.close()
finish(all(res))
