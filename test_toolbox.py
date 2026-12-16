import os
import sqlite3
import sys
from pathlib import Path
import subprocess
import tempfile
import unittest

class ToolboxTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name)
        (self.home / 'python3').symlink_to(sys.executable)
        (self.home / 'brew').write_text('''#!/bin/sh
echo '{"formulae":[],"casks":[]}'
''')
        (self.home / 'brew').chmod(0o700)
        self.source = self.home / 'demo'
        self.source.write_text('#!/bin/sh\necho demo\n')
        self.source.chmod(0o700)
        self.target = self.home / '.toolbox/bin/demo'

    def cli(self, *args, success=True):
        result = subprocess.run([Path(__file__).resolve().with_name('toolbox'), *args],
                                env=dict(os.environ, HOME=str(self.home), PATH=str(self.home)), capture_output=True, text=True)
        self.assertEqual(result.returncode == 0, success, result.stderr)
        return result.stdout

    def test_lifecycle(self):
        self.cli('install', self.source)
        self.assertIn('ok', self.cli('list'))
        self.assertIn(str(self.source), self.cli('info', 'demo'))
        self.cli('install', self.source, success=False)
        self.cli('remove', 'demo', '--dry-run')
        self.assertTrue(self.target.exists())
        self.cli('remove', 'demo', '--yes')
        self.assertFalse(self.target.exists())
        self.assertTrue(self.source.exists())
        self.assertIn('remove demo', self.cli('history'))
        self.assertEqual('', self.cli('list'))

    def test_protection(self):
        self.cli('install', self.source, '--name', '../demo', success=False)
        self.cli('install', self.source)
        self.target.write_text('changed')
        self.cli('remove', 'demo', '--yes', success=False)
        self.target.unlink()
        self.target.symlink_to(self.source)
        self.cli('remove', 'demo', '--yes', success=False)
        self.assertTrue(self.target.is_symlink())

class PackageTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        home = Path(temp.name)
        self.log = home / 'calls'
        self.env = dict(os.environ, HOME=str(home), PATH=str(home) + os.pathsep + os.environ['PATH'])
        self.env.update(PATH=str(home), PYTHONPATH=str(home))
        (home / 'python3').symlink_to(sys.executable)
        (home / 'sitecustomize.py').write_text("""
import urllib.request, urllib.error, os
def offline(url, **kwargs):
    if os.getenv('OFFLINE'):
        raise OSError('offline')
    raise urllib.error.HTTPError(url, 404, 'missing', {}, None)
urllib.request.urlopen = offline
""")
        binary = home / 'brew'
        binary.write_text("""#!/bin/sh
echo "$@" >> "$HOME/calls"
case "$1 $2" in
  "--cellar ") echo "$HOME/Cellar" ;;
  "list --formula") echo "$INSTALLED" ;;
  "search --formula") echo "${RESULTS:-jq}" ;;
  "search --cask") if [ "$BOTH" ]; then echo jq; else echo firefox; fi ;;
  "info --json=v2")
    if [ "$3" = --installed ]; then
      if [ -n "$CATALOG" ]; then echo "$CATALOG"; else echo '{"formulae":[],"casks":[]}'; fi
      exit 0
    fi
    if [ "$3" = --formula ]; then
      echo '{"formulae":[{"tap":"homebrew/core","name":"jq","homepage":"https://github.com/jqlang/jq"}]}'
    else
      echo '{"casks":[{"tap":"homebrew/cask","token":"'"$4"'","homepage":"https://github.com/other/demo"}]}'
    fi ;;
  *) echo "$@"; exit "${FAIL:-0}" ;;
esac
""")
        binary.chmod(0o700)

    def cli(self, *args, code=0, answers=""):
        result = subprocess.run([Path(__file__).resolve().with_name('toolbox'), *args],
                                env=self.env, input=answers, cwd=self.env['HOME'], capture_output=True, text=True)
        self.assertEqual(result.returncode, code, result.stderr)
        return result.stdout.strip()

    def test_packages(self):
        self.assertIn('install --formula homebrew/core/jq', self.cli('install', 'jq', '--yes'))
        self.assertIn('jq', self.cli('list'))
        self.assertIn('homebrew/core/jq [formula]', self.cli('info', 'jq'))
        self.assertIn('brew uninstall --formula homebrew/core/jq', self.cli('remove', 'jq', '--dry-run'))
        self.assertNotIn('uninstall', self.log.read_text())
        self.assertIn('uninstall --formula homebrew/core/jq', self.cli('remove', 'jq', '--yes'))
        self.assertEqual('', self.cli('list'))
        self.assertIn('brew remove jq', self.cli('history'))

    def test_modes(self):
        result = self.cli('search', '--brew', 'editor')
        self.assertIn('jq [brew/formula]', result.replace('  [', ' ['))
        self.assertIn('→ toolbox install --formula jq\n\n  firefox', result)
        self.assertIn('→ toolbox install --cask firefox', result)
        self.assertNotIn('[pdtm]', result)
        self.assertEqual('list --versions', self.cli('list', '--brew'))
        self.cli('install', '--cask', 'firefox', '--yes')
        self.assertIn('uninstall --cask homebrew/cask/firefox', self.cli('remove', 'firefox', '--yes'))
        self.cli('remove', 'python@3.12', '--yes', code=2)
        self.env['CATALOG'] = '{"formulae":[{"name":"python@3.12"}],"casks":[]}'
        self.assertIn('uninstall --formula python@3.12', self.cli('remove', '--brew', 'python@3.12', '--yes'))

    def test_errors(self):
        self.cli('install', '--', '--help', code=2)
        self.cli('install', './missing', code=1)
        self.assertFalse(self.log.exists())
        self.env['FAIL'] = '7'
        self.cli('install', 'jq', '--yes', code=7)
        self.assertEqual('', self.cli('history'))
        self.assertEqual('', self.cli('list'))
        self.env['FAIL'] = '0'
        self.cli('install', 'jq', '--yes')
        self.env['FAIL'] = '7'
        self.cli('remove', 'jq', '--yes', code=7)
        self.assertIn('jq', self.cli('list'))

    def test_selection(self):
        self.cli('install', 'jq', code=2)
        self.cli('install', 'jq', '--owner', 'other', '--yes', code=2)
        self.env['BOTH'] = '1'
        self.cli('install', 'jq', '--yes', code=2)
        self.assertIn('jqlang', self.cli('install', 'jq', '--owner', 'jqlang', '--dry-run'))
        self.assertNotIn('install ', self.log.read_text())
        self.cli('install', 'jq', '--owner', 'jqlang', '--yes')
        self.assertIn('https://github.com/jqlang/jq', self.cli('list'))
        self.cli('install', 'jq', '--owner', 'other', '--yes', code=2)

    def test_pdtm(self):
        home = Path(self.env['HOME'])
        tool = home / 'pdtm'
        tool.write_text('#!/bin/sh\ncase "$1" in\n-version) echo v1;;\n-sp) echo "[INF] Path: $HOME/bin" >&2;;\n*) exit 1;;\nesac\n')
        tool.chmod(0o700)
        self.assertIn('Каталог ещё не создан', self.cli('list', '--pdtm'))
        folder = home / 'bin'
        folder.mkdir()
        (folder / 'notes').touch()
        (folder / 'demo').touch(mode=0o700)
        self.assertIn('v1', self.cli('pdtm'))
        self.assertEqual([f'Каталог PDTM {folder}', 'demo'], self.cli('list', '--pdtm').splitlines())
        self.assertTrue(self.cli('list', '--pdtm', 'DE').endswith('demo'))
        self.assertIn('SHA256', self.cli('info', '--pdtm', 'demo'))
        self.cli('info', '--pdtm', '../pdtm', code=2)
        self.cli('list', '--brew', '--pdtm', code=2)
        self.assertFalse(self.log.exists())

    def test_installed_marker(self):
        self.env['INSTALLED'] = 'jq localonly'
        result = self.cli('search', '--brew', 'jq')
        self.assertIn('[brew/formula] · установлено', result)
        self.assertNotIn('localonly', result)

    def test_spacing(self):
        self.env['RESULTS'] = 'jq            demo\t   editor'
        self.assertEqual([line.strip().replace('  [', ' [') for line in self.cli('search', '--brew', 'x').splitlines() if '[brew/' in line],
                         ['jq [brew/formula]', 'demo [brew/formula]', 'editor [brew/formula]', 'firefox [brew/cask]'])
        self.assertNotIn('\033', self.cli('info', '--formula', 'jq'))

    def test_multi_source(self):
        home = Path(self.env['HOME'])
        self.env['PYTHONPATH'] = str(home)
        (home / 'sitecustomize.py').write_text("""
import io, urllib.request
urllib.request.urlopen = lambda *a, **kw: io.BytesIO(b'{"info":{"version":"1.0","summary":"Demo"}}')
""")
        tool = home / 'pdtm'
        tool.write_text("""#!/bin/sh
case "$1" in
-sp) echo "$HOME/bin" ;;
-duc) echo "  25. jq (not installed)" >&2
      echo "26. jqextra (not supported)" ;;
*) exit 1 ;;
esac
""")
        tool.chmod(0o700)
        self.env['RESULTS'] = 'other jq'
        self.env['BOTH'] = '1'
        result = self.cli('search', 'jq')
        self.assertIn('jq  [pdtm]', result)
        self.assertIn('→ pdtm -i jq', result)
        self.assertNotIn('jqextra', result)
        self.assertLess(result.index('Точные совпадения · 4'), result.index('Другие результаты · 1'))
        self.assertNotIn('\033', result)
        (home / 'bin').mkdir()
        (home / 'bin/jq').touch(mode=0o700)
        self.assertIn('[pdtm] · установлено', self.cli('search', 'jq'))
        self.assertTrue(self.cli('list', '--pdtm', 'JQ').endswith('jq'))
        self.assertIn('Точные совпадения · 1', self.cli('search', '--pdtm', 'JQ'))
        for kind in ('formula', 'cask', 'pip'):
            self.assertIn(f'toolbox install --{kind} jq', result)
        self.assertIn('Demo', result)
        self.assertIn('pypi.org/project/jq/', self.cli('install', '--pip', 'jq', '--dry-run'))
        self.assertFalse((home / '.toolbox/venvs/jq').exists())
        self.cli('install', '--pip', '../jq', '--yes', code=2)

    def test_pip_remove(self):
        self.cli('list')
        root = Path(self.env['HOME']) / '.toolbox'
        env = root / 'venvs/demo'
        env.mkdir(parents=True)
        with sqlite3.connect(root / 'state.db') as db:
            db.execute("INSERT INTO packages VALUES('demo','pip')")
            db.executemany("INSERT INTO scripts VALUES('demo',?)", [('demo',), ('other',)])
        link = root / 'bin/demo'
        link.symlink_to(env / 'bin/demo')
        other = root / 'bin/other'
        other.write_text('keep')
        self.assertIn('[pip]', self.cli('list'))
        self.cli('remove', 'demo', '--dry-run')
        self.assertTrue(link.is_symlink())
        self.cli('remove', 'demo', '--yes')
        self.assertFalse(link.is_symlink())
        self.assertFalse(env.exists())
        self.assertEqual('keep', other.read_text())
        self.assertEqual('', self.cli('list'))

    def fake_pdtm(self):
        tool = Path(self.env['HOME']) / 'pdtm'
        tool.write_text("""#!/bin/sh
echo "pdtm $@" >> "$HOME/calls"
case "$1" in
-duc) echo '1. demo (not installed)' ;;
-sp) echo "$HOME/bin" ;;
-i) /bin/mkdir -p "$HOME/bin"; /usr/bin/touch "$HOME/bin/$2"; /bin/chmod +x "$HOME/bin/$2" ;;
-r) /bin/rm "$HOME/bin/$2" ;;
esac
""")
        tool.chmod(0o700)

    def test_pdtm_registration(self):
        self.fake_pdtm()
        self.cli('install', 'missing', '--yes', code=2)
        self.cli('install', 'demo', '--owner', 'other', '--yes', code=2)
        self.cli('install', '--pdtm', 'demo', '--owner', 'other', '--yes', code=2)
        self.assertNotIn('pdtm -i', self.log.read_text())
        self.cli('install', 'demo', '--yes')
        self.assertIn('demo [pdtm]', self.cli('list'))
        self.assertIn('SHA256', self.cli('info', 'demo'))
        self.cli('remove', 'demo', '--dry-run')
        self.assertNotIn('pdtm -r', self.log.read_text())
        self.cli('remove', 'demo', '--yes')
        self.assertEqual('', self.cli('list'))
        self.assertIn('pdtm install demo', self.cli('history'))
        self.assertIn('pdtm remove demo', self.cli('history'))

    def test_partial_lookup(self):
        self.env['OFFLINE'] = '1'
        self.cli('install', 'jq', '--yes', code=2)
        self.assertNotIn('install --formula', self.log.read_text())
        self.cli('install', '--brew', 'jq', '--yes')

    def test_saved_origin(self):
        self.cli('install', 'jq', '--yes')
        self.assertEqual(1, self.log.read_text().count('info --json'))
        binary = Path(self.env['HOME']) / 'brew'
        binary.write_text(binary.read_text().replace('jqlang', 'changed'))
        self.cli('install', 'jq', '--yes', code=2)
        self.assertEqual(1, self.log.read_text().count('install --formula'))
        self.assertIn('jqlang', self.cli('list'))

    def test_legacy_pip_and_rollback(self):
        self.cli('list')
        root = Path(self.env['HOME']) / '.toolbox'
        env = root / 'venvs/My_Pkg'
        env.mkdir(parents=True)
        link = root / 'bin/tool'
        link.symlink_to(env / 'bin/tool')
        with sqlite3.connect(root / 'state.db') as db:
            db.execute("INSERT INTO packages VALUES('My_Pkg','pip')")
            db.execute("INSERT INTO scripts VALUES('My_Pkg','tool')")
            db.execute("CREATE TRIGGER fail BEFORE DELETE ON packages BEGIN SELECT RAISE(ABORT,'fail'); END")
        self.cli('install', '--pip', 'my.pkg', '--dry-run', code=2)
        self.assertIn('My_Pkg [pip]', self.cli('remove', 'tool', '--dry-run'))
        self.cli('remove', 'my-pkg', '--yes', code=1)
        self.assertTrue(link.is_symlink())
        self.assertTrue(env.is_dir())
        self.assertIn('My_Pkg', self.cli('list'))
        with sqlite3.connect(root / 'state.db') as db:
            db.execute('DROP TRIGGER fail')
        self.cli('remove', 'my.pkg', '--yes')
        self.assertFalse(env.exists())
        self.assertFalse(link.is_symlink())

    def test_standalone(self):
        from build import render
        self.assertEqual(render(), Path(__file__).with_name('toolbox').read_text())

    def test_owner_excludes_pypi(self):
        home = Path(self.env['HOME'])
        (home / 'sitecustomize.py').write_text("""
import io, urllib.request
urllib.request.urlopen = lambda *a, **kw: io.BytesIO(b'{"info":{"version":"1"}}')
""")
        self.cli('install', 'jq', '--owner', 'other', '--dry-run', code=2)
        self.assertIn('homebrew/core/jq', self.cli('install', 'jq', '--owner', 'jqlang', '--dry-run'))

    def test_concurrent_commands(self):
        import time
        home = Path(self.env['HOME'])
        binary = home / 'brew'
        binary.write_text(binary.read_text().replace('case "$1 $2" in', '''
if [ "$1" = install ]; then
    echo waiting > "$HOME/ready"
    read answer
fi
case "$1 $2" in'''))
        with subprocess.Popen([Path(__file__).resolve().with_name('toolbox'), 'install', '--brew', 'jq', '--yes'],
                              cwd=home, env=self.env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                              stderr=subprocess.PIPE, text=True) as proc:
            try:
                for _ in range(200):
                    if (home / 'ready').exists():
                        break
                    time.sleep(0.01)
                self.assertTrue((home / 'ready').exists())
                self.cli('install', '--brew', 'jq', '--yes', code=2)
                self.cli('install', './brew', '--name', 'local')
                self.assertIn('local', self.cli('info', 'local'))
            finally:
                _, err = proc.communicate('continue\n', timeout=5)
            self.assertEqual(proc.returncode, 0, err)
        self.assertIn('homebrew/core/jq', self.cli('list'))

    def interactive(self):
        with (Path(self.env['HOME']) / 'sitecustomize.py').open('a') as f:
            f.write('\nimport sys\nsys.stdin.isatty = lambda: True\n')

    def test_command_owner_and_consent(self):
        home = Path(self.env['HOME'])
        npm = home / 'Cellar/node/22/bin/npm'
        npm.parent.mkdir(parents=True)
        npm.touch(mode=0o700)
        (home / 'npm').symlink_to(npm)
        self.env['CATALOG'] = '{"formulae":[{"name":"node","installed":[{"version":"22"}],"desc":"JS runtime"}],"casks":[]}'
        result = self.cli('remove', 'npm', '--dry-run')
        self.assertIn('node [Homebrew/formula]', result)
        self.assertIn('22 · JS runtime', result)
        self.assertIn('целиком', result)
        self.cli('remove', 'npm', code=2)
        self.interactive()
        for answer in ('\n', 'нет\n'):
            self.assertIn('отменено', self.cli('remove', 'npm', answers=answer))
        self.assertNotIn('uninstall', self.log.read_text())
        self.assertEqual('', self.cli('history'))
        result = self.cli('remove', 'npm', answers='да\n')
        self.assertIn('Удалить node?', result)
        self.assertIn('uninstall --formula node', self.log.read_text())
        self.assertIn('brew remove node', self.cli('history'))

    def test_select_before_confirm(self):
        self.env['CATALOG'] = '{"formulae":[{"name":"demo"}],"casks":[{"token":"demo","installed":"1"}]}'
        self.cli('remove', 'demo', '--yes', code=2)
        self.assertNotIn('uninstall', self.log.read_text())
        self.interactive()
        self.cli('remove', 'demo', answers='2\ny\n')
        self.assertIn('uninstall --cask demo', self.log.read_text())
        self.assertNotIn('uninstall --formula', self.log.read_text())

    def test_external_pdtm(self):
        self.fake_pdtm()
        home = Path(self.env['HOME'])
        (home / 'bin').mkdir()
        (home / 'bin/demo').touch(mode=0o700)
        self.assertIn('внешняя установка', self.cli('remove', 'demo', '--dry-run'))
        self.cli('remove', 'demo', '--pdtm', '--yes')
        self.assertFalse((home / 'bin/demo').exists())
