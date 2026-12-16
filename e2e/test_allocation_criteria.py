"""Allocation criteria: switches persist, existing ordering rules can still be managed; nearest-first and free-vehicle rules change who gets the offer."""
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
    def switch(name):
        return a.get_by_role('switch', name=name, exact=True)
    def toggle(name, enabled):
        control = switch(name)
        control.click()
        if enabled:
            expect(control).to_be_checked()
        else:
            expect(control).not_to_be_checked()
        expect(control).to_be_enabled()

    expect(switch('Carrier priority')).to_be_checked()
    expect(switch('Vehicle capacity')).not_to_be_checked()
    expect(switch('Lane match')).to_have_count(0)
    expect(switch('Priority order')).to_have_count(0)
    ok('add criteria is hidden', a.get_by_role('button', name='Add criteria').count() == 0)
    for enabled in [False, True]:
        toggle('Carrier priority', enabled)
        a.reload(); a.wait_for_load_state('networkidle')
        ok('combined switch persists', switch('Carrier priority').is_checked() == enabled)
        flags = sql("select string_agg(is_active::text, ',') from bid_allocation_criteria where criteria_type in ('PRIORITY_ORDER','LANE_MATCH')")
        ok('route matching and priority change together', flags == ('true,true' if enabled else 'false,false'), flags)
    # Existing ordering rules should still work while adding new ones is hidden.
    sql("INSERT INTO bid_allocation_criteria (criteria_type, name, sequence, is_active, created_by, updated_by) VALUES ('NEAREST_FIRST','Nearest carrier first',3,true,'system','system')")
    a.reload(); a.wait_for_load_state('networkidle')
    expect(switch('Nearest carrier first')).to_be_checked()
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

    toggle('Vehicle capacity', True)
    a.reload(); a.wait_for_load_state('networkidle')
    expect(switch('Vehicle capacity')).to_be_checked()
    dlg = new_request('Mumbai Hub', 'Pune Hub', 'Truck 20 ft')
    err = dlg.get_by_text(re.compile('No carrier on this lane has a free vehicle that day'))
    expect(err).to_be_visible()
    ok('no free vehicle: the dispatcher is told why', True, err.inner_text()[:120])

    toggle('Vehicle capacity', False)
    a.get_by_role('button', name='Remove Nearest carrier first').click()
    a.get_by_role('dialog').get_by_role('button', name='Remove', exact=True).click()
    expect(a.get_by_text('Nearest carrier first removed.')).to_be_visible()
    ok('capacity stays available when disabled', sql("select is_active from bid_allocation_criteria where criteria_type='CAPACITY_ON_DATE'") == 'f')
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
