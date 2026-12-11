"""Demo setup puts practice-run changes back: extra allocation criteria, broadcast mode, allocation rules and the
Fixed contract booking type. A "one at a time" criteria left on no longer stops the setup."""
from common import BASE, SHOTS, finish, sql
import os
import subprocess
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

    # A messy practice run, done through the screens
    a = page('admin@demo.ailogistic.in')
    a.goto(B + '/settings/bid-allocation'); a.wait_for_load_state('networkidle')
    a.get_by_role('button', name='Add criteria').click()
    a.get_by_role('dialog', name='Add allocation criteria').get_by_role('button', name='Add Nearest carrier first').click()
    expect(a.get_by_text('Nearest carrier first added and switched on.')).to_be_visible()
    a.get_by_label('Broadcast mode').select_option('ALL_AT_ONCE')
    a.get_by_role('button', name='Save broadcast settings').click(); expect(a.get_by_text('Broadcast settings saved.')).to_be_visible()
    a.get_by_role('button', name='Add rule').click(); dlg = a.get_by_role('dialog')
    dlg.get_by_label('Name').fill('Practice lane rule'); dlg.get_by_label('How the carrier is picked').select_option('FIRST_ACCEPT')
    dlg.get_by_label('Origin branch').select_option(label='Delhi Hub'); dlg.get_by_role('button', name='Add rule').click()
    expect(a.get_by_text('Allocation rule added.')).to_be_visible()
    a.get_by_role('button', name='Edit Lowest rate').click(); dlg = a.get_by_role('dialog')
    dlg.get_by_label('Highest rate (% of base)').fill('105'); dlg.get_by_role('button', name='Save rule').click()
    expect(a.get_by_text('Allocation rule saved.')).to_be_visible()
    a.goto(B + '/masters/booking-types'); a.wait_for_load_state('networkidle')
    a.get_by_role('button', name='Add booking type').click(); a.get_by_label('Name', exact=True).fill('Fixed contract')
    a.get_by_label('Send offers to carriers').uncheck(); a.get_by_role('button', name='Save booking type').click()
    expect(a.get_by_text('Booking type saved.')).to_be_visible()
    ok('practice changes saved', sql("select count(*) from bid_allocation_criteria") == '3'
       and sql("select broadcast_mode from bid_allocation_criteria where criteria_type='PRIORITY_ORDER'") == 'ALL_AT_ONCE'
       and sql("select count(*) from booking_types where name='Fixed contract'") == '1')

    # Run the demo seed again on this data, as demo-setup.command does (DEMO_RESET=true)
    env = dict(os.environ, DATABASE_URL=os.environ['E2E_DATABASE_URL'], DEMO_PASSWORD=os.environ.get('E2E_PASSWORD', 'demo-password-1'), DEMO_RESET='true')
    run = subprocess.run([os.path.join(os.environ['E2E_BIN'], 'seed-demo')], capture_output=True, text=True, env=env)
    ok('setup succeeds with a one-at-a-time criteria left on', run.returncode == 0, run.stderr[-300:])
    ok('only lane match and priority order remain, both on',
       sql("select string_agg(criteria_type||':'||is_active, ',' order by criteria_type) from bid_allocation_criteria") == 'LANE_MATCH:true,PRIORITY_ORDER:true')
    ok('broadcast back to Tier by tier, default wait',
       sql("select broadcast_mode||' '||coalesce(tier_wait_minutes::text,'-') from bid_allocation_criteria where criteria_type='PRIORITY_ORDER'") == 'TIER_BY_TIER -')
    ok('allocation rules back to the three seeded ones, Manual approval default',
       sql("select string_agg(name||':'||strategy||':'||is_default||':'||coalesce(rate_ceiling_percent::text,'-'), ',' order by code) from bid_allocation_rules")
       == 'Manual approval:MANUAL:true:-,First accepted offer:FIRST_ACCEPT:false:-,Lowest rate:LOWEST_RATE:false:-')
    ok('Fixed contract removed', sql("select count(*) from booking_types where name='Fixed contract'") == '0')
    ok('demo requests seeded again', int(sql("select count(*) from booking_requests")) >= 4)

    a = page('admin@demo.ailogistic.in')
    a.goto(B + '/settings/bid-allocation'); a.wait_for_load_state('networkidle')
    ok('screen shows Tier by tier', a.get_by_label('Broadcast mode').input_value() == 'TIER_BY_TIER')
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
