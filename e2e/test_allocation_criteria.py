"""Allocation criteria: add from suggestions, reorder, remove; nearest-first and free-vehicle rules change who gets the offer."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    def page(who):
        pg = br.new_page(viewport={'width': 1440, 'height': 1000}); pg.on('pageerror', lambda e: errs.append(str(e)))
        pg.goto(B + '/login'); pg.get_by_label('Email').fill(who); pg.get_by_label('Password').fill('demo-password-1')
        pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500); return pg
    expect.set_options(timeout=8000)

    a = page('admin@demo.ailogistic.in')
    a.goto(B + '/settings/bid-allocation'); a.wait_for_load_state('networkidle')
    a.get_by_role('button', name='Add criteria').click()
    dlg = a.get_by_role('dialog', name='Add allocation criteria')
    titles = dlg.locator('h3').all_inner_texts()
    ok('four suggestions, each explained with an example', titles == ['Free vehicle on the pickup day', 'Nearest carrier first', 'Take turns', 'Reliable carriers first']
       and dlg.get_by_text('Example:').count() == 4, titles)
    a.screenshot(path=SHOTS + '/criteria-suggestions.png')
    dlg.get_by_role('button', name='Add Nearest carrier first').click()
    expect(a.get_by_text('Nearest carrier first added and switched on.')).to_be_visible()
    ok('added at the bottom, switched on, removable', a.get_by_role('checkbox', name='Use Nearest carrier first').is_checked()
       and a.get_by_role('button', name='Remove Nearest carrier first').count() == 1
       and a.get_by_role('button', name='Remove Lane match').count() == 0)
    ok('one-at-a-time explained', a.get_by_text('asked one at a time, best first').count() == 1)
    a.get_by_role('button', name='Move Nearest carrier first up').click(); a.wait_for_timeout(800)
    order = sql("select string_agg(criteria_type, ',' order by sequence) from bid_allocation_criteria")
    ok('reorder saved', order == 'LANE_MATCH,NEAREST_FIRST,PRIORITY_ORDER', order)

    # Dispatcher: Mumbai -> Pune, Truck 20 ft has Northline (Delhi) and BlueAxle (Bengaluru) at priority 1
    d = page('dispatcher@demo.ailogistic.in')
    def new_request(origin, dest, vtype):
        d.goto(B + '/bookings'); d.wait_for_load_state('networkidle')
        d.get_by_role('button', name='New booking request').click(); dlg = d.get_by_role('dialog')
        for label, value in [('Origin branch', origin), ('Destination branch', dest), ('Vehicle type', vtype), ]:
            dlg.get_by_label(label).select_option(label=value)
        dlg.get_by_label('Customer').fill('Meridian Foods'); dlg.get_by_label('Base rate (INR)').fill('40000')
        dlg.get_by_role('button', name=re.compile('Create and send')).click()
        return dlg
    new_request('Mumbai Hub', 'Pune Hub', 'Truck 20 ft')
    msg = d.get_by_text(re.compile(r'BKR-\d+ created and sent to 1 vendor\.')); expect(msg).to_be_visible()
    code = re.search(r'BKR-\d+', msg.inner_text()).group(0)
    sent = sql(f"select string_agg(c.name, ',') from booking_bids b join carriers c on c.code=b.vendor_code where b.booking_request_code='{code}'")
    ok('only the nearest carrier gets the offer first', sent == 'BlueAxle Transport', sent)
    d.goto(B + f'/bookings?request={code}'); d.wait_for_load_state('networkidle')
    line = d.get_by_role('dialog').get_by_text(re.compile(r'Offer sent to BlueAxle Transport \(priority 1 · nearest, \d+ km away\)'))
    ok('history says why', line.count() == 1)
    d.screenshot(path=SHOTS + '/criteria-history.png')

    # Free vehicle on the pickup day: nobody entered capacity for Mumbai -> Pune trucks tomorrow
    a.get_by_role('button', name='Add criteria').click()
    a.get_by_role('dialog').get_by_role('button', name='Add Free vehicle on the pickup day').click()
    expect(a.get_by_text('Free vehicle on the pickup day added and switched on.')).to_be_visible()
    dlg = new_request('Mumbai Hub', 'Pune Hub', 'Truck 20 ft')
    err = dlg.get_by_text(re.compile('No carrier on this lane has a free vehicle that day'))
    expect(err).to_be_visible()
    ok('no free vehicle: the dispatcher is told why', True, err.inner_text()[:120])

    # Remove both again
    for name in ['Free vehicle on the pickup day', 'Nearest carrier first']:
        a.get_by_role('button', name=f'Remove {name}').click()
        a.get_by_role('dialog').get_by_role('button', name='Remove', exact=True).click()
        expect(a.get_by_text(f'{name} removed.')).to_be_visible()
    ok('removed', sql("select count(*) from bid_allocation_criteria") == '2')
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
