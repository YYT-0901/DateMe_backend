import concurrent.futures
import datetime as dt
import http.cookiejar
import json
import pathlib
import os
import re
import time
import urllib.request
import urllib.parse
import urllib.error
import uuid
from check_agent import check_agent

ROOT = pathlib.Path(__file__).resolve().parent.parent
OUTPUT = pathlib.Path(os.environ.get('DATEME_E2E_DIR', ROOT/'.local'))
BASE = os.environ.get('DATEME_E2E_BASE', 'http://127.0.0.1:18080').rstrip('/')
MAIL = os.environ.get('DATEME_E2E_MAIL', 'http://127.0.0.1:8025').rstrip('/')
PASSWORD = 'DateMe-test-passphrase-2026!'
TAG = str(int(time.time()))
results = []

class Client:
    def __init__(self):
        self.jar = http.cookiejar.CookieJar()
        self.http = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.jar))
        self.csrf = ''

    def request(self, path, body=None, expected=200, headers=None):
        options = {'Origin': BASE}
        if body is not None:
            options.update({'Content-Type': 'application/json', 'X-CSRF-Token': self.csrf})
        if headers: options.update(headers)
        request = urllib.request.Request(BASE + path, data=json.dumps(body).encode() if body is not None else None, headers=options)
        try: response = self.http.open(request, timeout=20)
        except urllib.error.HTTPError as error: response = error
        data = json.load(response)
        assert response.status == expected, (path, response.status, data)
        return data

    def state(self, week):
        home = self.request('/api/home')
        self.csrf = home['csrf']
        viewer = home['viewer']['id']
        bookings = self.request('/api/bookings')
        friends = self.request('/api/friends')
        settings = self.request('/api/settings')
        people = {person['id']: person for person in home['members']}
        for person in [settings['person'], *friends['friends'], *friends['people']]:
            people[person['id']] = {**people.get(person['id'], {}), **person}
        calendars, availability = {}, []
        resolved_week = week
        for member in home['members']:
            calendar = self.request('/api/calendars/' + member['id'] + '?week=' + week)
            resolved_week = calendar['week']
            calendars[member['id']] = calendar['activities']
            availability.extend({**window, 'owner': member['id']} for window in calendar['availability'])
        return {
            'viewer': viewer,
            'csrf': home['csrf'],
            'now': home['now'],
            'week': resolved_week,
            'people': list(people.values()),
            'friendships': [[viewer, member['id']] for member in home['members'] if member['id'] != viewer],
            'bookings': bookings['bookings'],
            'proposals': bookings['proposals'],
            'invites': friends['invitations'],
            'calendars': calendars,
            'availability': availability,
            'preferences': {viewer: settings['preferences']},
            'notifications': self.request('/api/notifications'),
        }

def mail_code(email):
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        data = json.load(urllib.request.urlopen(MAIL + '/api/v1/messages?limit=100'))
        for message in data.get('messages', []):
            if any(recipient.get('Address') == email for recipient in message.get('To', [])):
                full = json.load(urllib.request.urlopen(MAIL + '/api/v1/message/' + message['ID']))
                code = re.search(r'验证码[：:]\s*(\d{6})', full.get('Text', ''))
                if code: return code.group(1)
        time.sleep(.15)
    raise AssertionError('SMTP verification message did not arrive')

def ok(name):
    results.append(name); print('PASS', name, flush=True)

def run():
    if not os.environ.get('MYSQL_DATABASE', '').endswith('_test'):
        raise SystemExit('Set MYSQL_DATABASE to the isolated *_test database served by DATEME_E2E_BASE.')
    if urllib.parse.urlparse(BASE).hostname not in ('127.0.0.1', 'localhost'):
        raise SystemExit('E2E runs only against a local test server.')
    OUTPUT.mkdir(parents=True, exist_ok=True)
    today = dt.datetime.now(dt.timezone.utc).astimezone(dt.timezone(dt.timedelta(hours=8))).date()
    day = today + dt.timedelta(days=4)
    week = (day - dt.timedelta(days=day.weekday())).isoformat()
    next_day = day + dt.timedelta(days=1)
    def at(date, hour): return date.isoformat() + 'T' + hour + ':00+08:00'
    users = {}
    for key, name in [('a', '林予安'), ('b', '陈知夏'), ('g', '顾川'), ('d', '周望'), ('e', '许闻溪'), ('f', 'AI integration fixture')]:
        client = Client(); email = f'{key}.{TAG}@example.test'
        challenge = client.request('/api/auth/code', {'email': email, 'purpose': 'register'})
        assert 'code' not in challenge
        code = mail_code(email)
        client.request('/api/auth/register', {'email': email, 'name': name, 'password': PASSWORD, 'challenge': challenge['challenge'], 'code': code})
        state = client.state(week)
        defaults = state['preferences'][state['viewer']]['defaultAvailability']
        assert defaults == {'enabled': True, 'start': '09:00', 'end': '21:00'}, defaults
        assert len(state['people']) == 1 and state['bookings'] == [] and state['calendars'][state['viewer']] == []
        users[key] = {'client': client, 'id': state['viewer'], 'email': email, 'challenge': challenge['challenge'], 'code': code}
    ok('SMTP-backed registration creates isolated verified accounts; no fixture users leak')
    a, b, g, d, e = [users[k]['client'] for k in 'abgde']
    a.request('/api/auth/register', {'email': users['a']['email'], 'name': '重放', 'password': PASSWORD, 'challenge': users['a']['challenge'], 'code': users['a']['code']}, expected=400)
    for left, right in [('a','b'), ('a','g'), ('a','d'), ('b','g')]:
        sender, receiver = users[left]['client'], users[right]['client']
        sender.request('/api/friends/invite', {'email': users[right]['email']})
        pending = next(i for i in receiver.state(week)['invites'] if i['from'] == users[left]['id'] and i['to'] == users[right]['id'] and i['status'] == 'pending')
        assert users[left]['id'] not in [p[1] for p in receiver.state(week)['friendships']]
        receiver.request('/api/friends/reply', {'id': pending['id'], 'accept': True})
        assert users[right]['id'] in [pair[1] for pair in sender.state(week)['friendships']]
    ok('invitations require recipient acceptance and then create mutual friendship')
    for user in users.values():
        for date in [day, next_day]: user['client'].request('/api/availability', {'start': at(date, '09:00'), 'end': at(date, '23:00')})
    b.request('/api/activities', {'title': '和顾川喝茶', 'start': at(day,'09:00'), 'end': at(day,'14:00'), 'place': '青山茶室', 'notes': '只有顾川可读', 'publishName': False, 'publicName': '', 'detailUsers': [users['g']['id']]})
    hidden = next(x for x in a.state(week)['calendars'][users['b']['id']] if x['start'].startswith(day.isoformat()))
    assert hidden['title'] == '忙碌' and not hidden['readable'] and 'place' not in hidden and 'notes' not in hidden and 'requester' not in hidden
    shared = next(x for x in g.state(week)['calendars'][users['b']['id']] if x['title'] == '和顾川喝茶')
    assert shared['readable'] and shared['place'] == '青山茶室'
    assert users['b']['id'] not in e.state(week)['calendars']
    a.request('/api/bookings', {'owner': users['b']['id'], 'title': '不能约到私密忙碌', 'start': at(day,'10:30'), 'end': at(day,'11:30'), 'clientKey': str(uuid.uuid4())}, expected=400)
    ok('server-side activity projection enforces private busy time and non-friend isolation')
    def booking(client, owner, title, date, start, end):
        body = {'owner': users[owner]['id'], 'title': title, 'start': at(date,start), 'end': at(date,end), 'place': '美术馆入口', 'notes': '期待见面', 'clientKey': str(uuid.uuid4())}
        client.request('/api/bookings',body)
        row = next(x for x in client.state(week)['bookings'] if x['title'] == title)
        return row['id'], body
    first, body = booking(a,'b','一起去看新展',day,'14:30','16:30')
    second, _ = booking(a,'g','跨主人冲突请求',day,'15:30','16:30')
    third, _ = booking(d,'a','跨角色冲突请求',day,'14:30','16:30')
    a.request('/api/bookings',body)
    assert sum(x['id'] == first for x in a.state(week)['bookings']) == 1
    e.request('/api/bookings/' + first, expected=403)
    e.request('/api/bookings/reply', {'id': first,'accept':True}, expected=403)
    b.request('/api/bookings/reply', {'id':first,'accept':True})
    status = {x['id']:x['status'] for x in a.state(week)['bookings']}
    assert status[first] == 'confirmed' and status[second] == status[third] == 'expired'
    b.request('/api/bookings/reply', {'id':first,'accept':True})
    ok('idempotent submission/confirmation and cross-role conflicting pending invalidation')
    b.request('/api/activities/visibility', {'id':'activity-'+first,'publishName':True,'publicName':'看展','detailUsers':[]})
    assert a.request('/api/bookings/' + first)['revision'] == 1
    assert next(x for x in a.state(week)['calendars'][users['b']['id']] if x['id']=='activity-'+first)['readable']
    b.request('/api/proposals', {'booking':first,'kind':'change','start':at(day,'16:30'),'end':at(day,'18:30'),'reason':'晚两个小时见面'})
    proposal = next(x for x in a.state(week)['proposals'] if x['booking']==first and x['status']=='pending')
    assert a.request('/api/bookings/'+first)['revision'] == 1
    b.request('/api/proposals/reply', {'id':proposal['id'],'accept':True}, expected=403)
    a.request('/api/proposals/reply', {'id':proposal['id'],'accept':True})
    detail = a.request('/api/bookings/'+first)
    assert detail['revision'] == 2 and len(detail['versions']) == 2 and detail['versions'][1]['previous']
    assert detail['versions'][0]['start'] != detail['versions'][1]['start']
    a.request('/api/bookings',body)  # same original client key still safe after approved reschedule
    ok('mandatory requester detail access and persistent proposal approval append an immutable version chain')
    a.request('/api/proposals', {'booking':first,'kind':'cancel','reason':'商量取消'})
    cancellation = next(x for x in b.state(week)['proposals'] if x['booking']==first and x['status']=='pending')
    assert any(x['id']=='activity-'+first for x in a.state(week)['calendars'][users['a']['id']])
    b.request('/api/proposals/reply', {'id':cancellation['id'],'accept':True})
    assert a.request('/api/bookings/'+first)['status']=='cancelled'
    assert not any(x['id']=='activity-'+first for x in a.state(week)['calendars'][users['a']['id']])
    ok('cancellation approval alone releases time while preserving booking versions')
    c1,_ = booking(a,'b','并发确认甲',next_day,'09:30','10:30')
    c2,_ = booking(d,'a','并发确认乙',next_day,'09:30','10:30')
    def accept(pair):
        client, bid=pair
        request=urllib.request.Request(BASE+'/api/bookings/reply',data=json.dumps({'id':bid,'accept':True}).encode(),headers={'Content-Type':'application/json','Origin':BASE,'X-CSRF-Token':client.csrf})
        try:response=client.http.open(request,timeout=20)
        except urllib.error.HTTPError as err:response=err
        result=json.load(response)
        return response.status,result
    with concurrent.futures.ThreadPoolExecutor(2) as executor: outcomes=list(executor.map(accept,[(b,c1),(a,c2)]))
    assert sorted(x[0] for x in outcomes)==[200,409],outcomes
    state=a.state(week);assert sum(x['status']=='confirmed' for x in state['bookings'] if x['id'] in [c1,c2])==1
    ok('actual concurrent MySQL confirmation allows exactly one conflicting appointment')
    a.request('/api/preferences',{'timezone':'Asia/Tokyo','visibility':'public-name'},expected=403,headers={'X-CSRF-Token':''})
    a.request('/api/preferences',{'timezone':'Asia/Tokyo','visibility':'public-name'},expected=403,headers={'Origin':'https://attacker.example'})
    a.request('/api/bookings/reply',{'id':'','accept':True},expected=400)
    a.request('/api/notifications/read',{'all':False},expected=400)
    ok('CSRF, cross-origin, missing-target and unauthorised operations are rejected')
    a.request('/api/auth/logout',{})
    a.request('/api/home',expected=401)
    a.request('/api/auth/password',{'email':users['a']['email'],'password':PASSWORD})
    a.state(week)
    ok('logout revokes session and real password authentication restores same account')
    check_agent(BASE, MAIL, users, day, week, {key: {value['code']} for key, value in users.items()}, ok)
    fixture={'base':BASE,'week':week,'day':day.isoformat(),'nextDay':next_day.isoformat(),'password':PASSWORD,'users':{key:{k:v for k,v in value.items() if k in ['id','email']} for key,value in users.items()},'booking':first,'concurrent':[c1,c2],'results':results}
    (OUTPUT/'live-fixtures.json').write_text(json.dumps(fixture,ensure_ascii=False,indent=2),encoding='utf-8')
    print('Live API scenarios:',len(results),flush=True)

if __name__=='__main__':run()
