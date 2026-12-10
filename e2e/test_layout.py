"""Every screen at phone, tablet and desktop width: nothing overflows or overlaps."""
from common import BASE, SHOTS, TMP, finish  # noqa: F401
"""Responsive check of every screen at 390/768/1024/1440: page overflow and elements cut off at the right edge."""
import re, subprocess, json, time
from playwright.sync_api import sync_playwright

B = BASE
from common import DATABASE_URL as DBQ
WIDTHS = [390, 768, 1024, 1440]
def sql(q):
    return subprocess.run(['psql', DBQ, '-qtAc', q], check=True, capture_output=True, text=True).stdout.strip()

north = sql("select code from carriers where name='Northline Carriers'")
user = sql("select code from users where username='a.kapoor'")
branch = sql("select code from branches where name='Mumbai Hub'")
city = sql("select code from cities where name='Mumbai'")
req = sql("select r.code from booking_requests r join branches o on o.code=r.origin_branch_code where o.name='Mumbai Hub' order by code desc limit 1")

# (role, name, path, action) — action opens a panel/dialog/form before measuring
SCREENS = [
    ('admin', 'Bookings', '/bookings', None),
    ('admin', 'Bookings: bids expanded', '/bookings', 'expand'),
    ('admin', 'Request panel', f'/bookings?request={req}', None),
    ('admin', 'New request dialog', '/bookings', 'new'),
    ('admin', 'Masters: vehicles', '/masters/vehicles', None),
    ('admin', 'Masters: vehicle types', '/masters/vehicle-types', None),
    ('admin', 'Carriers', '/carriers', None),
    ('admin', 'Carrier', f'/carriers/{north}', None),
    ('admin', 'Carrier: editing', f'/carriers/{north}', 'edit-carrier'),
    ('admin', 'Users', '/users', None),
    ('admin', 'User', f'/users/{user}', None),
    ('admin', 'Add user', '/users/new', None),
    ('admin', 'Branches', '/branches', None),
    ('admin', 'Branch', f'/branches/{branch}', None),
    ('admin', 'Add branch', '/branches/new', None),
    ('admin', 'Cities', '/cities', None),
    ('admin', 'City', f'/cities/{city}', None),
    ('admin', 'Add city', '/cities/new', None),
    ('admin', 'Carrier priorities', '/bid-priorities', None),
    ('admin', 'Account', '/account', None),
    ('vendor', 'My offers', '/my-bids', None),
    ('vendor', 'Bid panel', '/my-bids', 'bid'),
    ('driver', 'Driver landing', '/account', None),
]
ACCOUNTS = {'admin': 'admin@demo.ailogistic.in', 'vendor': 'northline@demo.ailogistic.in', 'driver': 'ramesh.yadav@demo.ailogistic.in'}

MEASURE = '''(vw) => {
  const doc = document.documentElement.scrollWidth
  const bad = []
  for (const el of document.querySelectorAll('main *, [role=dialog] *, aside *, header *')) {
    const r = el.getBoundingClientRect()
    if (!r.width || !r.height) continue
    let p = el.parentElement, clipped = false
    while (p && p !== document.body) {          // inside a scroll box or a clipped box: fine
      const s = getComputedStyle(p)
      if (/(auto|scroll|hidden|clip)/.test(s.overflowX)) { clipped = true; break }
      p = p.parentElement
    }
    if (clipped) continue
    if (r.right > vw + 1 || r.left < -1) {
      const t = (el.innerText || el.getAttribute('aria-label') || el.tagName).trim().slice(0, 40).replace(/\\s+/g, ' ')
      bad.push(`${el.tagName.toLowerCase()} "${t}" ${Math.round(r.left)}..${Math.round(r.right)}`)
    }
  }
  return { doc, bad: [...new Set(bad)].slice(0, 6) }
}'''

results = []
with sync_playwright() as p:
    br = p.chromium.launch()
    for role, email in ACCOUNTS.items():
        ctx = br.new_context(viewport={'width': 1440, 'height': 900})
        pg = ctx.new_page()
        errs = []
        pg.on('pageerror', lambda e: errs.append(str(e)))
        pg.goto(B + '/login'); pg.get_by_label('Email').fill(email); pg.get_by_label('Password').fill('demo-password-1')
        pg.get_by_role('button', name='Sign in').click(); pg.wait_for_timeout(2000)
        for (r, name, path, action) in SCREENS:
            if r != role:
                continue
            for w in WIDTHS:
                pg.set_viewport_size({'width': w, 'height': 900 if w > 500 else 844})
                pg.goto(B + path); pg.wait_for_load_state('networkidle'); pg.wait_for_timeout(500)
                try:
                    if action == 'expand':
                        pg.get_by_role('button', name=re.compile('Show offers of')).nth(1).click(); pg.wait_for_timeout(500)
                    elif action == 'new':
                        pg.get_by_role('button', name='New booking request').click(); pg.wait_for_timeout(400)
                    elif action == 'edit-carrier':
                        pg.get_by_role('button', name='Edit carrier').click(); pg.wait_for_timeout(300)
                    elif action == 'bid':
                        pg.get_by_role('tab', name=re.compile('Accepted')).click(); pg.locator('main button', has_text='BKR-').first.click(); pg.wait_for_timeout(400)
                except Exception as e:
                    results.append((name, w, 'ACTION FAILED', str(e)[:80])); continue
                pg.wait_for_timeout(350)   # let slide-in animations finish
                m = pg.evaluate(MEASURE, w)
                over = m['doc'] > w + 1
                results.append((name, w, 'OVERFLOW' if over or m['bad'] else 'ok', f"page {m['doc']}px; " + '; '.join(m['bad']) if (over or m['bad']) else ''))
                if w == 390:
                    pg.screenshot(path=f"{SHOTS}/r-{name.replace(' ', '_').replace(':', '')}.png", full_page=True)
        if errs:
            results.append((role, 0, 'ERRORS', '; '.join(errs[:2])))
        ctx.close()
    br.close()

bad = [r for r in results if r[2] != 'ok']
print(f"{len(results)} checks, {len(bad)} with problems")
for r in bad:
    print(' -', r)
finish(not bad)
