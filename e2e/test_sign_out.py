"""Sign out works while a side panel is open, on desktop and phone."""
from common import BASE, SHOTS, TMP, finish  # noqa: F401
import re
from playwright.sync_api import sync_playwright, expect
B = BASE; res=[]
def ok(n,c,x=''): res.append(bool(c)); print(('PASS ' if c else 'FAIL ')+n+(f' — {x}' if x else ''), flush=True)
def gone(loc):
    # Closing a panel changes the URL; Next applies that a moment later, so wait for it.
    try: expect(loc).to_have_count(0, timeout=5000); return True
    except Exception: return False
with sync_playwright() as p:
    br=p.chromium.launch(); errs=[]
    def page(w,h):
        ctx=br.new_context(viewport={'width':w,'height':h}); pg=ctx.new_page()
        pg.on('pageerror', lambda e: errs.append(str(e))); return pg
    def sign_in(pg,email,landing):
        pg.goto(B+'/login'); pg.get_by_label('Email').fill(email); pg.get_by_label('Password').fill('demo-password-1')
        pg.get_by_role('button',name='Sign in').click(); pg.wait_for_url(re.compile(landing)); pg.wait_for_load_state('networkidle')
    expect.set_options(timeout=8000)
    # Vendor: bid panel open, one click on Sign out signs out
    v=page(1440,900); sign_in(v,'sagar@demo.ailogistic.in','/my-bids')
    v.locator('main button',has_text='BKR-').first.click(); expect(v.get_by_role('dialog')).to_be_visible()
    v.get_by_role('button',name='Sign out').click(timeout=3000)
    try: v.wait_for_url(re.compile('/login'),timeout=5000); good=True
    except Exception: good=False
    ok('vendor signs out with one click while the bid panel is open', good, v.url)
    # Dispatcher: request panel open; sidebar link works; backdrop click still closes the panel
    d=page(1440,900); sign_in(d,'dispatcher@demo.ailogistic.in','/bookings')
    d.locator('main li').first.get_by_role('button').nth(1).click(); expect(d.get_by_role('dialog')).to_be_visible()
    d.mouse.click(600,450); 
    ok('clicking the dark area closes the panel', gone(d.get_by_role('dialog')), d.url)
    d.locator('main li').first.get_by_role('button').nth(1).click(); expect(d.get_by_role('dialog')).to_be_visible()
    d.get_by_role('link',name='Masters').click(timeout=3000); d.wait_for_url(re.compile('/masters'))
    ok('sidebar link works while a panel is open, and the panel goes', gone(d.get_by_role('dialog')), d.url)
    d.get_by_role('link',name='Bookings').click(); d.wait_for_url(re.compile('/bookings')); d.wait_for_load_state('networkidle')
    d.locator('main li').first.get_by_role('button').nth(1).click(); expect(d.get_by_role('dialog')).to_be_visible()
    d.keyboard.press('Escape'); ok('Escape still closes the panel', gone(d.get_by_role('dialog')), d.url)
    d.screenshot(path=SHOTS+'/so-desktop.png')
    d.locator('main li').first.get_by_role('button').nth(1).click(); expect(d.get_by_role('dialog')).to_be_visible(); d.screenshot(path=SHOTS+'/so-desktop-open.png')
    # Phone: panel full width, Close works
    m=page(390,844); sign_in(m,'northline@demo.ailogistic.in','/my-bids')
    m.locator('main button',has_text='BKR-').first.click(); dlg=m.get_by_role('dialog'); expect(dlg).to_be_visible()
    m.wait_for_timeout(600); box=dlg.bounding_box(); ok('phone: panel uses the full width', box and box['x']<=1 and box['width']>=388, box)
    m.get_by_role('button',name='Close panel').click(); ok('phone: Close works', gone(m.get_by_role('dialog')), m.url)
    ok('no browser errors', not errs, errs[:2]); br.close()
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
