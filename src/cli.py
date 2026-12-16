from .common import ExitStack, Path, argparse, digest, os, re, shutil, sqlite3, status, subprocess, sys, tempfile
from .catalogs import brew, compact, pdtm, python_name, search_all, title
from .removal import choose_removal
from .state import lock_item, registered_name, remove_files
from .pip_package import pip_package
from .sources import package, pdtm_package


def make_parser():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='command', required=True)
    add = commands.add_parser('install', help='установить пакет или скопировать исполняемый файл')
    add.add_argument('item', help='имя пакета или путь, например ./demo')
    add.add_argument('--name', help='задать имя локальной копии')
    add.add_argument('--owner', help='искать только в Homebrew по владельцу репозитория GitHub или GitLab')
    add.add_argument('--yes', action='store_true', help='подтвердить установку выбранного пакета')
    add.add_argument('--dry-run', action='store_true', help='показать план установки')
    listing = commands.add_parser('list', help='показать зарегистрированные программы')
    commands.add_parser('pdtm', help='показать версию и каталог PDTM')
    listing.add_argument('query', nargs='?', default='', help='фильтр по имени')
    sources = listing.add_mutually_exclusive_group()
    sources.add_argument('--pdtm', action='store_true', help='показать файлы из каталога PDTM')
    sources.add_argument('--brew', action='store_true', help='показать установленные пакеты Homebrew')
    commands.add_parser('history', help='показать историю операций')
    commands.add_parser('discover', help='показать программы из PATH без регистрации')
    search = commands.add_parser('search', help='найти пакеты в Homebrew, PDTM и PyPI (для PyPI нужно точное имя)')
    search.add_argument('query')
    filters = search.add_mutually_exclusive_group()
    filters.add_argument('--pdtm', action='store_true', help='искать в каталоге PDTM')
    filters.add_argument('--pip', action='store_true')
    filters.add_argument('--brew', action='store_true')
    info = commands.add_parser('info', help='показать сведения о программе')
    remove = commands.add_parser('remove', help='найти установленную программу и подтвердить удаление')
    remove.add_argument('--yes', action='store_true', help='подтвердить удаление без запроса')
    remove.add_argument('--dry-run', action='store_true', help='показать план удаления')
    for command in (info, remove):
        command.add_argument('name')
    for command in (add, info, remove):
        mode = command.add_mutually_exclusive_group()
        if command is remove:
            mode.add_argument('--local', action='store_true', help='локальная копия toolbox')
            mode.add_argument('--pdtm', action='store_true', help='установка PDTM')
        elif command is info:
            mode.add_argument('--pdtm', action='store_true', help='показать локальную программу PDTM')
        elif command is add:
            mode.add_argument('--pdtm', action='store_true', help='установить пакет через PDTM')
        mode.add_argument('--pip', action='store_true', help='использовать отдельное окружение Python')
        mode.add_argument('--brew', action='store_true', help='использовать Homebrew')
        for kind in ('formula', 'cask'):
            mode.add_argument('--' + kind, dest='kind', action='store_const', const=kind,
                              help='использовать Homebrew · ' + kind)
    return parser


def main():
    parser = make_parser()
    args = parser.parse_args()
    if args.command == 'list':
        args.query = args.query.strip().casefold()
    if args.command == 'search':
        return search_all(parser, args)
    if args.command == 'pdtm' or (args.command in ('list', 'info') and getattr(args, 'pdtm', False)):
        return pdtm(parser, args)
    if args.command == 'list' and args.brew:
        return compact(brew(parser, 'list', '--versions', capture=True), args.query)
    root = Path.home() / '.toolbox'
    folder = root / 'bin'
    if args.command == 'discover':
        for directory in dict.fromkeys(os.get_exec_path()):
            try:
                for item in sorted(Path(directory).iterdir()):
                    if item.is_file() and os.access(item, os.X_OK):
                        print(item.absolute())
            except OSError as error:
                print(error, file=sys.stderr)
        return
    for directory in (root, folder):
        if directory.is_symlink():
            parser.error(f'Каталог не должен быть символической ссылкой {directory}')
        directory.mkdir(mode=0o700, exist_ok=True)
    with ExitStack() as stack, sqlite3.connect(root / 'state.db') as db:
        db.execute('CREATE TABLE IF NOT EXISTS apps(name TEXT PRIMARY KEY, source TEXT, hash TEXT)')
        db.execute('CREATE TABLE IF NOT EXISTS events(time TEXT DEFAULT CURRENT_TIMESTAMP, action TEXT, name TEXT)')
        db.execute('CREATE TABLE IF NOT EXISTS packages(name TEXT PRIMARY KEY, kind TEXT)')
        db.execute('CREATE TABLE IF NOT EXISTS origins(name TEXT PRIMARY KEY, ref TEXT, origin TEXT)')
        db.execute('CREATE TABLE IF NOT EXISTS scripts(project TEXT, executable TEXT PRIMARY KEY)')
        if args.command == 'history':
            for row in db.execute('SELECT * FROM events ORDER BY rowid'):
                print(*row)
            return
        if args.command == 'list':
            for name, source, expected in db.execute('SELECT * FROM apps ORDER BY name'):
                if args.query in name.casefold():
                    print(title(name), status(folder / name, expected), source, sep=' · ')
            for name, kind, ref, origin in db.execute(
                    'SELECT name, kind, ref, origin FROM packages LEFT JOIN origins USING(name) ORDER BY name'):
                if args.query in name.casefold():
                    print(title(name), f'[{kind}]' if kind in ('pip', 'pdtm') else f'[brew/{kind}]', *filter(None, (ref, origin)))
            return
        if args.command == 'remove':
            target = choose_removal(parser, db, folder, stack, args)
            if not target:
                return
            name = target.name
            if target.kind == 'local':
                row = db.execute('SELECT source, hash FROM apps WHERE name=?', (name,)).fetchone()
                return local_file(parser, db, args, folder, name, row, None)
            if target.kind == 'pip':
                return pip_package(parser, db, args, folder, name, ('pip',))
            if target.kind == 'pdtm':
                return pdtm_package(parser, db, args, name, ('pdtm',) if target.registered else None)
            flags = [] if target.kind == 'auto' else ['--' + target.kind]
            brew(parser, 'uninstall', *flags, target.ref)
            if target.registered:
                db.execute('DELETE FROM origins WHERE name=?', (name,))
                db.execute('DELETE FROM packages WHERE name=?', (name,))
            db.execute("INSERT INTO events(action,name) VALUES('brew remove',?)", (name,))
            return
        explicit = args.brew or args.kind or args.pip or getattr(args, 'pdtm', False)
        if args.command == 'install':
            if explicit and args.name is not None:
                parser.error('--name применим только к локальным файлам')
            local = not explicit and (args.name is not None or '/' in args.item
                                      or os.path.lexists(args.item))
            if local and args.owner:
                parser.error('--owner применим только к Homebrew')
            source_path = Path(args.item)
            name = args.name if args.name is not None else (source_path.name if local else args.item)
        else:
            name = args.name
        installing = args.command == 'install'
        if installing and args.owner is not None and (not args.owner.strip() or args.pip or args.pdtm):
            parser.error('--owner требует указания владельца Homebrew')
        if args.command != 'info' and not args.dry_run:
            lock_item(parser, stack, root, name)
        if python_name(name) and (args.pip or (not explicit and not (installing and local))):
            exact = db.execute('SELECT name FROM apps WHERE name=? UNION SELECT name FROM packages WHERE name=?',
                               (name, name)).fetchone()
            if not exact:
                name = registered_name(parser, db, name)
        managed = db.execute('SELECT kind FROM packages WHERE name=?', (name,)).fetchone()
        row = db.execute('SELECT source, hash FROM apps WHERE name=?', (name,)).fetchone()
        if managed == ('pdtm',) or (installing and args.pdtm):
            if row or args.brew or args.kind or args.pip or (installing and (local or args.owner is not None)):
                parser.error('Имя уже занято другим источником')
            if args.command == 'info':
                return pdtm(parser, args)
            return pdtm_package(parser, db, args, name, managed)
        if args.pip or managed == ('pip',):
            if (managed and managed != ('pip',)) or row or args.brew or args.kind or (args.command == 'install' and local):
                parser.error('Имя уже занято другим источником')
            return pip_package(parser, db, args, folder, name, managed)
        if args.command == 'install':
            if not local:
                if row:
                    parser.error('Имя занято локальной копией')
                return package(parser, db, args, folder, name, managed)
            if managed:
                parser.error('Имя занято пакетом')
        elif explicit or managed or (args.command == 'info' and not row):
            return package(parser, db, args, folder, name, managed)
        return local_file(parser, db, args, folder, name, row, source_path if installing else None)


def local_file(parser, db, args, folder, name, row, source_path):
    root = folder.parent
    if not re.fullmatch(r'[a-zA-Z0-9_][a-zA-Z0-9_.+-]*', name):
        parser.error('Недопустимое имя файла')
    target = folder / name
    if args.command == 'install':
        source = source_path.resolve(strict=True)
        if not source.is_file() or not os.access(source, os.X_OK):
            parser.error('Требуется исполняемый файл')
        if row or os.path.lexists(target):
            parser.error(f'Уже существует {target}')
        if args.dry_run:
            print('Планируется копирование', source, target)
            return
        with tempfile.NamedTemporaryFile(dir=root) as temp:
            staged = Path(temp.name)
            shutil.copyfile(source, staged)
            staged.chmod(0o700)
            db.execute('INSERT INTO apps VALUES(?,?,?)', (name, str(source), digest(staged)))
            db.execute("INSERT INTO events(action,name) VALUES('install',?)", (name,))
            os.link(staged, target)
            try:
                db.commit()
            except sqlite3.Error:
                target.unlink()
                raise
        print('Установлено', target)
        return
    if not row:
        parser.error('Программа не зарегистрирована. Для внешнего пакета укажите --brew')
    source, expected = row
    state = status(target, expected)
    if args.command == 'info':
        print(f'Путь · {target}\nИсточник · {source}\nSHA256: {expected}\nСтатус · {state}')
        return
    if state not in ('ok', 'отсутствует', 'нет прав на запуск'):
        parser.error(f'Удаление запрещено · {state}')
    if args.dry_run:
        print('Планируется снятие с учёта' if state == 'отсутствует' else 'Планируется удаление', target)
        return

    def unregister():
        db.execute('DELETE FROM apps WHERE name=?', (name,))
        db.execute("INSERT INTO events(action,name) VALUES('remove',?)", (name,))

    remove_files(db, root, [] if state == 'отсутствует' else [target], unregister)
    print('Регистрация удалена' if state == 'отсутствует' else 'Удалено', target)


if __name__ == '__main__':
    try:
        main()
    except EOFError:
        sys.exit('Отменено')
    except (OSError, sqlite3.Error, subprocess.CalledProcessError) as error:
        sys.exit(str(error))
