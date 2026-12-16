from .common import HTTPError, Path, digest, json, os, re, shlex, shutil, subprocess, sys, tempfile, textwrap, urlopen
from .state import canonical


def brew(parser, *arguments, preview=False, capture=False):
    if preview:
        print('Команда ·', 'brew', *arguments)
        return
    binary = shutil.which('brew')
    for candidate in ('/opt/homebrew/bin/brew', '/usr/local/bin/brew'):
        if not binary:
            binary = shutil.which(candidate)
    if not binary:
        if capture and arguments[0] == 'search':
            sys.exit('Homebrew не найден')
        parser.error('Установите Homebrew с https://brew.sh/')
    result = subprocess.run([binary, *arguments], capture_output=capture, text=True)
    if capture:
        if result.returncode == 1 and arguments[0] == 'search' and 'No formulae or casks found' in result.stderr:
            return ''
        if result.returncode:
            sys.exit(result.stderr or 'Ошибка поиска в Homebrew')
        return result.stdout
    if result.returncode:
        sys.exit(result.returncode)


def title(value):
    if sys.stdout.isatty() and 'NO_COLOR' not in os.environ:
        return f'\033[1;36m{value}\033[0m'
    return value


def card(typ, ref, owner, repository, item):
    version = (item.get('versions') or {}).get('stable') or item.get('version')
    print(title(ref), f'[{typ}]', *([version] if version else []))
    if item.get('desc'):
        print('  ' + ' '.join(item['desc'].split()))
    installed = item.get('installed')
    if isinstance(installed, list):
        installed = ', '.join(v['version'] for v in installed)
    if 'installed' in item:
        print('  Установлено ·', installed or 'нет')
    print('  Владелец ·', owner or 'не определён')
    homepage = item.get('homepage') or ''
    if repository:
        print('  Код ·', repository)
    if homepage and homepage.rstrip('/') != repository:
        print('  Сайт ·', homepage)
    if item.get('caveats'):
        print('  Примечание ·', item['caveats'].strip())


def compact(raw, query=""):
    for line in raw.splitlines():
        words = line.split()
        if words and query in words[0].casefold():
            print(title(words[0]), *words[1:])


def pdtm_output(binary, flag):
    result = subprocess.run([binary, flag], capture_output=True, text=True)
    output = re.sub(r'\x1b\[[0-9;]*m', '', result.stdout + '\n' + result.stderr)
    if result.returncode:
        sys.exit(output.strip() or f'Ошибка PDTM ({result.returncode})')
    return output


def pdtm_files(binary):
    output = pdtm_output(binary, '-sp')
    paths = re.findall(r'^(?:\[INF\]\s*Path:\s*)?(/[^/\s][^\n]*)$', output, re.M)
    if len(paths) != 1:
        sys.exit('Не удалось определить каталог PDTM')
    folder = Path(paths[0].rstrip())
    try:
        files = {p.name: p for p in folder.iterdir()
                 if p.is_file() and os.access(p, os.X_OK)}
    except FileNotFoundError:
        files = {}
    return folder, files


def pdtm_binary():
    return shutil.which('pdtm') or shutil.which(str(Path.home() / 'go/bin/pdtm'))


def pdtm(parser, args):
    binary = pdtm_binary()
    if not binary:
        parser.error('PDTM не найден в PATH или ~/go/bin')
    if args.command == 'pdtm':
        output = pdtm_output(binary, '-version')
        version = re.search(r'\bv?\d+(?:\.\d+)*(?:[-+][\w.-]+)?\b', output)
        print(title('PDTM'), version[0] if version else 'версия неизвестна', binary)
    folder, files = pdtm_files(binary)
    print(title('Каталог PDTM'), folder)
    if not folder.exists():
        print('Каталог ещё не создан')
        if args.command == 'list':
            return
    if args.command == 'pdtm':
        print('Исполняемых файлов ·', len(files))
    elif args.command == 'info':
        path = files.get(args.name)
        if path is None:
            parser.error('Файл не найден в каталоге PDTM')
        print(title(path.name), '[pdtm]')
        print('Путь ·', path)
        print('SHA256 ·', digest(path))
    elif args.query:
        matches = [name for name in sorted(files) if args.query.casefold() in name.casefold()]
        print('\n'.join(matches) or 'Ничего не найдено')
    else:
        print('\n'.join(sorted(files)) or 'Нет исполняемых файлов')


def candidates(parser, name, kind, direct=False, display=True):
    qualified = None
    if (direct or '/' in name) and kind == 'auto':
        qualified = brew(parser, 'info', '--json=v2', name, capture=True)
    for typ, key, field in [('formula', 'formulae', 'name'), ('cask', 'casks', 'token')]:
        if kind != 'auto' and kind != typ:
            continue
        flag = '--' + typ
        if direct or '/' in name:
            matches = [name]
        else:
            pattern = '/(^|/)' + re.escape(name) + '$/'
            matches = brew(parser, 'search', flag, pattern, capture=True).split()
        for match in sorted(set(matches)):
            if match.split('/')[-1] != name.split('/')[-1]:
                continue
            raw = qualified or brew(parser, 'info', '--json=v2', flag, match, capture=True)
            try:
                entries = json.loads(raw)[key]
                if qualified and not entries:
                    continue
                item, = entries
                ref = item['tap'] + '/' + item[field]
                homepage = item.get('homepage') or ''
                url = item.get('url') or item.get('urls', {}).get('stable', {}).get('url', '')
                repo_pattern = r'https://(?:github\.com|gitlab\.com)/([\w.-]+)/([\w.-]+)'
                repo = re.match(repo_pattern, url) or re.match(repo_pattern, homepage)
                owner = repo[1] if repo else ''
                repository = re.sub(r'\.git$', '', repo[0]) if repo else ''
                if not re.fullmatch(r'[\w.-]+/[\w.-]+/[\w.+@-]+', ref):
                    raise ValueError
            except (TypeError, AttributeError, KeyError, ValueError):
                parser.error(f'Ошибка данных Homebrew для {match}')
            if display:
                card(typ, ref, owner, repository, item)
            yield typ, ref, owner, repository or homepage or url


def python_name(name):
    return re.fullmatch(r'[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?', name)


def pypi(name):
    try:
        with urlopen(f'https://pypi.org/pypi/{name}/json', timeout=4) as response:
            info = json.load(response)['info']
    except HTTPError as error:
        if error.code == 404:
            return None
        raise
    version = info['version']
    summary = info.get('summary') or ''
    if not isinstance(version, str) or not isinstance(summary, str):
        raise ValueError('Некорректный ответ PyPI')
    return tuple(''.join(c for c in ' '.join(value.split()) if c.isprintable())
                 for value in (version, summary))


def pdtm_catalog(binary):
    # PDTM probes executables for versions and may edit the shell profile.
    with tempfile.TemporaryDirectory() as home:
        result = subprocess.run(
            [binary, '-duc', '-nc', '-bp', str(Path(home) / 'bin')],
            env=dict(os.environ, HOME=home), capture_output=True, text=True, timeout=12)
    output = re.sub(r'\x1b\[[0-9;]*m', '', result.stdout + '\n' + result.stderr)
    entries = re.findall(r'^[ \t]*\d+\.[ \t]+([\w.+-]+)[ \t]+\(([^)\n]+)\)', output, re.M)
    if result.returncode or not entries:
        reason = next((line for line in output.splitlines() if '[FTL]' in line), '')
        raise ValueError(reason or 'не удалось прочитать список пакетов')
    return dict(entries)


def pip_installed(query):
    folder = Path.home() / '.toolbox/venvs'
    if not folder.is_dir():
        return False
    return any(canonical(env.name) == canonical(query) and (env / 'bin/python').is_file()
               for env in folder.iterdir())


def search_all(parser, args):
    query = args.query.strip()
    if not query or query.startswith('-'):
        parser.error('Укажите поисковый запрос')
    rows = []
    errors = []
    if not args.pip and not args.pdtm:
        for kind in ('formula', 'cask'):
            try:
                raw = brew(parser, 'search', '--' + kind, query, capture=True)
            except (OSError, SystemExit) as error:
                errors.append(f'Homebrew/{kind} · {error}')
                continue
            installed = set()
            if raw.strip():
                try:
                    installed = set(brew(parser, 'list', '--' + kind, '-1', capture=True).split())
                except (OSError, SystemExit) as error:
                    errors.append(f'Homebrew/{kind} · статус установки неизвестен · {error}')
            for name in dict.fromkeys(raw.split()):
                if re.fullmatch(r'(?:[\w.-]+/){0,2}[\w][\w.+@-]*', name):
                    rows.append((name, 'brew/' + kind, f'toolbox install --{kind}', '', name in installed))
    if args.pip and not python_name(query):
        parser.error('Укажите точное имя проекта PyPI')
    if not args.brew and not args.pdtm and python_name(query):
        try:
            result = pypi(query)
            if result:
                version, summary = result
                rows.append((query, f'pip {version}', 'toolbox install --pip', summary,
                             pip_installed(query)))
        except (OSError, ValueError, KeyError, TypeError) as error:
            errors.append(f'PyPI · {error}')
    if not args.brew and not args.pip:
        binary = pdtm_binary()
        if binary:
            try:
                catalog = pdtm_catalog(binary)
                matches = [name for name, state in catalog.items()
                           if state != 'not supported' and query.casefold() in name.casefold()]
                files = {}
                if matches:
                    try:
                        _, files = pdtm_files(binary)
                    except (OSError, SystemExit) as error:
                        errors.append(f'PDTM · статус установки неизвестен · {error}')
                for name in matches:
                    rows.append((name, 'pdtm', 'pdtm -i', '', name in files))
            except (OSError, ValueError, subprocess.TimeoutExpired) as error:
                errors.append(f'PDTM · {error}')
        elif args.pdtm:
            parser.error('PDTM не найден в PATH или ~/go/bin')
    width = max(24, min(80, shutil.get_terminal_size().columns - 5))
    for exact, heading in [(True, 'Точные совпадения'), (False, 'Другие результаты')]:
        group = [row for row in rows if (row[0].casefold() == query.casefold()) == exact]
        if not group:
            continue
        print(title(f'{heading} · {len(group)}'))
        for name, label, action, summary, installed in group:
            marker = ' · установлено' if installed else ''
            print(f'  {title(name)}  [{label}]{marker}')
            if summary:
                print(textwrap.fill(summary, width=width + 4, initial_indent='    ',
                                    subsequent_indent='    '))
            if action:
                print(f'    → {action} {shlex.quote(name)}')
            print()
    for error in errors:
        print(error.strip(), file=sys.stderr)
    if not rows:
        print('Нет результатов в доступных источниках' if errors else 'Ничего не найдено')
