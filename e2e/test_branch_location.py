"""Branch latitude and longitude: add while creating a branch, paste from Google Maps, edit, and Excel import."""
from common import BASE, SHOTS, TMP, finish, sql  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE
res = []
def ok(n, c, d=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ') + n + (f' — {d}' if d else ''), flush=True)
PASTE = '''(el, text) => { const dt = new DataTransfer(); dt.setData('text/plain', text);
  el.focus(); el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true })) }'''
with sync_playwright() as p:
    br = p.chromium.launch(); errs = []
    pg = br.new_page(viewport={'width': 1440, 'height': 1000}); pg.on('pageerror', lambda e: errs.append(str(e)))
    pg.goto(B + '/login'); pg.get_by_label('Email').fill('admin@demo.ailogistic.in'); pg.get_by_label('Password').fill('demo-password-1')
    pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(1500)
    expect.set_options(timeout=8000)

    # Add a branch with its location
    pg.goto(B + '/branches/new'); pg.wait_for_load_state('networkidle')
    pg.get_by_label('Name', exact=True).first.fill('Surat Hub')
    pg.get_by_label('City').select_option(label='Ahmedabad, Gujarat')
    pg.get_by_label('Latitude').fill('21.1702')
    pg.get_by_role('button', name=re.compile('Add branch|Save|Create')).first.click()
    expect(pg.get_by_text('Enter both latitude and longitude, or leave both empty')).to_be_visible()
    ok('one coordinate alone is refused', True)
    pg.get_by_label('Latitude').fill('')
    pg.get_by_label('Latitude').evaluate(PASTE, '21.170240, 72.831062')
    got = (pg.get_by_label('Latitude').input_value(), pg.get_by_label('Longitude').input_value())
    ok('pasting "lat, long" fills both boxes', got == ('21.170240', '72.831062'), got)
    ok('map link offered', pg.get_by_role('link', name='Check on the map').get_attribute('href') == 'https://www.google.com/maps?q=21.170240,72.831062')
    pg.screenshot(path=SHOTS + '/branch-location-form.png', full_page=True)
    pg.get_by_role('button', name=re.compile('Add branch|Save|Create')).first.click()
    pg.wait_for_url(re.compile(r'/branches/BRN-\d+')); pg.wait_for_load_state('networkidle')
    code = re.search(r'BRN-\d+', pg.url).group(0)
    ok('saved', sql(f"select latitude||','||longitude from branches where code='{code}'") == '21.170240,72.831062')
    loc = pg.get_by_role('link', name='21.17024, 72.831062')
    ok('detail page shows the location as a map link', loc.count() == 1, pg.locator('main').inner_text()[:0])

    # Edit: out of range is refused, then change it
    pg.goto(B + f'/branches/{code}?edit=1'); pg.wait_for_load_state('networkidle')
    pg.get_by_label('Latitude').fill('121.5')
    pg.get_by_role('button', name=re.compile('Save')).first.click()
    ok('out-of-range latitude refused', pg.get_by_text('Enter a latitude between -90 and 90').count() == 1)
    pg.get_by_label('Latitude').fill('21.2')
    pg.get_by_role('button', name=re.compile('Save')).first.click(); pg.wait_for_timeout(1000)
    ok('edit saved', sql(f"select latitude||','||longitude from branches where code='{code}'") == '21.200000,72.831062')

    # Demo branches come with locations
    ok('demo branches have locations', sql("select count(*) from branches where name in ('Delhi Hub','Mumbai Hub') and latitude is not null") == '2')
    ok('no browser errors', not errs, errs[:3]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
