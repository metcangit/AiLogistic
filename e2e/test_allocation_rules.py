"""Allocation rules on Settings → Offer allocation: admins add a rule for a lane, new requests on that lane use it,
other lanes keep the default, and a switched-off rule is no longer picked."""
from common import BASE, SHOTS, finish, sql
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
    expect(a.get_by_text('Manual approval', exact=True)).to_be_visible()
    text = a.locator('main').inner_text()
    ok('seeded rules listed with the default marked', all(t in text for t in ['Manual approval', 'First accepted offer', 'Lowest rate', 'Default', 'Every other request']))
    ok('the default rule has no Switch off', a.get_by_role('button', name='Switch off Manual approval').count() == 0)

    a.get_by_role('button', name='Add rule').click(); dlg = a.get_by_role('dialog')
    dlg.get_by_label('Name').fill('Delhi to Jaipur lowest rate')
    dlg.get_by_label('How the carrier is picked').select_option(label='Lowest rate wins when offers close')
    dlg.get_by_label('Origin branch').select_option(label='Delhi Hub'); dlg.get_by_label('Destination branch').select_option(label='Jaipur Depot')
    dlg.get_by_label('Highest rate (% of base)').fill('110')
    ok('a lane rule cannot be the default', dlg.get_by_label('Default rule').is_disabled())
    a.screenshot(path=SHOTS + '/allocation-rule-form.png')
    dlg.get_by_role('button', name='Add rule').click()
    expect(a.get_by_text('Allocation rule added.')).to_be_visible()
    row = a.locator('li', has_text='Delhi to Jaipur lowest rate').first.inner_text()
    ok('new rule listed with its lane and limit', 'from Delhi Hub' in row and 'to Jaipur Depot' in row and '110% of base' in row, row.replace('\n', ' | '))
    ok('saved', sql("select strategy||' '||rate_ceiling_percent||' '||is_default from bid_allocation_rules where name='Delhi to Jaipur lowest rate'") == 'LOWEST_RATE 110.00 false')
    # Edit an existing rule (the form re-sends only the rule's own fields)
    a.get_by_role('button', name='Edit Delhi to Jaipur lowest rate').click(); dlg = a.get_by_role('dialog')
    dlg.get_by_label('Highest rate (% of base)').fill('120'); dlg.get_by_role('button', name='Save rule').click()
    expect(a.get_by_text('Allocation rule saved.')).to_be_visible()
    ok('edit saves', sql("select rate_ceiling_percent||' '||(origin_branch_code is not null) from bid_allocation_rules where name='Delhi to Jaipur lowest rate'") == '120.00 true')
    a.get_by_role('button', name='Edit Lowest rate').click(); dlg = a.get_by_role('dialog')
    dlg.get_by_label('Accepted offers to wait for').fill('2'); dlg.get_by_role('button', name='Save rule').click()
    expect(a.get_by_text('Allocation rule saved.')).to_be_visible()
    ok('edit a seeded rule', sql("select min_accepted_bids from bid_allocation_rules where code='BAR-000003'") == '2')
    a.screenshot(path=SHOTS + '/allocation-rules.png', full_page=True)

    d = page('dispatcher@demo.ailogistic.in')
    def new_request(origin, dest, vtype):
        d.goto(B + '/bookings'); d.wait_for_load_state('networkidle')
        d.get_by_role('button', name='New booking request').click(); dlg = d.get_by_role('dialog')
        for label, value in [('Origin branch', origin), ('Destination branch', dest), ('Vehicle type', vtype)]:
            dlg.get_by_label(label).select_option(label=value)
        dlg.get_by_label('Customer').fill('Rule Test'); dlg.get_by_label('Base rate (INR)').fill('15000')
        dlg.get_by_role('button', name=re.compile('Create and send')).click()
        msg = d.get_by_text(re.compile(r'BKR-\d+ created')); expect(msg).to_be_visible()
        code = re.search(r'BKR-\d+', msg.inner_text()).group(0)
        d.goto(B + f'/bookings?request={code}'); d.wait_for_load_state('networkidle')
        return code, d.get_by_role('dialog').inner_text()
    c1, panel = new_request('Delhi Hub', 'Jaipur Depot', 'Tempo 14 ft')
    ok('lane request uses the lane rule', 'Delhi to Jaipur lowest rate' in panel
       and sql(f"select approval_mode from booking_requests where code='{c1}'") == 'AUTO_LOWEST_RATE')
    # The vendor sees the rule's highest rate (base 15000 × 120% = 18000) and cannot send more
    v = page('sagar@demo.ailogistic.in')
    v.goto(B + '/my-bids'); v.wait_for_load_state('networkidle')
    v.locator('main button', has_text=c1).first.click(); vp = v.get_by_role('dialog')
    expect(vp.get_by_label('Your rate (INR)')).to_be_visible()
    hint = vp.locator('#bid-rate').locator('xpath=..').inner_text()
    ok('vendor sees the highest rate', 'highest accepted ₹18,000' in hint, hint.replace('\n', ' | '))
    vp.get_by_label('Your rate (INR)').fill('18500')
    ok('a rate above it is flagged and cannot be sent', vp.get_by_text('Above the highest rate accepted, ₹18,000').count() == 1
       and vp.get_by_role('button', name='Accept', exact=True).is_disabled())
    vp.get_by_label('Your rate (INR)').fill('17900')
    ok('a rate under it can be sent', vp.get_by_role('button', name='Accept', exact=True).is_enabled())
    v.screenshot(path=SHOTS + '/rate-cap.png'); v.close()
    c2, panel = new_request('Mumbai Hub', 'Pune Hub', 'Truck 20 ft')
    ok('other lanes use the default rule', 'Manual approval' in panel, c2)
    d.goto(B + '/settings/bid-allocation'); d.wait_for_load_state('networkidle')
    ok('dispatcher does not see the rules', d.get_by_text('Allocation rules', exact=True).count() == 0)

    a.get_by_role('button', name='Switch off Delhi to Jaipur lowest rate').click()
    expect(a.get_by_text('Delhi to Jaipur lowest rate switched off.')).to_be_visible()
    c3, panel = new_request('Delhi Hub', 'Jaipur Depot', 'Tempo 14 ft')
    ok('switched-off rule is not picked', 'Manual approval' in panel and 'lowest rate' not in panel.lower(), c3)
    ok('no page errors', not errs, '; '.join(errs[:3]))
    br.close()
finish(all(res))
