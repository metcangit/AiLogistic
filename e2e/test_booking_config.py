"""A booking config's defaults (approval, times, max accepts, vehicle details) reach new requests."""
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

    # Admin sets defaults on "Competitive rates"
    a = page('admin@demo.ailogistic.in')
    a.goto(B + '/masters/booking-types'); a.wait_for_load_state('networkidle')
    a.get_by_role('button', name='Edit Competitive rates').click()
    a.get_by_label('Approval', exact=True).select_option('AUTO_FIRST_ACCEPT')
    a.get_by_label('Most vendors who can accept').fill('2')
    a.get_by_label('Request open for (minutes)').fill('45')
    a.get_by_label('Each offer open for (minutes)').fill('12')
    a.get_by_label('Vehicle details after approval').select_option('false')
    ok('due hours hidden when details are not needed', a.get_by_label('Vehicle details due within (hours)').count() == 0)
    a.get_by_role('button', name='Save config').click()
    expect(a.get_by_text('Booking config saved.')).to_be_visible()
    row = a.locator('main tr', has_text='Competitive rates').inner_text()
    ok('table shows the defaults', 'Auto approve first accept' in row and 'up to 2 accepts' in row and 'confirmed at approval' in row, row.replace('\n', ' | '))
    ok('saved in DB', sql("select approval_mode||' '||max_bid_responses||' '||request_expiry_min||' '||bid_expiry_min||' '||vehicle_details_required "
                          "from booking_types where name='Competitive rates'") == 'AUTO_FIRST_ACCEPT 2 45 12 false')

    # Fixed rate hides max accepts and lowest-rate approval
    a.get_by_role('button', name='Edit Fixed-Rate Offer').click()
    ok('fixed rate: no max accepts, no lowest-rate approval',
       a.get_by_label('Most vendors who can accept').count() == 0 and 'AUTO_LOWEST_RATE' not in
       a.get_by_label('Approval', exact=True).locator('option').evaluate_all('o => o.map(x => x.value)'))
    a.get_by_role('button', name='Cancel').click()
    a.screenshot(path=SHOTS + '/booking-config.png', full_page=True)

    # Dispatcher picks the config: the form fills from it
    d = page('dispatcher@demo.ailogistic.in')
    d.goto(B + '/bookings'); d.wait_for_load_state('networkidle')
    d.get_by_role('button', name='New booking request').click()
    dlg = d.get_by_role('dialog')
    dlg.get_by_label('Booking config').select_option(label='Competitive rates')
    got = (dlg.get_by_label('Approval').input_value(), dlg.get_by_label('Request open for (minutes)').input_value(),
           dlg.get_by_label('Each offer open for (minutes)').input_value())
    ok('form filled from the config', got == ('AUTO_FIRST_ACCEPT', '45', '12'), got)
    ok('form explains the config', 'confirmed at approval' in dlg.inner_text() and 'up to 2 can accept' in dlg.inner_text())
    dlg.get_by_label('Booking config').select_option(label='System defaults')
    ok('back to system defaults', dlg.get_by_label('Approval').input_value() == 'MANUAL')
    dlg.get_by_label('Booking config').select_option(label='Competitive rates')
    for label, value in [('Origin branch', 'Delhi Hub'), ('Destination branch', 'Jaipur Depot'), ('Vehicle type', 'Tempo 14 ft'), ('Customer', 'Meridian Foods')]:
        dlg.get_by_label(label).select_option(label=value)
    dlg.get_by_label('Base rate (INR)').fill('18000')
    dlg.get_by_role('button', name=re.compile('Create and send')).click()
    msg = d.get_by_text(re.compile(r'BKR-\d+ created and sent')); expect(msg).to_be_visible()
    code = re.search(r'BKR-\d+', msg.inner_text()).group(0)
    ok('request saved with the config values', sql(f"select approval_mode||' '||expiry_in_min||' '||bid_expiry_in_min||' '||max_bid_responses||' '||vehicle_details_required "
                                                   f"from booking_requests where code='{code}'") == 'AUTO_FIRST_ACCEPT 45 12 2 false', code)
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
