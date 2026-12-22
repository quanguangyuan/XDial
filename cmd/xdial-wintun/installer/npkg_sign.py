"""Authenticode-sign Windows files in place through the company NPKG service.

Usage: NPKG_HOST=https://<signing host> NPKG_TOKEN_FILE=/path/to/token \
       python3 npkg_sign.py FILE.exe [...]

NPKG signs every .exe and .dll in an uploaded zip with the company
certificate and returns a signed zip. The token is read from the file named
by NPKG_TOKEN_FILE and never appears in arguments or output. Each returned
file replaces the original only after the caller's checks (package_pair.py
proves that nothing but the signature changed).
"""
import io
import json
import os
from pathlib import Path
import sys
import time
import urllib.request
import uuid
import zipfile

HOST = os.environ.get('NPKG_HOST', '').rstrip('/')
LIMIT = 512 << 20
WAIT = 20 * 60


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


opener = urllib.request.build_opener(NoRedirect)


def token():
    if not HOST.startswith('https://') or '/' in HOST[8:]:
        raise SystemExit('NPKG_HOST must be an https:// origin')
    path = os.environ.get('NPKG_TOKEN_FILE', '')
    if not path:
        raise SystemExit('NPKG_TOKEN_FILE is not set')
    value = Path(path).read_text().strip()
    if not value or not value.isascii() or any(c.isspace() for c in value):
        raise SystemExit('Invalid NPKG token file')
    return value


def call(method, path, headers, body=None, limit=1 << 20):
    req = urllib.request.Request(HOST + path, data=body, method=method, headers=headers)
    with opener.open(req, timeout=300) as resp:
        if resp.status != 200 and resp.status != 201:
            raise SystemExit(f'NPKG HTTP {resp.status}')
        data = resp.read(limit + 1)
        if len(data) > limit:
            raise SystemExit('NPKG response too large')
        return data


def upload(auth, files):
    archive = io.BytesIO()
    with zipfile.ZipFile(archive, 'w', zipfile.ZIP_DEFLATED) as z:
        for f in files:
            z.write(f, entry_name(f))
    boundary = uuid.uuid4().hex
    parts = []
    for key, value in (('memo', 'XDial Windows employee build'), ('name', 'XDial Windows'),
                       ('package', 'com.xd.xdial.windows')):
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n'.encode())
    parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="xdial-windows.zip"\r\n'
                 'Content-Type: application/zip\r\n\r\n'.encode() + archive.getvalue() + b'\r\n')
    parts.append(f'--{boundary}--\r\n'.encode())
    data = json.loads(call('POST', '/api/v1/packages/', {**auth, 'Content-Type': 'multipart/form-data; boundary=' + boundary},
                           b''.join(parts)))
    package = data.get('id')
    if not isinstance(package, int):
        raise SystemExit('NPKG upload returned no package id')
    return package


def wait(auth, package):
    until = time.monotonic() + WAIT
    while time.monotonic() < until:
        info = json.loads(call('GET', f'/api/v1/packages/{package}/', auth))
        status, signed = info.get('sign_status'), info.get('sign_file') or ''
        if status in ('completed', 'signed') and signed.startswith('/uploads/') and '..' not in signed:
            return signed
        if status in ('failed', 'not_required'):
            raise SystemExit(f'NPKG signing {status} for package {package}')
        time.sleep(5)
    raise SystemExit(f'NPKG signing timed out for package {package}')


def entry_name(f):
    # NPKG only signs .exe and .dll entries. makensis hands !uninstfinalize a
    # temporary uninstaller without that suffix, so it travels as <name>.exe.
    return f.name if f.suffix.lower() in ('.exe', '.dll') else f.name + '.exe'


def main(paths):
    files = [Path(p).resolve() for p in paths]
    names = [entry_name(f) for f in files]
    if not files or len(set(names)) != len(names) or any(not f.is_file() for f in files):
        raise SystemExit('Pass distinct Windows executables')
    for f in files:
        with open(f, 'rb') as fh:
            if fh.read(2) != b'MZ':
                raise SystemExit(f'{f.name} is not a Windows executable')
    auth = {'Authorization': 'Token ' + token()}
    package = upload(auth, files)
    data = call('GET', wait(auth, package), auth, limit=LIMIT)
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        entries = {Path(n).name: n for n in z.namelist() if not n.endswith('/')}
        if sorted(entries) != sorted(names):
            raise SystemExit('NPKG returned different files')
        for f, name in zip(files, names):
            out = f.with_name(f.name + '.signed')
            out.write_bytes(z.read(entries[name]))
            os.replace(out, f)
    print(f'NPKG signed {len(files)} file(s) in package {package}', file=sys.stderr)


if __name__ == '__main__':
    main(sys.argv[1:])
