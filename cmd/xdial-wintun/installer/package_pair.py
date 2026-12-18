"""Package Employee locally using an authorized, credential-free Mac seed."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import zipfile

root = Path(__file__).resolve().parents[3]
os.chdir(root)
cmd = Path('cmd/xdial-wintun')
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--seed', type=Path, default=os.getenv('XDIAL_SEED_PROFILE_FILE'))
parser.add_argument('--rules', type=Path, help='Mac SeedProfile/RuleSets directory')
parser.add_argument('--out', type=Path, default=Path('build/editions'))
parser.add_argument('--check', action='store_true')
parser.add_argument('--include-public', action='store_true',
                    help='Also package Public. Both editions are always tested.')
args = parser.parse_args()
if not args.seed and os.getenv('XDIAL_PRIVATE_CONFIG_DIR'):
    args.seed = Path(os.environ['XDIAL_PRIVATE_CONFIG_DIR']) / 'Seed.json'
if not args.seed:
    candidates = list(Path('/Applications/XDial.app/Contents/Resources/SeedProfile').glob('*.json'))
    if len(candidates) != 1:
        parser.error('Supply one authorized employee seed with --seed')
    args.seed = candidates[0]
preset = json.loads(args.seed.read_bytes())
profile = preset['profile']
regions = preset.get('region_scenarios', {})
scene_ids = {s['id'] for s in profile['scenarios']}
if not isinstance(regions, dict) or any((code != '*' and not (len(code)==2 and code.isascii() and code.isalpha() and code.isupper())) or target not in scene_ids for code,target in regions.items()):
    parser.error('Invalid employee region mapping')
# Only the preset profile is compiled. Never import an installed user library.
if profile.get('subscriptions') or any(line['type'] not in ('direct','vpn') or
        set(line)-{'id','name','type','enabled','vpn_server','verified'} for line in profile['lines']):
    parser.error('Expected a direct/VPN preset with no subscriptions or account fields')

def validate(value):
    if isinstance(value, dict):
        for k, v in value.items():
            if any(x in k.lower() for x in ('password','secret','username','token','private_key','credential')):
                parser.error('Account fields are forbidden in presets')
            validate(v)
    elif isinstance(value, list):
        for v in value:
            validate(v)
validate(profile)
rules_dir = args.rules or args.seed.parent / 'RuleSets'
if not args.rules and not rules_dir.exists() and args.seed.parent == Path('/Applications/XDial.app/Contents/Resources/SeedProfile'):
    rules_dir = args.seed.parents[2] / 'PlugIns/XDialStoreProxy.appex/Contents/Resources/SeedProfile/RuleSets'
resources = {}
for rule in profile['rule_sets']:
    if rule['type'] != 'url' or not rule.get('enabled', True):
        continue
    manifest = json.loads((rules_dir / 'manifest.json').read_bytes())
    url = rule['url']
    filename = manifest.get(url, '')
    path = rules_dir / filename
    if (not filename.endswith('.srs') or path.name != filename or path.is_symlink()
            or not path.is_file() or not 0 < path.stat().st_size <= 16 << 20):
        parser.error('Missing or invalid bundled SRS resource')
    resources[url] = base64.b64encode(path.read_bytes()).decode('ascii')
seed = json.dumps(profile,ensure_ascii=False,separators=(',',':'))
tags = ['-tags','with_gvisor,with_utls']
rev = subprocess.check_output(['git','rev-parse','HEAD'],text=True).strip()
short = rev[:7]
sha = lambda b: hashlib.sha256(b).hexdigest()
os.umask(0o077)
with tempfile.TemporaryDirectory(dir='build') as directory:
    work = Path(directory).resolve()
    source = work/'private.go'
    source.write_text('package main\nconst employeeProfile = '+json.dumps(seed,ensure_ascii=False)+'\n')
    with source.open('a') as f:
        print('var employeeRegions = map[string]string'+json.dumps(regions,ensure_ascii=False),file=f)
        print('var employeeRules = map[string]string'+json.dumps(resources,ensure_ascii=False),file=f)
    overlay = work/'overlay.json'
    overlay.write_text(json.dumps({'Replace':{str(root/cmd/'edition.go'):str(source)}}))
    modes = [('Public','公版',[]),('Employee','员工版',['-overlay='+str(overlay)])]
    for mode, label, flags in modes:
        subprocess.run(['go','test','-count=1','-run','^TestHomeEdition$','-v',*tags,*flags,'./'+str(cmd)],check=True)
    if args.check:
        raise SystemExit(0)
    if subprocess.check_output(['git','status','--porcelain']):
        parser.error('Build only from a clean checkout')
    out = args.out.resolve()
    out.mkdir(parents=True,exist_ok=True)
    env = dict(os.environ,GOOS='windows',GOARCH='amd64',CGO_ENABLED='0')
    def build(path,flags,extra):
        subprocess.run(['go','build','-buildvcs=false','-trimpath','-ldflags=-buildid= '+extra+'-X main.buildRevision='+rev,*tags,*flags,'-o',str(path),'./'+str(cmd)],env=env,check=True)
        data = path.read_bytes()
        if (rev.encode() not in data or (seed.encode() in data) != bool(flags)
                or any((value.encode() in data) != bool(flags) for value in resources.values())):
            raise RuntimeError('Edition isolation or revision check failed')
        return data
    cli = build(work/'cli.exe',[],'')
    print('CLI',sha(cli),flush=True)
    for mode,label,flags in modes:
        if mode == 'Public' and not args.include_public:
            continue
        name = 'XDial-Wintun-'+mode+'-'+short
        gui = work/'xdial-wintun-tray.exe'
        data = build(gui,flags,'-H windowsgui -X main.trayBuild=1 ')
        if sha(data)==sha(cli):
            raise RuntimeError('CLI used as GUI')
        setup = work/(name+'-Setup.exe')
        subprocess.run(['makensis','-V2','-DREV='+mode+'-'+short,'-DEDITION='+label,'-DMODE='+mode,'-DPAYLOAD='+str(gui),'-DSETUP='+str(setup),str(cmd/'installer/service.nsi')],check=True)
        subprocess.run(['7zz','t',str(setup)],stdout=subprocess.DEVNULL,check=True)
        if subprocess.check_output(['7zz','x','-so',str(setup),gui.name])!=data:
            raise RuntimeError('Mismatched installer payload')
        portable = work/(name+'.zip')
        items = {gui.name:data,'COMMIT.txt':(rev+'\n').encode(),'README.md':(cmd/'README.md').read_bytes(),
                 '使用说明.txt':('XDial '+label+' '+short+'\r\n解压后打开托盘。账号 → 确认保存 → 点按拨盘连接。再次点击断开。账号按 Windows 用户加密保存，退出账号可删除。请核对连接提示中的实际范围。\r\n').encode('utf-8-sig')}
        items['SHA256SUMS']=''.join(sha(v)+'  '+k+'\n' for k,v in items.items()).encode()
        with zipfile.ZipFile(portable,'x',compression=zipfile.ZIP_DEFLATED) as z:
            for k,v in items.items():
                z.writestr(k,v)
        with zipfile.ZipFile(portable) as z:
            if z.testzip() or any(z.read(k)!=v for k,v in items.items()):
                raise RuntimeError('Portable verification failed')
        print(mode,'GUI',sha(data),flush=True)
        for f in (setup,portable):
            print(f.name,f.stat().st_size,sha(f.read_bytes()),flush=True)
    for f in work.glob('XDial-Wintun-*'):
        with (out/f.name).open('xb') as dest:
            dest.write(f.read_bytes())
