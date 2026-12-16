from .common import json, os, re, shutil, subprocess, sys, confirm
from .state import canonical, remove_files
from .catalogs import python_name, pypi, title


def pip_package(parser, db, args, folder, name, managed):
    if not python_name(name) or getattr(args, 'owner', None):
        parser.error('Для pip укажите имя проекта PyPI без --owner')
    if not managed:
        name = canonical(name)
        if db.execute('SELECT name FROM apps WHERE name=? UNION SELECT name FROM packages WHERE name=?',
                      (name, name)).fetchone():
            parser.error('Имя уже занято другим источником')
    base = folder.parent / 'venvs'
    env = base / name
    if base.is_symlink() or env.is_symlink():
        parser.error('Небезопасный путь окружения')
    python = env / 'bin/python'
    if args.command == 'info':
        if managed:
            return subprocess.run([str(python), '-m', 'pip', 'show', name], check=True)
        try:
            result = pypi(name)
        except (OSError, ValueError, KeyError, TypeError) as error:
            parser.error(f'PyPI · {error}')
        if not result:
            parser.error('Нет такого проекта PyPI')
        print(title(name), '[pip]', *result)
        return
    if args.command == 'remove':
        if not managed:
            parser.error('Этот проект не зарегистрирован в toolbox')
        print('Удаление окружения ·', env)
        if args.dry_run:
            return
        paths = []
        for exe, in db.execute('SELECT executable FROM scripts WHERE project=?', (name,)):
            link = folder / exe
            if link.is_symlink() and os.readlink(link) == str(env / 'bin' / exe):
                paths.append(link)
        if env.exists():
            paths.append(env)

        def unregister():
            db.execute('DELETE FROM scripts WHERE project=?', (name,))
            db.execute('DELETE FROM packages WHERE name=?', (name,))
            db.execute("INSERT INTO events(action,name) VALUES('pip remove',?)", (name,))

        return remove_files(db, folder.parent, paths, unregister)
    else:
        if managed or env.exists():
            parser.error('Окружение уже существует')
        print(f'https://pypi.org/project/{name}/ → {env}', flush=True)
        if args.dry_run:
            return
        confirm(parser, args)
        env.mkdir(parents=True, mode=0o700)
        links = []
        try:
            subprocess.run([sys.executable, '-m', 'venv', str(env)], check=True)
            subprocess.run([str(python), '-m', 'pip', '--isolated', 'install',
                            '--index-url', 'https://pypi.org/simple', name], cwd=env, check=True)
            script = ("from importlib.metadata import distribution; import sys,json; "
                      "print(json.dumps([e.name for e in distribution(sys.argv[1]).entry_points "
                      "if e.group in ('console_scripts','gui_scripts')]))")
            commands = json.loads(subprocess.check_output([str(python), '-I', '-c', script, name], text=True))
            for exe in set(commands):
                if not re.fullmatch(r'[\w][\w.+@-]*', exe):
                    parser.error('Недопустимое имя команды')
                link = folder / exe
                link.symlink_to(env / 'bin' / exe)
                links.append(link)
                db.execute('INSERT INTO scripts VALUES(?,?)', (name, exe))
            db.execute("INSERT INTO packages VALUES(?,'pip')", (name,))
            db.execute("INSERT INTO events(action,name) VALUES('pip install',?)", (name,))
            db.commit()
        except BaseException:
            for link in links:
                link.unlink()
            shutil.rmtree(env, ignore_errors=True)
            raise
        print('Команды ·', ', '.join(sorted(commands)) or 'нет, установлена библиотека')
