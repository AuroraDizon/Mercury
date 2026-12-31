"""Builds the Android app, on Windows or Linux. Needs Go, Python 3 with Pillow, a JDK (17 or newer) and, from
Google's Android SDK, the build tools (35) and platform android-35.

    python android/build.py --tools BUILD_TOOLS --platform android-35 --jdk JDK --keys FOLDER

--keys: the folder with key.jks and key.pass. They are only read. Without it the app is signed with a
throwaway key, for trying it on an emulator: such an app can't replace the real one. --test lets a computer
look inside the app's window; never give such a build to anyone.
"""
import argparse, glob, os, re, shutil, subprocess, sys, tempfile, zipfile
from concurrent.futures import ThreadPoolExecutor
from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
MANIFEST = open(os.path.join(HERE, 'AndroidManifest.xml'), encoding='utf8').read()
NAME = re.search(r'android:label="(\w+)"', MANIFEST)[1]
o = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
for n in ('tools', 'platform', 'jdk'):
    o.add_argument('--' + n, required=True)
o.add_argument('--keys')
o.add_argument('--test', action='store_true')
o.add_argument('--out', default=os.path.join(HERE, 'out', NAME + '.apk'))
o = o.parse_args()
version = re.search(r'appVersion\s*=\s*"([\d.]+)"', open(os.path.join(HERE, '..', 'main.go'), encoding='utf8').read())[1]
if f'versionName="{version}"' not in MANIFEST:
    sys.exit(f'main.go says {version}, but AndroidManifest.xml has another version')
os.environ['JAVA_HOME'] = o.jdk
EXE = '.exe' if os.name == 'nt' else ''
java, tool = lambda n: os.path.join(o.jdk, 'bin', n + EXE), lambda n: os.path.join(o.tools, n + EXE)
ANDROID = os.path.join(o.platform, 'android.jar')


def run(*a, **k):
    r = subprocess.run([str(x) for x in a], capture_output=True, text=True, **k)
    if r.returncode:
        sys.exit(f'{os.path.basename(str(a[0]))} failed:\n{(r.stdout + r.stderr)[-6000:]}')
    return r.stdout


# The program goes along whole. Android calls a program in an app a library. Nearly all phones are arm64:
# they get a second one, built for plain Linux, in case the first won't start.
ENGINES = [('arm64-v8a', 'android', 'arm64', 'libengine.so'), ('arm64-v8a', 'linux', 'arm64', 'libengine2.so'),
           ('armeabi-v7a', 'linux', 'arm', 'libengine.so'), ('x86_64', 'linux', 'amd64', 'libengine.so')]
work = tempfile.mkdtemp(prefix='apk-')
try:
    j = lambda *p: os.path.join(work, *p)
    os.makedirs(os.path.dirname(os.path.abspath(o.out)), exist_ok=True)
    for d in ('gen', 'obj', 'dex'):
        os.makedirs(j(d))

    def engine(e):
        abi, goos, arch, name = e
        run('go', 'build', '-trimpath', '-ldflags', '-s -w', '-o', j('lib', abi, name), '.', cwd=os.path.join(HERE, '..'),
            env={**os.environ, 'CGO_ENABLED': '0', 'GOOS': goos, 'GOARCH': arch, 'GOARM': '7'})
        return f'lib/{abi}/{name}'
    with ThreadPoolExecutor() as pool:
        engines = pool.map(engine, ENGINES)
        # the icon in every size, and once more with room around it for the round and square cut-outs
        shutil.copytree(os.path.join(HERE, 'res'), j('res'))
        icon = Image.open(os.path.join(HERE, '..', 'icon.png')).convert('RGBA')
        for name, px in dict(mdpi=48, hdpi=72, xhdpi=96, xxhdpi=144, xxxhdpi=192).items():
            os.makedirs(j('res', 'mipmap-' + name))
            icon.resize((px, px), Image.LANCZOS).save(j('res', 'mipmap-' + name, 'icon.png'))
        fore = Image.new('RGBA', (432, 432))
        fore.alpha_composite(icon.resize((264, 264), Image.LANCZOS), (84, 84))
        fore.save(j('res', 'mipmap-xxxhdpi', 'fore.png'))
        run(tool('aapt2'), 'compile', '--dir', j('res'), '-o', j('res.zip'))
        run(tool('aapt2'), 'link', *(['--debug-mode'] if o.test else []), '-I', ANDROID, '--manifest', os.path.join(HERE, 'AndroidManifest.xml'), '-o', j('app.apk'), '--java', j('gen'), j('res.zip'))
        src = glob.glob(os.path.join(HERE, 'src', '**', '*.java'), recursive=True)
        run(java('javac'), '-nowarn', '-encoding', 'UTF-8', '--release', '11', '-Xlint:-options', '-classpath', ANDROID, '-d', j('obj'), *src)
        run(java('java'), '-cp', os.path.join(o.tools, 'lib', 'd8.jar'), 'com.android.tools.r8.D8', '--release', '--min-api', re.search(r'minSdkVersion="(\d+)"', MANIFEST)[1], '--lib', ANDROID, '--output', j('dex'),
            *glob.glob(j('obj', '**', '*.class'), recursive=True))
        with zipfile.ZipFile(j('app.apk'), 'a') as z:
            z.write(j('dex', 'classes.dex'), 'classes.dex', zipfile.ZIP_DEFLATED)
            for name in engines:
                z.write(j(*name.split('/')), name, zipfile.ZIP_DEFLATED)
    run(tool('zipalign'), '-f', '-P', '16', '4', j('app.apk'), j('aligned.apk'))
    if o.keys:
        ks, pw = os.path.join(o.keys, 'key.jks'), open(os.path.join(o.keys, 'key.pass')).read().strip()
    else:
        ks, pw = j('try.jks'), 'throwaway'
        run(java('keytool'), '-genkeypair', '-keystore', ks, '-alias', 'try', '-keyalg', 'RSA', '-keysize', '2048', '-validity', '30', '-storepass', pw, '-keypass', pw, '-dname', 'CN=Try')
    os.environ['APK_PASS'] = pw  # not on the command line, where other programs can see it
    signer = [java('java'), '-jar', os.path.join(o.tools, 'lib', 'apksigner.jar')]
    run(*signer, 'sign', '--ks', ks, '--ks-pass', 'env:APK_PASS', '--key-pass', 'env:APK_PASS', '--v4-signing-enabled', 'false', '--out', o.out, j('aligned.apk'))
    print('signed by', re.search(r'SHA-256 digest: (\w+)', run(*signer, 'verify', '--print-certs', o.out))[1], '' if o.keys else '(throwaway)')
    print(*[l for l in run(tool('aapt2'), 'dump', 'badging', o.out).splitlines() if re.match('package|sdkVersion|minSdk|target|launchable|native', l)], sep='\n')
    print(o.out, f'{os.path.getsize(o.out) / 1e6:.1f} MB')
finally:
    shutil.rmtree(work, ignore_errors=True)
