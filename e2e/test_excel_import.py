"""Import from Excel: template, checks before saving, and the saved records."""
from common import BASE, SHOTS, TMP, finish  # noqa: F401
import re, openpyxl, subprocess, datetime as dt
from playwright.sync_api import sync_playwright, expect
B = BASE
res=[]
def ok(n,c,d=''): res.append(c); print(('PASS ' if c else 'FAIL ')+n+(f' — {d}' if d else ''))
from common import sql
def book(name, rows):
    wb=openpyxl.Workbook(); ws=wb.active
    for r in rows: ws.append(r)
    path=f'{TMP}/imp-{name}.xlsx'; wb.save(path); return path
tom=dt.date.today()+dt.timedelta(days=2)
with sync_playwright() as p:
    br=p.chromium.launch(); errs=[]
    pg=br.new_page(viewport={'width':1440,'height':900},accept_downloads=True); pg.on('pageerror',lambda e: errs.append(str(e)))
    pg.goto(B+'/login'); pg.get_by_label('Email').fill('admin@demo.ailogistic.in'); pg.get_by_label('Password').fill('demo-password-1'); pg.get_by_role('button',name='Sign in').click(); pg.wait_for_timeout(1500)
    def imp(path, file, expect_ready, expect_added):
        pg.goto(B+path); pg.wait_for_load_state('networkidle'); pg.wait_for_timeout(400)
        pg.get_by_role('button',name='Import from Excel',exact=True).click()
        dlg=pg.get_by_role('dialog')
        dlg.locator('input[type=file]').set_input_files(file); pg.wait_for_timeout(600)
        txt=dlg.inner_text()
        m=re.search(r'(\d+) of (\d+) rows? (?:is|are) ready',txt)
        ready=(int(m.group(1)),int(m.group(2))) if m else None
        if ready and ready[0]>0:
            dlg.get_by_role('button',name=re.compile(r'^Import \d+ rows?$')).click()
            expect(dlg.get_by_text('Done',exact=True)).to_be_visible(timeout=20000)
        out=dlg.inner_text()
        m2=re.search(r'(\d+) \w[\w ]* added',out)
        added=int(m2.group(1)) if m2 else 0
        ok(f'{path}: {ready} ready, {added} added', ready==expect_ready and added==expect_added, ' | '.join(l for l in out.split('\n') if l.startswith('Row'))[:400])
        dlg.get_by_role('button',name='Close panel').click()
        return out
    # template
    pg.goto(B+'/masters/vehicles'); pg.wait_for_load_state('networkidle'); pg.get_by_role('button',name='Import from Excel',exact=True).click()
    with pg.expect_download() as d: pg.get_by_role('button',name='Download template').click()
    d.value.save_as(TMP+'/tpl.xlsx'); h=[c.value for c in openpyxl.load_workbook(TMP+'/tpl.xlsx').active[1]]
    ok('template has the headings', h[:3]==['Registration','Vehicle type','Carrier'], h)
    pg.get_by_role('button',name='Close panel').click()
    # bad file
    pg.get_by_role('button',name='Import from Excel',exact=True).click()
    pg.get_by_role('dialog').locator('input[type=file]').set_input_files(book('wrong',[['Foo','Bar'],['1','2']])); pg.wait_for_timeout(500)
    ok('missing headings explained', 'needs these column headings' in pg.get_by_role('dialog').inner_text())
    pg.get_by_role('button',name='Close panel').click()

    imp('/cities', book('cities',[['City','State','Country'],['Vadodara','Gujarat',None],['Surat','Gujarat','India'],[None,'x',None]]), (2,3), 2)
    ok('cities in DB', sql("select count(*) from cities where name in ('Vadodara','Surat') and country='India'")=='2')
    imp('/branches', book('branches',[['Branch','City','Timezone','Contact','Phone','Email'],['Vadodara Hub','vadodara',None,'Ravi','+91 98250 12345',None],['Ghost Hub','Atlantis',None,None,None,None]]), (1,2), 1)
    imp('/masters/vehicle-types', book('types',[['Vehicle type','Description'],['Truck 24 ft','Closed body']]), (1,1), 1)
    imp('/carriers', book('carriers',[['Carrier','Contact','Phone','Email','Backup email','Vehicle types','Branches'],['Gujarat Roadways','Ravi Patel','+91 9825012345','ops@gr.in',None,'Truck 24 ft, tempo 14 FT','Vadodara Hub'],['Bad Types','x',None,None,None,'Spaceship',None]]), (1,2), 1)
    ok('carrier limits saved', sql("select array_length(vehicle_type_codes,1)||'/'||array_length(branch_codes,1) from carriers where name='Gujarat Roadways'")=='2/1')
    imp('/masters/vehicles', book('vehicles',[['Registration','Vehicle type','Carrier','Length (m)','Breadth (m)','Capacity (tonnes)','Trailers'],['GJ 01 AB 1234','Truck 24 ft','Gujarat Roadways',7.3,2.4,9,'TR1, TR2'],['GJ 01 AB 9999','Tempo 14 ft','Gujarat Roadways','abc',None,None,None],['DL 1L AB 4821','Tempo 14 ft','Northline Carriers',None,None,None,None]]), (2,3), 1)
    ok('vehicle values saved', sql("select length::float||' '||capacity::float||' '||array_to_string(trailer_numbers,'+') from vehicles where registration_number='GJ 01 AB 1234'")=='7.3 9 TR1+TR2', sql("select length::float||' '||capacity::float||' '||array_to_string(trailer_numbers,'+') from vehicles where registration_number='GJ 01 AB 1234'"))
    imp('/bid-priorities', book('prio',[['Origin branch','Destination branch','Vehicle type','Carrier','Priority'],['Vadodara Hub','Mumbai Hub','Truck 24 ft','Gujarat Roadways',1],['Vadodara Hub','Mumbai Hub','Truck 24 ft','Gujarat Roadways',0]]), (1,2), 1)
    imp('/vehicle-capacity', book('cap',[['Carrier','Vehicle type','From','To','Vehicles'],['Gujarat Roadways','Truck 24 ft',tom,tom+dt.timedelta(days=5),3],['Gujarat Roadways','Truck 24 ft',f'{(tom+dt.timedelta(days=10)).strftime("%d/%m/%Y")}',f'{(tom+dt.timedelta(days=12)).strftime("%d/%m/%Y")}',2]]), (2,2), 2)
    ok('capacity dates right', sql("select string_agg(from_date::text,',' order by from_date) from vehicle_capacities")==f'{tom},{tom+dt.timedelta(days=10)}', sql("select string_agg(from_date::text,',' order by from_date) from vehicle_capacities"))
    imp('/users', book('users',[['Name','Username','Email','Password','Role','Carrier','Home branch','Phone','Licence number'],
        ['Ravi Patel','ravi.patel','ravi@example.com','demo-password-9','Dispatcher',None,'Vadodara Hub',None,None],
        ['Kalpesh Driver','kalpesh','kalpesh@example.com','demo-password-9','driver','Gujarat Roadways',None,'+91 98250 00001','GJ-0120200012345'],
        ['Bad Role','badrole','bad@example.com','demo-password-9','Pilot',None,None,None,None]]), (2,3), 2)
    ok('user home branch saved', sql("select count(*) from user_branches ub join users u on u.code=ub.user_code where u.username='ravi.patel' and ub.is_default")=='1')
    p1=dt.datetime.combine(tom,dt.time(10,30)); 
    imp('/bookings', book('req',[['From','To','Customer','Vehicle type','Pickup','Delivery','Base rate (₹)','Approval','Request open for (minutes)','Each offer open for (minutes)'],
        ['Delhi Hub','Jaipur Depot','Aarav Retail','Tempo 14 ft',p1,p1+dt.timedelta(hours=8),'₹12,500',None,None,None],
        ['Delhi Hub','Jaipur Depot','Aarav Retail','Tempo 14 ft',p1.strftime('%d/%m/%Y 11:00'),p1.strftime('%d/%m/%Y 21:00'),13000,'Auto approve lowest rate',120,20],
        ['Delhi Hub','Jaipur Depot','Aarav Retail','Tempo 14 ft',p1.strftime('%Y-%m-%d 11:00'),p1.strftime('%Y-%m-%d 09:00'),13000,None,None,None]]), (2,3), 2)
    got=sql("select to_char(appointment_time at time zone 'Asia/Kolkata','HH24:MI')||' '||base_rate||' '||expiry_in_min from booking_requests where base_rate in (12500,13000) order by created_at desc, appointment_time desc")
    ok('request times and rate right', got.split('\n')==['11:00 13000.00 120','10:30 12500.00 60'], got)
    ok('no browser errors', not errs, errs[:3])
print(f'{sum(res)}/{len(res)} passed')
finish(all(res))
