"""Editing a booking request before anyone accepts, and "Copy as new request"."""
from common import BASE, SHOTS, TMP, finish  # noqa: F401
import re, subprocess
from playwright.sync_api import sync_playwright, expect
B = BASE
res=[]
def ok(n,c,d=''): res.append(c); print(('PASS ' if c else 'FAIL ')+n+(f' — {d}' if d else ''))
from common import sql
with sync_playwright() as p:
    br=p.chromium.launch(); errs=[]
    def page(who,w=1440):
        pg=br.new_page(viewport={'width':w,'height':900}); pg.on('pageerror',lambda e: errs.append(str(e)))
        pg.goto(B+'/login'); pg.get_by_label('Email').fill(who); pg.get_by_label('Password').fill('demo-password-1'); pg.get_by_role('button',name='Sign in').click(); pg.wait_for_timeout(1500); return pg
    expect.set_options(timeout=8000)
    pend=sql("select r.code from booking_requests r join branches o on o.code=r.origin_branch_code where status_name(r.status_code)='BR_PENDING_BID' and r.expiry_datetime>now() and o.name='Delhi Hub' order by r.code limit 1")
    appr=sql("select code from booking_requests where status_name(status_code)='BR_PENDING_APPROVAL' limit 1")
    d=page('dispatcher@demo.ailogistic.in')
    d.goto(B+f'/bookings?request={pend}'); d.wait_for_load_state('networkidle')
    dlg=d.get_by_role('dialog')
    ok('pending request shows Edit and Copy', dlg.get_by_role('button',name='Edit request').count()==1 and dlg.get_by_role('button',name='Copy as new request').count()==1, pend)
    dlg.get_by_role('button',name='Edit request').click()
    old_rate=dlg.get_by_label('Base rate (INR)').input_value()
    dlg.get_by_label('Base rate (INR)').fill('16500')
    expect(dlg.get_by_label('Approval', exact=True)).to_have_count(0)
    original_mode = sql(f"select approval_mode from booking_requests where code='{pend}'")
    dlg.get_by_role('button',name='Save changes').click()
    expect(dlg.get_by_text('Request updated. Carriers already asked see the new terms.')).to_be_visible()
    expect(dlg.get_by_text(re.compile('Request edited: base rate'))).to_be_visible()  # the panel refetches after the save
    t=dlg.inner_text()
    ok('panel shows new rate and history line', '₹16,500' in t and 'Request edited: base rate' in t, re.search(r'Request edited:[^\n]*',t).group(0) if 'Request edited' in t else t[:200])
    ok('saved in DB', sql(f"select base_rate||' '||approval_mode from booking_requests where code='{pend}'")==f'16500.00 {original_mode}')
    # bad delivery
    dlg.get_by_role('button',name='Edit request').click()
    dlg.get_by_label('Delivery time').fill(dlg.get_by_label('Appointment time').input_value())
    dlg.get_by_role('button',name='Save changes').click()
    ok('delivery before pickup refused in the form', dlg.get_by_text('Must be after the appointment time').count()==1)
    dlg.get_by_role('button',name='Cancel',exact=True).click()
    # vendor sees new base rate
    vend=sql(f"select u.email from booking_bids b join users u on u.carrier_code=b.vendor_code and u.role='vendor' where b.booking_request_code='{pend}' and status_name(b.status_code)='BB_PENDING' limit 1")
    v=page(vend)
    bidcode=sql(f"select b.code from booking_bids b join users u on u.carrier_code=b.vendor_code where u.email='{vend}' and b.booking_request_code='{pend}'")
    v.goto(B+f'/my-bids?bid={bidcode}'); v.wait_for_load_state('networkidle'); v.wait_for_timeout(800)
    ok('vendor sees the new base rate', '₹16,500' in v.get_by_role('dialog').inner_text(), vend)
    # pending approval: no edit, copy works
    d.goto(B+f'/bookings?request={appr}'); d.wait_for_load_state('networkidle')
    dlg=d.get_by_role('dialog')
    ok('accepted request has no Edit', dlg.get_by_role('button',name='Edit request').count()==0 and dlg.get_by_role('button',name='Copy as new request').count()==1)
    dlg.get_by_role('button',name='Copy as new request').click()
    # The copy opens as /bookings?new=1&copy=<code>; Next applies the URL change a moment later.
    try:
        d.wait_for_url(re.compile(r'copy='+appr), timeout=10000)
        nd=d.get_by_role('dialog',name=re.compile('copy of '+appr)); expect(nd).to_be_visible(timeout=15000)
    except Exception as e:
        d.screenshot(path=SHOTS+'/edit-request-copy-failed.png', full_page=True)
        print('copy dialog did not open — url', d.url, '| dialogs', d.get_by_role('dialog').count(), '| errors', errs[:3], flush=True)
        raise
    title=nd.inner_text().split('\n')[0]
    origin=nd.get_by_label('Origin branch').input_value(); rate=nd.get_by_label('Base rate (INR)').input_value()
    ok('copy dialog prefilled', 'copy of '+appr in nd.inner_text() and origin.startswith('BRN-') and rate=='42000', f'{title} origin={origin} rate={rate}')
    n0=int(sql('select count(*) from booking_requests'))
    nd.get_by_role('button',name='Create and send offers').click(); d.wait_for_timeout(1500)
    ok('copy created a new request', int(sql('select count(*) from booking_requests'))==n0+1 and 'created and sent to' in d.locator('main').inner_text())
    # admin can edit too; vendor-only accounts have no bookings page
    ok('no browser errors', not errs, errs[:3])
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
