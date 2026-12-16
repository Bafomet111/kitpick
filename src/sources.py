from .common import os, re, shlex, subprocess, sys, confirm
from .catalogs import brew, candidates, pdtm_binary, pdtm_catalog, pypi, python_name, title
from .pip_package import pip_package


def select_source(parser, args, name, kind, saved, automatic):
    options = []
    errors = []
    try:
        for typ, ref, owner, origin in candidates(parser, name, kind):
            if args.owner is not None and owner.casefold() != args.owner.casefold():
                continue
            if saved and (ref, origin) != saved:
                continue
            option = (typ, ref, origin)
            if option not in options:
                options.append(option)
    except (OSError, SystemExit) as error:
        if not automatic:
            raise
        errors.append(f'Homebrew · {error}')
    if automatic and python_name(name):
        try:
            if pypi(name):
                options.append(('pip', name, ''))
        except (OSError, ValueError, KeyError, TypeError) as error:
            errors.append(f'PyPI · {error}')
    binary = pdtm_binary() if automatic else None
    if binary:
        try:
            catalog = pdtm_catalog(binary)
            if name in catalog and catalog[name] != 'not supported':
                options.append(('pdtm', name, ''))
        except (OSError, ValueError, subprocess.TimeoutExpired) as error:
            errors.append(f'PDTM · {error}')
    if errors:
        parser.error('\n'.join(errors + ['Поиск неполный. Укажите --brew, --pip или --pdtm']))
    if not options:
        parser.error('Нет совпадений. Проверьте имя пакета, владельца и сохранённый источник')
    if len(options) == 1:
        return options[0]
    for number, (typ, ref, origin) in enumerate(options, 1):
        print(f'{number}. {typ} · {ref} {origin}')
    answer = input('Выберите источник (Enter отменяет): ') if sys.stdin.isatty() else ''
    if answer not in {str(n) for n in range(1, len(options) + 1)}:
        parser.error('Выберите один источник установки')
    return options[int(answer) - 1]


def pdtm_package(parser, db, args, name, managed):
    if not re.fullmatch(r'[\w][\w.+-]*', name):
        parser.error('Недопустимое имя проекта PDTM')
    if managed and managed != ('pdtm',):
        parser.error('Имя уже занято другим источником')
    binary = pdtm_binary()
    if not binary:
        parser.error('PDTM не найден в PATH или ~/go/bin')
    installing = args.command == 'install'
    command = [binary, '-i' if installing else '-r', name]
    print('Команда ·', shlex.join(command), flush=True)
    if args.dry_run:
        return
    if installing:
        confirm(parser, args)
    result = subprocess.run(command)
    if result.returncode:
        sys.exit(result.returncode)
    if installing:
        db.execute("INSERT OR REPLACE INTO packages VALUES(?,'pdtm')", (name,))
    elif managed:
        db.execute('DELETE FROM packages WHERE name=?', (name,))
    db.execute('INSERT INTO events(action,name) VALUES(?,?)', ('pdtm ' + args.command, name))


def package(parser, db, args, folder, name, managed):
    if not re.fullmatch(r'(?:[a-zA-Z0-9_][a-zA-Z0-9_.+-]*/){0,2}[a-zA-Z0-9_][a-zA-Z0-9_.+@-]*', name):
        parser.error('Недопустимое имя пакета')
    kind = args.kind or (managed[0] if managed else 'auto')
    saved = db.execute('SELECT ref, origin FROM origins WHERE name=?', (name,)).fetchone()
    ref = saved[0] if saved else name
    if args.command == 'install':
        if managed and kind != managed[0] and managed[0] != 'auto':
            parser.error('Тип пакета отличается от зарегистрированного')
        automatic = not (managed or saved or args.kind or args.brew or args.owner is not None)
        kind, ref, origin = select_source(parser, args, name, kind, saved, automatic)
        if kind == 'pip':
            return pip_package(parser, db, args, folder, name, managed)
        if kind == 'pdtm':
            return pdtm_package(parser, db, args, name, managed)
        print('Выбрано ·', title(ref), flush=True)
        confirm(parser, args)
        if args.dry_run:
            return
        brew(parser, 'install', '--' + kind, ref)
        db.execute('INSERT OR REPLACE INTO origins VALUES(?,?,?)', (name, ref, origin))
        db.execute('INSERT OR REPLACE INTO packages VALUES(?,?)', (name, kind))
    else:
        if not list(candidates(parser, ref, kind, direct=True)):
            parser.error('Пакет Homebrew не найден')
        return
    db.execute('INSERT INTO events(action,name) VALUES(?,?)', ('brew ' + args.command, name))
