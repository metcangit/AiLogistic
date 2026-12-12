"""New request: customer typed in, special instructions for carriers, and the Support bidding switch."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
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
    def new_request(customer, instructions=''):
        d.goto(B + '/bookings'); d.wait_for_load_state('networkidle')
        d.get_by_role('button', name='New booking request').click(); dlg = d.get_by_role('dialog')
        for label, value in [('Origin branch', 'Delhi Hub'), ('Destination branch', 'Jaipur Depot'), ('Vehicle type', 'Tempo 14 ft')]:
            dlg.get_by_label(label).select_option(label=value)
        dlg.get_by_label('Customer').fill(customer)
        hint = dlg.locator('#nr-customer').locator('xpath=..').inner_text()
        if instructions:
            dlg.get_by_label('Special instructions (optional)').fill(instructions)
        dlg.get_by_label('Base rate (INR)').fill('15000')
        return dlg, hint
    dlg, hint = new_request('')
    ok('the form offers Support bidding with the system config selected', dlg.get_by_role('switch', name='Support bidding').is_checked()
       and dlg.get_by_label('Booking config').input_value() == '')
    dlg.get_by_role('button', name=re.compile('Create and send')).click()
    ok('customer is required', dlg.get_by_text('Enter the customer').count() == 1)

    dlg, hint = new_request('Shree Ganesh Traders', 'Call Mr. Rao 30 minutes before pickup.\nFragile goods.')
    ok('unknown name is kept as typed', 'saved as typed' in hint, hint.split('\n')[-1])
    d.screenshot(path=SHOTS + '/request-extras-form.png')
    dlg.get_by_role('button', name=re.compile('Create and send')).click()
    msg = d.get_by_text(re.compile(r'BKR-\d+ created and sent')); expect(msg).to_be_visible()
    code = re.search(r'BKR-\d+', msg.inner_text()).group(0)
    ok('saved', sql(f"select coalesce(customer_code,'-')||'|'||customer_name||'|'||special_instructions from booking_requests where code='{code}'")
       == '-|Shree Ganesh Traders|Call Mr. Rao 30 minutes before pickup.\nFragile goods.')
    d.goto(B + f'/bookings?request={code}'); d.wait_for_load_state('networkidle')
    panel = d.get_by_role('dialog').inner_text()
    ok('dispatcher sees customer and instructions', 'Shree Ganesh Traders' in panel and 'Special instructions' in panel and 'Fragile goods.' in panel)

    dlg, hint = new_request('meridian foods')
    ok('a customer account is recognised', hint.endswith('Customer account.'), hint.split('\n')[-1])
    dlg.get_by_role('button', name=re.compile('Create and send')).click()
    msg = d.get_by_text(re.compile(r'BKR-\d+ created and sent')); expect(msg).to_be_visible()
    code2 = re.search(r'BKR-\d+', msg.inner_text()).group(0)
    ok('account saved by code', sql(f"select (customer_code is not null)::text||'|'||coalesce(customer_name,'-') from booking_requests where code='{code2}'") == 'true|-')

    # Origin and destination may be the same branch
    d.goto(B + '/bookings'); d.wait_for_load_state('networkidle')
    d.get_by_role('button', name='New booking request').click(); dlg = d.get_by_role('dialog')
    for label, value in [('Origin branch', 'Delhi Hub'), ('Destination branch', 'Delhi Hub'), ('Vehicle type', 'Tempo 14 ft')]:
        dlg.get_by_label(label).select_option(label=value)
    dlg.get_by_label('Customer').fill('City Retail'); dlg.get_by_label('Base rate (INR)').fill('4000')
    dlg.get_by_role('button', name=re.compile('Create and send')).click()
    msg = d.get_by_text(re.compile(r'BKR-\d+ created and sent')); expect(msg).to_be_visible()
    same = re.search(r'BKR-\d+', msg.inner_text()).group(0)
    ok('same origin and destination allowed', sql(f"select (origin_branch_code = destination_branch_code)::text from booking_requests where code='{same}'") == 'true')

    # The carrier sees the instructions but not the customer
    bid = sql(f"select b.code from booking_bids b join carriers c on c.code=b.vendor_code where b.booking_request_code='{code}' and c.name='Sagar Roadlines'")
    v = page('sagar@demo.ailogistic.in', 390)
    v.goto(B + f'/my-bids?bid={bid}'); v.wait_for_load_state('networkidle')
    t = v.get_by_role('dialog').inner_text()
    ok('carrier sees the instructions', 'Special instructions from the dispatcher' in t and 'Call Mr. Rao' in t)
    ok('carrier does not see the customer', 'Shree Ganesh' not in t)
    v.screenshot(path=SHOTS + '/request-extras-vendor.png')

    a = page('admin@demo.ailogistic.in')
    a.goto(B + '/masters/booking-types'); a.wait_for_load_state('networkidle')
    ok('masters says Booking types', a.get_by_role('heading', name='Booking types').count() == 1 and a.get_by_role('link', name='Booking types').count() == 1
       and a.get_by_role('button', name='Add booking type').count() == 1)
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
