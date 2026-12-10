"""Edit and Switch on/off on every master and settings list."""
from common import BASE, SHOTS, TMP, finish  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res=[]
def ok(n,c,d=''): res.append(c); print(('PASS ' if c else 'FAIL ')+n+(f' — {d}' if d else ''))
with sync_playwright() as p:
    br=p.chromium.launch(); errs=[]
    def page(who):
        pg=br.new_page(viewport={'width':1440,'height':900}); pg.on('pageerror',lambda e: errs.append(str(e)))
        pg.on('console', lambda m: m.type=='error' and errs.append(m.text))
        pg.goto(B+'/login'); pg.get_by_label('Email').fill(who); pg.get_by_label('Password').fill('demo-password-1'); pg.get_by_role('button',name='Sign in').click(); pg.wait_for_timeout(1500); return pg
    expect.set_options(timeout=6000)
    pg=page('admin@demo.ailogistic.in')
    # Vehicle types: edit name + description, switch off/on
    pg.goto(B+'/masters/vehicle-types'); pg.wait_for_load_state('networkidle')
    pg.get_by_role('button',name='Edit Reefer 20 ft').click()
    ok('type edit form prefilled', pg.get_by_label('Name').input_value()=='Reefer 20 ft')
    pg.get_by_label('Name').fill('Reefer 22 ft'); pg.get_by_label('Description (optional)').fill('Cold chain'); pg.get_by_role('button',name='Save changes').click(); pg.wait_for_timeout(800)
    m=pg.locator('main')
    ok('type renamed in list', m.get_by_text('Reefer 22 ft',exact=True).count()==1 and m.get_by_text('Cold chain').count()==1)
    row=m.locator('tr',has_text='Reefer 22 ft'); row.get_by_role('button',name='Switch off').click(); pg.wait_for_timeout(800)
    ok('type switched off', row.get_by_text('Inactive').count()==1, row.inner_text().replace('\n',' | '))
    pg.goto(B+'/bid-priorities'); pg.wait_for_load_state('networkidle'); pg.get_by_role('button',name='Add priority').click()
    opts=pg.get_by_label('Vehicle type',exact=True).locator('option').all_inner_texts()
    ok('switched-off type not offered for new priorities', 'Reefer 22 ft' not in opts, ', '.join(opts))
    pg.goto(B+'/masters/vehicle-types'); pg.wait_for_load_state('networkidle')
    pg.locator('main tr',has_text='Reefer 22 ft').get_by_role('button',name='Switch on').click(); pg.wait_for_timeout(800)
    ok('type switched back on', pg.locator('main tr',has_text='Reefer 22 ft').get_by_text('Active',exact=True).count()==1)
    # Vehicles: edit capacity, carrier locked, switch off/on
    pg.goto(B+'/masters/vehicles'); pg.wait_for_load_state('networkidle')
    pg.get_by_role('button',name='Edit DL 1L AB 4821').click()
    ok('vehicle edit form prefilled, carrier locked', pg.get_by_label('Registration number').input_value()=='DL 1L AB 4821' and pg.get_by_label('Carrier',exact=True).is_disabled())
    pg.get_by_label('Capacity (tonnes)').fill('3.5'); pg.get_by_role('button',name='Save changes').click(); pg.wait_for_timeout(900)
    r=pg.locator('main tr',has_text='DL 1L AB 4821')
    ok('vehicle capacity saved', '3.5 t' in r.inner_text(), r.inner_text().replace('\n',' | '))
    r.get_by_role('button',name='Switch off').click(); pg.wait_for_timeout(800)
    ok('vehicle switched off', r.get_by_text('Inactive').count()==1)
    r.get_by_role('button',name='Switch on').click(); pg.wait_for_timeout(800)
    # List Edit buttons open the edit form on the detail page
    for path,name,save in [('/carriers','Edit Northline Carriers','Save carrier'),('/users','Edit Anika Kapoor','Save user'),('/branches','Edit Mumbai Hub','Save branch'),('/cities','Edit Chennai','Save city')]:
        pg.goto(B+path); pg.wait_for_load_state('networkidle')
        lk=pg.get_by_role('link',name=name)
        if lk.count()==0: ok(f'{path}: {name} button', False, 'not found'); continue
        lk.first.click(); pg.wait_for_timeout(1200)
        ok(f'{path}: Edit opens the form', pg.get_by_role('button',name=save).count()==1, pg.url)
    pg.goto(B+'/users'); pg.wait_for_load_state('networkidle')
    ok('admin user row has Edit for admins too', pg.get_by_role('link',name=re.compile('^Edit Administrator')).count()==1)
    # Dispatcher sees no Edit buttons
    d=page('dispatcher@demo.ailogistic.in')
    cnt={}
    for path in ['/carriers','/branches','/cities','/masters/vehicles','/masters/vehicle-types']:
        d.goto(B+path); d.wait_for_load_state('networkidle'); d.wait_for_timeout(400)
        cnt[path]=d.locator('main').get_by_role('link',name=re.compile('^Edit')).count()+d.locator('main').get_by_role('button',name=re.compile('^Edit|Switch')).count()
    ok('dispatcher sees no Edit/Switch buttons', sum(cnt.values())==0, cnt)
    # Phone: tapping the registration opens the edit form, which has Switch off
    ph=br.new_page(viewport={'width':390,'height':844}); ph.on('pageerror',lambda e: errs.append(str(e)))
    ph.goto(B+'/login'); ph.get_by_label('Email').fill('admin@demo.ailogistic.in'); ph.get_by_label('Password').fill('demo-password-1'); ph.get_by_role('button',name='Sign in').click(); ph.wait_for_timeout(1500)
    ph.goto(B+'/masters/vehicles'); ph.wait_for_load_state('networkidle')
    ph.get_by_role('button',name='HR 55 AC 7712',exact=True).click(); ph.wait_for_timeout(500)
    sw=ph.get_by_role('button',name='Switch off')
    ok('phone: registration opens edit form with Switch off', ph.get_by_role('button',name='Save changes').is_visible() and sw.count()==1 and sw.is_visible())
    sw.click(); ph.wait_for_timeout(800)
    ok('phone: vehicle switched off from the form', ph.locator('main tr',has_text='HR 55 AC 7712').get_by_text('Inactive').count()==1)
    sx=ph.evaluate('document.documentElement.scrollWidth')
    ok('phone: no sideways scroll', sx<=390, sx)
    ok('no browser errors', not errs, errs[:3])
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
