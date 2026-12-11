"""A vendor confirms a booking with a vehicle and driver typed in by hand; the vehicle is added to its fleet."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    def page(who, w=1440):
        pg = br.new_page(viewport={'width': w, 'height': 900}); pg.on('pageerror', lambda e: errs.append(str(e)))
        pg.goto(B + '/login'); pg.get_by_label('Email').fill(who); pg.get_by_label('Password').fill('demo-password-1')
        pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500); return pg
    expect.set_options(timeout=8000)

    # Dispatcher approves BlueAxle on Mumbai -> Pune
    d = page('dispatcher@demo.ailogistic.in')
    code = sql("select code from booking_requests where status_name(status_code)='BR_PENDING_APPROVAL' limit 1")
    d.goto(B + f'/bookings?request={code}'); d.wait_for_load_state('networkidle')
    d.get_by_role('dialog').get_by_role('button', name='Approve').first.click()
    expect(d.get_by_text(re.compile('approved\\.')).first).to_be_visible()

    # BlueAxle types the vehicle and driver in (phone view)
    v = page('blueaxle@demo.ailogistic.in', 390)
    v.goto(B + '/my-bids'); v.wait_for_load_state('networkidle')
    v.get_by_role('tab', name=re.compile('Vehicle info due')).click(); v.locator('main button', has_text=code).click()
    bp = v.get_by_role('dialog')
    ok('both options shown', bp.get_by_label('Select from my fleet').is_checked() and bp.get_by_label('Add a new vehicle').count() == 1
       and bp.get_by_label('Select from my drivers').is_checked() and bp.get_by_label('Enter driver details').count() == 1)
    bp.get_by_text('Add a new vehicle').click()
    bp.get_by_text('Enter driver details').click()
    confirm = bp.get_by_role('button', name='Confirm booking')
    ok('Confirm waits for the typed details', confirm.is_disabled())
    bp.get_by_label('Registration number').fill('mh 12 ab 9988')
    ok('registration shown in capitals', bp.get_by_label('Registration number').input_value() == 'MH 12 AB 9988')
    bp.get_by_label('Driver name').fill('Ravi Kumar'); bp.get_by_label('Driver phone').fill('98765-43210x')
    confirm.click()
    err = bp.get_by_text(re.compile('phone number such as')); expect(err).to_be_visible()
    ok('bad phone explained', True, err.inner_text())
    bp.get_by_label('Driver phone').fill('98765 43210'); confirm.click()
    n = bp.get_by_text('Booking confirmed with'); expect(n).to_be_visible()
    ok('vendor sees the confirmation', 'MH 12 AB 9988' in n.inner_text() and 'Ravi Kumar (98765 43210)' in n.inner_text(), n.inner_text())
    box = bp.bounding_box(); ok('phone: no sideways scroll', v.evaluate('document.documentElement.scrollWidth') <= 390)
    v.screenshot(path=SHOTS + '/manual-vehicle-phone.png')
    ok('saved in booking_vehicle_details', sql(f"select vehicle_source||'|'||vehicle_number||'|'||driver_source||'|'||driver_name||'|'||driver_phone "
                          f"from booking_vehicle_details where booking_request_code='{code}'") == 'MANUAL|MH 12 AB 9988|MANUAL|Ravi Kumar|98765 43210')
    ok('vehicle added to the fleet', sql("select c.name||'|'||t.name||'|'||v.is_active from vehicles v join carriers c on c.code=v.carrier_code "
                          "join vehicle_types t on t.code=v.vehicle_type_code where v.registration_number='MH 12 AB 9988'") == 'BlueAxle Transport|Truck 20 ft|true')

    # Dispatcher sees it in the request's offers
    d.goto(B + f'/bookings?request={code}'); d.wait_for_load_state('networkidle')
    t = d.get_by_role('dialog').inner_text()
    ok('dispatcher sees vehicle and driver', 'MH 12 AB 9988' in t and 'Ravi Kumar' in t and 'Confirmed' in t)
    # Admin sees it with all vehicles
    a = page('admin@demo.ailogistic.in')
    a.goto(B + '/masters/vehicles'); a.wait_for_load_state('networkidle')
    row = a.locator('main tr', has_text='MH 12 AB 9988')
    ok('shown in Masters > Vehicles', row.count() == 1 and 'BlueAxle Transport' in row.inner_text() and 'Active' in row.inner_text(), row.inner_text().replace('\n', ' ') if row.count() else '')
    # Next time the vendor can pick it from the list
    v.goto(B + '/my-bids'); v.wait_for_load_state('networkidle')
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
