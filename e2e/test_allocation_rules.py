"""Manual approval can be switched off (First accepted offer takes over as default) and back on.
Existing scoped rules still apply to matching requests."""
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
    card = a.get_by_role('region', name='Allocation rules')
    expect(card.get_by_text('Manual approval', exact=True)).to_be_visible()
    expect(card.get_by_text('Default', exact=True)).to_be_visible()
    expect(card.get_by_role('button')).to_have_count(0)
    ok('automatic strategies hidden', 'First accepted offer' not in card.inner_text() and 'Lowest rate' not in card.inner_text())

    switch = card.get_by_role('switch', name='Manual approval')
    expect(switch).to_be_checked()
    switch.click()
    expect(card.get_by_text('Manual approval switched off.', exact=False)).to_be_visible()
    expect(switch).not_to_be_checked()
    ok('switched off: first accept is the default', sql("select code from bid_allocation_rules where is_default and is_active") == 'BAR-000002'
       and sql("select is_active::text from bid_allocation_rules where code='BAR-000001'") == 'false')
    switch.click()
    expect(card.get_by_text('Manual approval switched on.')).to_be_visible()
    expect(switch).to_be_checked()
    ok('switched on: manual is the default again', sql("select code from bid_allocation_rules where is_default and is_active") == 'BAR-000001')

    # Simulate a previously saved rule without requiring a rule editor.
    sql("""INSERT INTO bid_allocation_rules
        (name, strategy, rate_ceiling_percent, origin_branch_code, destination_branch_code, created_by, updated_by)
        SELECT 'Delhi to Jaipur manual', 'MANUAL', 120, o.code, d.code, 'system', 'system'
        FROM branches o CROSS JOIN branches d WHERE o.name='Delhi Hub' AND d.name='Jaipur Depot'""")
    a.reload(); a.wait_for_load_state('networkidle')
    expect(card.get_by_text('Manual approval', exact=True)).to_be_visible()
    expect(card.get_by_text('Delhi to Jaipur manual')).to_have_count(0)
    expect(card.get_by_role('button')).to_have_count(0)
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
    ok('lane request uses the lane rule', 'Delhi to Jaipur manual' in panel
       and sql(f"select approval_mode from booking_requests where code='{c1}'") == 'MANUAL')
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

    sql("update bid_allocation_rules set is_active=false where name='Delhi to Jaipur manual'")
    c3, panel = new_request('Delhi Hub', 'Jaipur Depot', 'Tempo 14 ft')
    ok('switched-off rule is not picked', 'Manual approval' in panel and 'Delhi to Jaipur manual' not in panel, c3)
    ok('no page errors', not errs, '; '.join(errs[:3]))
    br.close()
finish(all(res))
