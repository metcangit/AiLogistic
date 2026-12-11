"""Rebroadcast from the request panel: sends offers to carriers that became eligible after the request went out."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
pend = sql("select r.code from booking_requests r join branches o on o.code=r.origin_branch_code where status_name(r.status_code)='BR_PENDING_BID' and o.name='Delhi Hub' limit 1")
bids = lambda: int(sql(f"select count(*) from booking_bids where booking_request_code='{pend}'"))
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    def page(who):
        pg = br.new_page(viewport={'width': 1440, 'height': 900}); pg.on('pageerror', lambda e: errs.append(str(e)))
        pg.goto(B + '/login'); pg.get_by_label('Email').fill(who); pg.get_by_label('Password').fill('demo-password-1')
        pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500); return pg
    expect.set_options(timeout=8000)
    d = page('dispatcher@demo.ailogistic.in')
    d.goto(B + f'/bookings?request={pend}'); d.wait_for_load_state('networkidle')
    dlg = d.get_by_role('dialog')
    btn = dlg.get_by_role('button', name='Rebroadcast')
    ok('open request has Rebroadcast on its panel', btn.count() == 1)
    n0 = bids()
    btn.click()
    note = dlg.get_by_text(re.compile('No new carriers to ask')); expect(note).to_be_visible()
    ok('nothing new: says so and sends nothing', bids() == n0, note.inner_text())

    # Northline moves up to priority 1 on this lane after the request went out
    sql("update bid_priorities p set priority = 1 from carriers c, branches o, branches t, vehicle_types v "
        "where c.code = p.carrier_code and c.name = 'Northline Carriers' and o.code = p.origin_branch_code and o.name = 'Delhi Hub' "
        "and t.code = p.destination_branch_code and t.name = 'Jaipur Depot' and v.code = p.vehicle_type_code and v.name = 'Tempo 14 ft'")
    btn.click()
    note = dlg.get_by_text(re.compile(r'Offers sent to 1 new carrier')); expect(note).to_be_visible()
    ok('new eligible carrier gets the offer', bids() == n0 + 1, note.inner_text())
    expect(dlg.get_by_text('Northline Carriers').first).to_be_visible()
    ok('panel lists the new offer', True)
    d.screenshot(path=SHOTS + '/rebroadcast.png')

    # Not shown on a confirmed request, nor to a vendor
    done = sql("select code from booking_requests where status_name(status_code)='BR_CONFIRMED' limit 1")
    d.goto(B + f'/bookings?request={done}'); d.wait_for_load_state('networkidle')
    ok('no Rebroadcast once confirmed', d.get_by_role('dialog').get_by_role('button', name='Rebroadcast').count() == 0)
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
