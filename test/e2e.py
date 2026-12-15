#!/usr/bin/env python3
"""End-to-end test. Run as root ON A THROWAWAY SERVER with the panel installed:

    python3 test/e2e.py https://127.0.0.1:PORT ENTRANCE ADMIN_PASSWORD

It installs real software through the API and checks that it works
(websites, PHP, SQL, mail in both directions, FTP, SSH users).
"""
import base64, ftplib, http.cookiejar, imaplib, io, json, os, poplib, smtplib, ssl, subprocess, sys, time, urllib.error, urllib.request
from email.message import EmailMessage

base, entrance, pw = sys.argv[1:4]
ctx = ssl._create_unverified_context()
op = urllib.request.build_opener(urllib.request.HTTPSHandler(context=ctx), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
csrf, failed = '', []


def call(method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    r = urllib.request.Request(base + path, data=data, method=method, headers={'Content-Type': 'application/json', 'X-CSRF-Token': csrf})
    try:
        with op.open(r, timeout=120) as resp:
            b = resp.read()
            return resp.status, json.loads(b) if b[:1] in b'{["tfn' else b
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors='replace')


def check(name, ok, info=''):
    print(('  ok   ' if ok else '  FAIL ') + name + ('' if ok else f'  -> {info}'), flush=True)
    if not ok:
        failed.append(name)
    return ok


def task(name, method, path, body=None):
    st, r = call(method, path, body if body is not None else {})
    if st != 202:
        return check(name, False, (st, r))
    t0 = time.time()
    while time.time() - t0 < 1500:
        _, t = call('GET', f"/api/tasks/{r['id']}")
        if t['status'] != 'running':
            return check(f'{name} ({time.time() - t0:.0f}s)', t['status'] == 'success', json.dumps(t)[-1500:])
        time.sleep(1)
    return check(name, False, 'timeout')


def ok(name, method, path, body=None, want=(200, 201)):
    st, r = call(method, path, body)
    check(name, st in want, (st, r))
    return r


def http(host, path='/', scheme='http', port=80):
    r = urllib.request.Request(f'{scheme}://127.0.0.1:{port}{path}', headers={'Host': host})
    try:
        with urllib.request.urlopen(r, context=ctx if scheme == 'https' else None, timeout=20) as x:
            return x.status, x.read().decode(errors='replace')
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors='replace')
    except OSError as e:
        return 0, str(e)


def sh(*a):
    p = subprocess.run(a, capture_output=True, text=True)
    return p.returncode, p.stdout + p.stderr


call('GET', '/' + entrance)
st, r = call('POST', '/api/auth/login', {'username': 'admin', 'password': pw})
assert st == 200, (st, r)
csrf = r['csrf']

print('== web server + websites')
task('install nginx', 'POST', '/api/software/nginx/install')
st, r = call('POST', '/api/software/apache/install', {})
time.sleep(2)
sw = {x['id']: x for x in call('GET', '/api/software')[1]}
check('apache refused while nginx runs', not sw['apache']['installed'] and sw['nginx']['running'], sw)
site = {'domains': ['static.test'], 'type': 'static', 'upstream': '', 'root': 'public_html', 'php_version': '', 'ssl': False, 'force_https': False, 'max_body_mb': 64}
task('static site', 'PUT', '/api/sites/static-test', site)
check('folder /srv/www/static.test/public_html', os.path.isdir('/srv/www/static.test/public_html'))
check('static site serves', 'static.test' in http('static.test')[1], http('static.test'))
ok('panel reports folder', 'GET', '/api/sites')

print('== PHP + MariaDB + phpMyAdmin')
task('phpMyAdmin (brings MariaDB + PHP)', 'POST', '/api/software/phpmyadmin/install')
php = [v['version'] for v in call('GET', '/api/runtimes/installed')[1].get('php', [])]
check('PHP installed', bool(php), php)
s, b = http('x', '/', 'https', 8090)
check('phpMyAdmin login page', s == 200 and 'phpMyAdmin' in b and 'pma_username' in b, (s, b[:400]))
check('phpMyAdmin hides internals', http('x', '/config.inc.php', 'https', 8090)[1].strip() == '' and http('x', '/templates/', 'https', 8090)[0] == 403, http('x', '/templates/', 'https', 8090))
task('PHP site', 'PUT', '/api/sites/php-test', {**site, 'domains': ['php.test'], 'type': 'php', 'php_version': (php or ['8.3'])[0]})
open('/srv/www/php.test/public_html/i.php', 'w').write('<?php echo "php-".get_current_user()."-".posix_getuid();')
check('PHP runs as the site user', http('php.test', '/i.php')[1].startswith('php-') and not http('php.test', '/i.php')[1].endswith('-0'), http('php.test', '/i.php'))
d = ok('create database', 'POST', '/api/databases/mariadb', {'name': 'shop', 'user': 'shop', 'password': ''})
u = ok('create SQL user', 'POST', '/api/databases/mariadb/users', {'user': 'reader', 'password': ''})
q = lambda: sh('mariadb', '-ureader', f"-p{u['password']}", 'shop', '-e', 'select 1')
check('no access before grant', q()[0] != 0)
ok('grant', 'POST', '/api/databases/mariadb/user/reader/grant', {'database': 'shop'})
check('access after grant', q()[0] == 0, q())
check('grants listed', 'shop' in call('GET', '/api/databases/mariadb')[1]['grants'].get('reader', []), call('GET', '/api/databases/mariadb'))
ok('revoke', 'POST', '/api/databases/mariadb/user/reader/grant', {'database': 'shop', 'revoke': True})
check('no access after revoke', q()[0] != 0)

print('== switch nginx -> Apache')
task('remove nginx', 'POST', '/api/software/nginx/uninstall')
task('install Apache', 'POST', '/api/software/apache/install')
check('static site moved', 'static.test' in http('static.test')[1], http('static.test'))
check('PHP site moved', http('php.test', '/i.php')[1].startswith('php-'), http('php.test', '/i.php'))
check('phpMyAdmin moved', 'pma_username' in http('x', '/', 'https', 8090)[1], http('x', '/', 'https', 8090)[1][:300])
srv = subprocess.Popen([sys.executable, '-m', 'http.server', '3999', '--bind', '127.0.0.1', '--directory', '/srv/www/static.test'])
task('proxy site (bare host:port)', 'PUT', '/api/sites/proxy-test', {**site, 'domains': ['proxy.test'], 'type': 'proxy', 'upstream': '127.0.0.1:3999', 'root': ''})
check('proxy works on Apache', 'public_html' in http('proxy.test')[1], http('proxy.test'))
srv.kill()

print('== mail')
task('install mail server', 'POST', '/api/software/mail/install', {'hostname': 'mail.example.test'})
ok('add domain', 'POST', '/api/mail/domains', {'address': 'example.test'})
a = ok('mailbox alice', 'POST', '/api/mail/boxes', {'address': 'alice@example.test', 'password': '', 'quota_mb': 100})
b_ = ok('mailbox bob', 'POST', '/api/mail/boxes', {'address': 'bob@example.test', 'password': '', 'quota_mb': 0})
ok('alias', 'POST', '/api/mail/aliases', {'address': 'sales@example.test', 'dest': 'bob@example.test'})
time.sleep(2)


def mail(to, subject):
    m = EmailMessage()
    m['From'], m['To'], m['Subject'] = 'alice@example.test', to, subject
    m.set_content('hello')
    return m


try:
    with smtplib.SMTP('127.0.0.1', 587, timeout=20) as s:
        s.starttls(context=ctx)
        s.login('alice@example.test', a['password'])
        s.send_message(mail('bob@example.test', 'via-587'))
    check('send on 587', True)
    with smtplib.SMTP_SSL('127.0.0.1', 465, context=ctx, timeout=20) as s:
        s.login('alice@example.test', a['password'])
        s.send_message(mail('sales@example.test', 'via-alias'))
    check('send on 465', True)
except Exception as e:
    check('authenticated sending', False, repr(e))
try:
    with smtplib.SMTP('127.0.0.1', 25, timeout=20) as s:
        s.sendmail('x@outside.test', ['bob@example.test'], 'Subject: inbound-25\n\nhi')
    check('receive on 25', True)
except Exception as e:
    check('receive on 25', False, repr(e))
ip = sh('hostname', '-I')[1].split()[0]
try:
    with smtplib.SMTP(ip, 25, timeout=20) as s:
        s.sendmail('x@outside.test', ['victim@gmail.com'], 'Subject: relay\n\nhi')
    check('not an open relay', False, 'relay accepted')
except smtplib.SMTPRecipientsRefused:
    check('not an open relay', True)
try:
    with smtplib.SMTP(ip, 587, timeout=20) as s:
        s.starttls(context=ctx)
        s.sendmail('x@outside.test', ['bob@example.test'], 'Subject: no\n\nhi')
    check('587 needs a login', False)
except (smtplib.SMTPRecipientsRefused, smtplib.SMTPSenderRefused):
    check('587 needs a login', True)
time.sleep(4)
try:
    i = imaplib.IMAP4_SSL('127.0.0.1', 993, ssl_context=ctx)
    i.login('bob@example.test', b_['password'])
    i.select('INBOX')
    ids = i.search(None, 'ALL')[1][0].split()
    body = b''.join(i.fetch(n, '(RFC822)')[1][0][1] for n in ids)
    for sub in (b'via-587', b'via-alias', b'inbound-25'):
        check('IMAP received ' + sub.decode(), sub in body, sh('journalctl', '-u', 'postfix*', '-n', '30', '--no-pager')[1][-1500:])
    check('outgoing mail is DKIM-signed', b'DKIM-Signature' in body and b'd=example.test' in body)
    p = poplib.POP3_SSL('127.0.0.1', 995, context=ctx)
    p.user('bob@example.test')
    p.pass_(b_['password'])
    check('POP3', p.stat()[0] == len(ids), p.stat())
except Exception as e:
    check('IMAP/POP3', False, repr(e))
m = ok('mail status', 'GET', '/api/mail')
check('DNS records', {r['note'] for r in m['domains'][0]['records']} == {'host', 'mx', 'spf', 'dkim', 'dmarc'} and 'p=' in [r for r in m['domains'][0]['records'] if r['note'] == 'dkim'][0]['value'], m['domains'])
ok('relay on', 'PUT', '/api/mail/relay', {'host': 'smtp.relay.test', 'port': 587, 'user': 'u', 'password': 'p'})
check('relay set, password hidden', '[smtp.relay.test]:587' in sh('postconf', 'relayhost')[1] and not call('GET', '/api/mail')[1]['relay'].get('password'))
ok('relay off', 'PUT', '/api/mail/relay', {'host': '', 'port': 587, 'user': ''})
check('direct again', sh('postconf', '-h', 'relayhost')[1].strip() == '')

print('== FTP')
task('install FTP', 'POST', '/api/software/ftp/install')
f = ok('FTP account', 'POST', '/api/ftp', {'name': 'webby', 'password': '', 'owner': 'site-static-test'})
try:
    c = ftplib.FTP_TLS(context=ctx, timeout=20)
    c.connect('127.0.0.1', 21)
    c.login('webby', f['password'])
    c.prot_p()
    c.cwd('public_html')
    c.storbinary('STOR up.txt', io.BytesIO(b'from-ftp'))
    check('FTP is locked to the site', 'etc' not in c.nlst('/'), c.nlst('/'))
    c.close()
    check('uploaded file is served', http('static.test', '/up.txt')[1] == 'from-ftp', http('static.test', '/up.txt'))
except Exception as e:
    check('FTP session', False, repr(e))

print('== SSH')
if not sw['ssh']['installed']:
    task('install SSH', 'POST', '/api/software/ssh/install')
sh('rm', '-f', '/root/k', '/root/k.pub')
sh('ssh-keygen', '-q', '-t', 'ed25519', '-N', '', '-f', '/root/k')
cfg = call('GET', '/api/ssh')[1]['config']
st, r = call('PUT', '/api/ssh', {**cfg, 'password_auth': False, 'permit_root_login': 'no'})
check('lockout refused', st != 200, r)
key = open('/root/k.pub').read()
ok('user with key + sudo', 'POST', '/api/ssh/users', {'name': 'dev', 'password': '', 'sudo': True, 'key': key})
ok('harden + change port', 'PUT', '/api/ssh', {**cfg, 'port': 2222, 'password_auth': False, 'permit_root_login': 'no'})
time.sleep(1)
login = lambda: sh('ssh', '-i', '/root/k', '-p', '2222', '-o', 'StrictHostKeyChecking=no', '-o', 'UserKnownHostsFile=/dev/null', '-o', 'BatchMode=yes', 'dev@127.0.0.1', 'id -un')
check('SSH login on the new port', 'dev' in login()[1].split(), login())
c2 = call('GET', '/api/ssh')[1]['config']
check('settings are effective', c2['port'] == 2222 and not c2['password_auth'] and c2['permit_root_login'] == 'no', c2)
for name, (me, pa, bo) in {'last admin not deletable': ('DELETE', '/api/ssh/users/dev', None), 'last admin not lockable': ('PUT', '/api/ssh/users/dev', {'locked': True}), 'last key not deletable': ('DELETE', '/api/ssh/users/dev/keys/0', None)}.items():
    st, r = call(me, pa, bo)
    check(name, st != 200, r)
ok('second user', 'POST', '/api/ssh/users', {'name': 'tmpuser', 'password': '', 'sudo': False, 'key': key})
sshtmp = lambda: sh('ssh', '-i', '/root/k', '-p', '2222', '-o', 'StrictHostKeyChecking=no', '-o', 'UserKnownHostsFile=/dev/null', '-o', 'BatchMode=yes', 'tmpuser@127.0.0.1', 'true')[0]
check('second user logs in', sshtmp() == 0)
ok('block it', 'PUT', '/api/ssh/users/tmpuser', {'locked': True})
check('blocked user cannot log in with a key', sshtmp() != 0)
ok('delete it', 'DELETE', '/api/ssh/users/tmpuser?home=1')

print('== panel users, domains')
ok('create panel user', 'POST', '/api/users', {'username': 'second', 'password': 'a-long-password'})
us = {x['username']: x['id'] for x in call('GET', '/api/users')[1]}
check('own account protected', call('DELETE', f"/api/users/{us['admin']}")[0] == 400)
ok('delete panel user', 'DELETE', f"/api/users/{us['second']}")
ok('domain check', 'GET', '/api/domains/check?domain=example.com')

print('== removing database software keeps data')
task('PostgreSQL', 'POST', '/api/software/postgresql/install')
ok('pg database', 'POST', '/api/databases/postgresql', {'name': 'keepme', 'user': 'keepme', 'password': ''})
task('remove PostgreSQL (keep data)', 'POST', '/api/software/postgresql/uninstall', {'purge': False})
task('PostgreSQL again', 'POST', '/api/software/postgresql/install')
check('data survived', any(x['name'] == 'keepme' for x in call('GET', '/api/databases/postgresql')[1]['databases']), call('GET', '/api/databases/postgresql'))

print('\nFAILED: ' + ', '.join(failed) if failed else '\nALL PASSED')
sys.exit(bool(failed))
