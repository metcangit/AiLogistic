"""The 16 Dec demo script, parts 1 to 6, step by step."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
"""Rehearse the 16 Dec demo flow on fresh demo data; print each step's on-screen result."""
import re, time
from playwright.sync_api import sync_playwright, expect

B = BASE
PW = 'demo-password-1'
out = []
def step(n, text):
    out.append((n, text)); print(f'STEP {n}: {text}', flush=True)

with sync_playwright() as p:
    br = p.chromium.launch()
    main = br.new_context(viewport={'width': 1440, 'height': 900})   # normal window: admin, then dispatcher
    inc = br.new_context(viewport={'width': 1440, 'height': 900})    # incognito window: vendors
    m, v = main.new_page(), inc.new_page()
    errs = []
    for pg in (m, v):
        pg.on('pageerror', lambda e: errs.append(str(e)))
        pg.on('console', lambda x: x.type == 'error' and 'Failed to load resource' not in x.text and errs.append(x.text))
    expect.set_options(timeout=10000)

    def sign_in(pg, email, landing):
        pg.goto(B + '/login'); pg.get_by_label('Email').fill(email); pg.get_by_label('Password').fill(PW)
        pg.get_by_role('button', name='Sign in').click(); pg.wait_for_url(re.compile(landing)); pg.wait_for_load_state('networkidle')
    def sign_out(pg):
        if pg.get_by_role('button', name='Close panel').count():
            pg.get_by_role('button', name='Close panel').click()
        pg.get_by_role('button', name='Sign out').click(); pg.wait_for_url(re.compile('/login'))

    # 1. Admin: bid priorities
    sign_in(m, 'admin@demo.ailogistic.in', '/bookings')
    m.get_by_role('link', name='Masters').click(); m.get_by_role('link', name='Carrier priorities').click(); m.wait_for_load_state('networkidle')
    lanes = m.get_by_role('heading', level=2).all_inner_texts()
    step(1, 'Bid priorities lanes: ' + ' | '.join(lanes[:3]))
    sign_out(m)

    # 2. Dispatcher: list, open Mumbai -> Pune, history, approve
    sign_in(m, 'dispatcher@demo.ailogistic.in', '/bookings')
    tabs = ' | '.join(t.replace('\n', ' ') for t in m.get_by_role('tab').all_inner_texts())
    step(2, 'Bookings tabs: ' + tabs)
    row = m.locator('main li', has_text='Mumbai Hub → Pune Hub').first
    row.get_by_role('button', name=re.compile('Show offers of')).click(); expect(row.locator('tbody tr').first).to_be_visible()
    step(3, 'Mumbai→Pune bids: ' + ' / '.join(r.split('\n')[1] + ' ' + re.search(r'₹[\d,]+', r).group(0) for r in row.locator('tbody tr').all_inner_texts() if '₹' in r))
    row.get_by_role('button', name=re.compile('History of')).first.click()
    step(4, 'History (rank 1): ' + ' / '.join(row.locator('ol li > div.text-sm').all_inner_texts()))
    row.get_by_role('button', name='Approve').first.click()
    note = m.get_by_text(re.compile('approved\\.')).first; expect(note).to_be_visible()
    step(5, 'Approve message: ' + note.inner_text())

    # 3. New request on the Sagar-first lane
    m.goto(B + '/bookings'); m.wait_for_load_state('networkidle')
    m.get_by_role('button', name='New booking request').click()
    d = m.get_by_role('dialog')
    for label, value in [('Origin branch', 'Delhi Hub'), ('Destination branch', 'Jaipur Depot'), ('Vehicle type', 'Tempo 14 ft'), ]:
        d.get_by_label(label).select_option(label=value)
    d.get_by_label('Customer').fill('Meridian Foods'); d.get_by_label('Base rate (INR)').fill('18000')
    d.get_by_role('button', name=re.compile('Create and send')).click()
    msg = m.get_by_text(re.compile(r'BKR-\d+ created and sent')); expect(msg).to_be_visible()
    code = re.search(r'BKR-\d+', msg.inner_text()).group(0)
    step(6, 'Create message: ' + msg.inner_text())

    # 4. Sagar declines
    sign_in(v, 'sagar@demo.ailogistic.in', '/my-bids')
    v.locator('main button', has_text=code).click(); bp = v.get_by_role('dialog')
    bp.get_by_role('button', name='Decline', exact=True).click()
    bp.get_by_label('Reason (optional)').fill('No Tempo free on that date')
    bp.get_by_role('button', name='Decline this request').click()
    n = bp.get_by_text('Offer declined.'); expect(n).to_be_visible()
    step(7, 'Sagar sees: ' + n.inner_text())
    sign_out(v)

    # 5. Dispatcher sees priority 2
    m.goto(f'{B}/bookings?request={code}'); m.wait_for_load_state('networkidle')
    panel = m.get_by_role('dialog')
    expect(panel.get_by_text('Priority 2').first).to_be_visible()
    hist = panel.locator('ol li').all_inner_texts()
    step(8, 'Panel history: ' + ' / '.join(h.split('\n')[0] + (' ' + h.split('\n')[1] if h.split('\n')[1].startswith('“') else '') for h in hist[:4]))
    bids = ' / '.join(r.split('\n')[1] + ' ' + r.split('\n')[4 if len(r.split('\n')) > 4 else -1] for r in panel.locator('tbody tr').all_inner_texts())
    step(9, 'Panel bids: ' + ' | '.join(t.replace('\t', ' ').replace('\n', ' ') for t in panel.locator('tbody tr').all_inner_texts()))
    panel.get_by_role('button', name='Close panel').click()

    # 6. Northline accepts, lowers rate
    sign_in(v, 'northline@demo.ailogistic.in', '/my-bids')
    v.locator('main button', has_text=code).click(); bp = v.get_by_role('dialog')
    bp.get_by_label('Your rate (INR)').fill('17500'); bp.get_by_role('button', name='Accept', exact=True).click()
    n = bp.get_by_text(re.compile('Booking accepted')); expect(n).to_be_visible(); step(10, 'Northline accept: ' + n.inner_text())
    bp.get_by_label('New rate (INR)').fill('16900'); bp.get_by_role('button', name='Update rate').click()
    expect(bp.get_by_text('Rate updated.')).to_be_visible(); step(11, 'Rate updated to 16900')

    # 7. Dispatcher approves Northline
    m.goto(B + '/bookings'); m.wait_for_load_state('networkidle')
    row = m.locator('main li', has_text=code).first
    row.get_by_role('button', name=re.compile('Show offers of')).click(); expect(row.locator('tbody tr').first).to_be_visible()
    row.get_by_role('button', name='Approve').first.click()
    n = m.get_by_text(re.compile('Northline Carriers approved')); expect(n).to_be_visible(); step(12, 'Approve: ' + n.inner_text())

    # 8. Northline confirms vehicle and driver
    v.goto(B + '/my-bids'); v.wait_for_load_state('networkidle')
    v.get_by_role('tab', name=re.compile('Vehicle info due')).click(); v.locator('main button', has_text=code).click()
    bp = v.get_by_role('dialog')
    expect(bp.get_by_label('Fleet vehicle').locator('option')).to_have_count(2)
    bp.get_by_label('Fleet vehicle').select_option(index=1); bp.get_by_label('Fleet driver').select_option(label='Ramesh Yadav')
    vehicle = bp.get_by_label('Fleet vehicle').locator('option').nth(1).inner_text()
    bp.get_by_role('button', name='Confirm booking').click()
    n = bp.get_by_text('Booking confirmed with'); expect(n).to_be_visible(); step(13, f'Confirm ({vehicle}): ' + n.inner_text())
    assert sql(f"select vehicle_source||' '||driver_source from booking_vehicle_details where booking_request_code='{code}'") == 'FLEET FLEET', 'fleet confirmation not recorded in booking_vehicle_details'
    sign_out(v)

    # 9. Expiry warning (dispatcher), then cancel the dialog
    m.goto(B + '/bookings'); m.wait_for_load_state('networkidle')
    m.get_by_role('button', name='New booking request').click(); d = m.get_by_role('dialog')
    for label, value in [('Origin branch', 'Mumbai Hub'), ('Destination branch', 'Pune Hub'), ('Vehicle type', 'Truck 20 ft')]:
        d.get_by_label(label).select_option(label=value)
    d.get_by_label('Request open for (minutes)').fill('30'); d.get_by_label('Each offer open for (minutes)').fill('15')
    w = d.get_by_text(re.compile('priority groups')); expect(w).to_be_visible(); step(14, 'Expiry warning: ' + w.inner_text())
    d.get_by_role('button', name='Cancel').click()
    sign_out(m)

    # 10. Admin: carrier edit (cancel), switch a vehicle off, priority flag, switch back on
    sign_in(m, 'admin@demo.ailogistic.in', '/bookings')
    m.get_by_role('link', name='Masters').click(); m.get_by_role('link', name='Carriers', exact=True).click()
    m.get_by_role('link', name='Northline Carriers', exact=True).first.click(); m.wait_for_load_state('networkidle')
    m.get_by_role('button', name='Edit carrier').click(); step(15, 'Edit carrier form opened'); m.get_by_role('button', name='Cancel').click()
    m.get_by_role('button', name='Switch off HR 55 AC 7712').click()
    n = m.get_by_text('switched off.'); expect(n).to_be_visible(); step(16, 'Switch off: ' + n.inner_text())
    m.get_by_role('link', name='Carrier priorities').click(); m.wait_for_load_state('networkidle')
    f = m.get_by_text(re.compile('Gets no offer')).first; expect(f).to_be_visible(); step(17, 'Priority flag: ' + f.inner_text())
    m.go_back(); m.wait_for_load_state('networkidle')
    m.get_by_role('button', name='Switch on HR 55 AC 7712').click(); expect(m.get_by_text('switched on.')).to_be_visible(); step(18, 'Switched back on')

    print('ERRORS', errs[:3])
    br.close()
finish(not errs)
