from dataclasses import dataclass

from .common import Path, json, re, shutil, status, sys
from .catalogs import brew, pdtm_binary, pdtm_files, python_name
from .state import canonical, lock_item


@dataclass(frozen=True)
class Removal:
    kind: str
    name: str
    ref: str
    detail: str
    registered: bool = False

    def label(self):
        source = 'Homebrew/' + self.kind if self.kind in ('formula', 'cask', 'auto') else self.kind
        scope = 'реестр toolbox' if self.registered else 'внешняя установка'
        return f'{self.name} [{source}] · {scope} · {self.detail}'


def installed_brew(parser, query, kind):
    raw = brew(parser, 'info', '--json=v2', '--installed', capture=True)
    data = json.loads(raw)
    executable = shutil.which(query) if '/' not in query else None
    owner = None
    if executable and kind != 'cask':
        cellar = Path(brew(parser, '--cellar', capture=True).strip())
        if cellar.is_absolute():
            try:
                relative = Path(executable).resolve().relative_to(cellar.resolve())
                if len(relative.parts) >= 3:
                    owner = relative.parts[0]
            except ValueError:
                pass
    for typ, key, field in [('formula', 'formulae', 'name'), ('cask', 'casks', 'token')]:
        if kind and kind != typ:
            continue
        for item in data[key]:
            name = item[field]
            ref = item.get('full_name') or item.get('full_token') or name
            qualified = (item.get('tap') or '') + '/' + name
            names = {name, ref, qualified, *(item.get('aliases') or [])}
            if query not in names and not (typ == 'formula' and name == owner):
                continue
            versions = item.get('installed')
            if isinstance(versions, list):
                versions = ', '.join(v['version'] for v in versions)
            detail = ' · '.join(filter(None, (ref, versions, item.get('desc'))))
            if not re.fullmatch(r'(?:[\w][\w.+-]*/){0,2}[\w][\w.+@-]*', ref):
                raise ValueError('Некорректное имя пакета Homebrew')
            yield Removal(typ, name, qualified if query == qualified else ref, detail)


def removal_options(parser, db, folder, args):
    query = args.name
    if not re.fullmatch(r'(?:[\w][\w.+-]*/){0,2}[\w][\w.+@-]*', query):
        parser.error('Недопустимое имя программы')
    generic = not (args.brew or args.kind or args.pip or args.pdtm or args.local)
    options = []
    if generic or args.local:
        row = db.execute('SELECT source, hash FROM apps WHERE name=?', (query,)).fetchone()
        if row:
            state = status(folder / query, row[1])
            options.append(Removal('local', query, query, f'{folder / query} ← {row[0]} · {state}', True))
    if generic or args.pip:
        for name, in db.execute("SELECT name FROM packages WHERE kind='pip'"):
            scripts = [s for s, in db.execute('SELECT executable FROM scripts WHERE project=?', (name,))]
            if (python_name(query) and canonical(name) == canonical(query)) or query in scripts:
                detail = 'окружение целиком · ' + str(folder.parent / 'venvs' / name)
                if scripts:
                    detail += ' · команды ' + ', '.join(sorted(scripts))
                options.append(Removal('pip', name, name, detail, True))
    if generic or args.pdtm:
        binary = pdtm_binary()
        if binary:
            try:
                _, files = pdtm_files(binary)
                if query in files:
                    known = db.execute("SELECT 1 FROM packages WHERE name=? AND kind='pdtm'", (query,)).fetchone()
                    options.append(Removal('pdtm', query, query, str(files[query]), bool(known)))
            except (OSError, SystemExit) as error:
                print(f'Не удалось проверить PDTM · {error}', file=sys.stderr)
    if generic or args.brew or args.kind:
        saved = db.execute("""SELECT name, kind, ref, origin FROM packages LEFT JOIN origins USING(name)
                              WHERE kind IN ('formula','cask','auto')""").fetchall()
        try:
            installed = list(installed_brew(parser, query, args.kind))
        except (OSError, SystemExit, ValueError, TypeError, KeyError) as error:
            print(f'Не удалось проверить Homebrew · {error}', file=sys.stderr)
            installed = []
        for name, typ, ref, origin in saved:
            if args.kind and typ not in ('auto', args.kind):
                continue
            match = next((p for p in installed if typ in ('auto', p.kind) and
                          (ref or name) in (p.ref, p.name, 'homebrew/core/' + p.name if p.kind == 'formula'
                                            else 'homebrew/cask/' + p.name)), None)
            if query not in (name, ref) and not match:
                continue
            if match:
                installed.remove(match)
            detail = ' · '.join(filter(None, (ref or name, origin, match.detail if match else None)))
            options.append(Removal(match.kind if match else args.kind or typ, name, ref or name, detail, True))
        options.extend(installed)
    return options


def choose_removal(parser, db, folder, stack, args):
    options = removal_options(parser, db, folder, args)
    if not options:
        path = shutil.which(args.name)
        if path:
            print('Файл найден, но источник установки не подтверждён ·', path)
        parser.error('Установленный пакет не найден в выбранных источниках')
    if len(options) > 1:
        for index, option in enumerate(options, 1):
            print(f'{index}. {option.label()}')
        if args.dry_run:
            return
        if not sys.stdin.isatty():
            parser.error('Несколько совпадений. Уточните источник или имя пакета')
        answer = input('Номер пакета (Enter отменяет) · ').strip()
        if answer not in {str(n) for n in range(1, len(options) + 1)}:
            return
        selected = options[int(answer) - 1]
    else:
        selected = options[0]
    print('К удалению ·', selected.label(), flush=True)
    if selected.name != args.name:
        print(f'Запрос «{args.name}» соответствует пакету «{selected.name}». Он будет удалён целиком.')
    if selected.kind == 'local':
        expected, = db.execute('SELECT hash FROM apps WHERE name=?', (selected.name,)).fetchone()
        state = status(folder / selected.name, expected)
        if state not in ('ok', 'отсутствует', 'нет прав на запуск'):
            parser.error(f'Удаление запрещено · {state}')
        print('Снятие с учёта' if state == 'отсутствует' else 'Удаление файла', folder / selected.name)
    if selected.kind in ('formula', 'cask', 'auto'):
        flags = [] if selected.kind == 'auto' else ['--' + selected.kind]
        brew(parser, 'uninstall', *flags, selected.ref, preview=True)
    if args.dry_run:
        return
    if not args.yes:
        if not sys.stdin.isatty():
            parser.error('Для удаления требуется подтверждение. В сценариях используйте --yes')
        if input(f'Удалить {selected.name}? [y/N] ').strip().casefold() not in ('да', 'д', 'y', 'yes'):
            print('Удаление отменено')
            return
    lock_item(parser, stack, folder.parent, selected.name)
    if selected not in removal_options(parser, db, folder, args):
        parser.error('Сведения об установке изменились. Повторите команду')
    return selected
