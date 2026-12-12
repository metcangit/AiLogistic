"""Screens say "offer", with an exception for the Support bidding switch."""
from common import BASE, SHOTS, TMP, finish  # noqa: F401
import re
from playwright.sync_api import sync_playwright
B = BASE
JS='''() => { const out=[]; const push=(t, el)=> {
   if (!t || !/\\bbid(s|ding|der)?\\b/i.test(t)) return;
   const text = t.replace(/\\s+/g,' ').trim();
   const switchLabel = el?.closest('label[for="nr-support-bidding"]');
   if (text === 'Support bidding' && switchLabel?.querySelector('#nr-support-bidding[role="switch"]')) return;
   out.push(text.slice(0,160));
 };
 const w=document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT); let n; while((n=w.nextNode())) { if (!n.parentElement || ['SCRIPT','STYLE','NOSCRIPT','TEMPLATE'].includes(n.parentElement.tagName)) continue; push(n.textContent, n.parentElement) }
 for (const el of document.querySelectorAll('[aria-label],[title],[placeholder]')) { push(el.getAttribute('aria-label'), el); push(el.getAttribute('title'), el); push(el.getAttribute('placeholder'), el) }
 push(document.title); return out }'''
hits={}
def scan(pg, where):
    for t in pg.evaluate(JS): hits.setdefault(t,set()).add(where)
with sync_playwright() as p:
    br=p.chromium.launch()
    def login(who):
        pg=br.new_page(viewport={'width':1440,'height':900})
        pg.goto(B+'/login'); scan(pg,'login'); pg.get_by_label('Email').fill(who); pg.get_by_label('Password').fill('demo-password-1'); pg.get_by_role('button',name='Sign in').click(); pg.wait_for_timeout(1500); return pg
    a=login('admin@demo.ailogistic.in')
    for path in ['/bookings','/bookings?tab=CLOSED','/vehicle-capacity','/masters/vehicles','/masters/vehicle-types','/carriers','/carriers/CAR-000001','/bid-priorities','/masters/booking-types','/settings/booking-operations','/settings/bid-allocation','/users','/users/USR-000002','/branches','/cities','/account']:
        a.goto(B+path); a.wait_for_load_state('networkidle'); a.wait_for_timeout(400); scan(a,path)
        if a.get_by_role('button',name='Import',exact=True).count():
            a.get_by_role('button',name='Import',exact=True).click(); a.wait_for_timeout(300); scan(a,path+' import'); a.get_by_label('Close panel').click()
    a.goto(B+'/bookings'); a.wait_for_load_state('networkidle')
    for b in a.locator('main button[aria-expanded]').all()[:6]: b.click(); a.wait_for_timeout(500)
    scan(a,'bookings expanded')
    hist=a.get_by_role('button',name=re.compile('History',re.I))
    if hist.count(): hist.first.click(); a.wait_for_timeout(500); scan(a,'bid history')
    a.goto(B+'/bookings'); a.wait_for_load_state('networkidle')
    for i in range(4):
        a.goto(B+'/bookings'); a.wait_for_load_state('networkidle')
        a.locator('main button',has_text='BKR-').nth(i).click(); a.wait_for_timeout(800); scan(a,f'request panel {i}')
    a.goto(B+'/bookings?new=1'); a.wait_for_timeout(1200); scan(a,'new request dialog')
    for who in ['sagar@demo.ailogistic.in','blueaxle@demo.ailogistic.in','northline@demo.ailogistic.in']:
        v=login(who)
        for tab in ['NEW','ACCEPTED','VEHICLE','CONFIRMED','CLOSED']:
            v.goto(B+f'/my-bids?tab={tab}'); v.wait_for_load_state('networkidle'); v.wait_for_timeout(300); scan(v,f'{who} {tab}')
            if v.locator('main button',has_text='BKR-').count():
                v.locator('main button',has_text='BKR-').first.click(); v.wait_for_timeout(800); scan(v,f'{who} {tab} panel')
                if v.get_by_role('button',name='Decline',exact=True).count(): v.get_by_role('button',name='Decline',exact=True).click(); v.wait_for_timeout(300); scan(v,f'{who} decline')
        v.goto(B+'/vehicle-capacity'); v.wait_for_load_state('networkidle'); scan(v,'vendor capacity')
    d=login('dispatcher@demo.ailogistic.in'); scan(d,'dispatcher bookings')
for t,w in sorted(hits.items()): print(repr(t), '|', ', '.join(sorted(w))[:150])
print(f'{len(hits)} unexpected screen texts say "bid"')
finish(not hits)
