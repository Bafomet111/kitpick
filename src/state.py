from .common import Path, fcntl, hashlib, os, re, shutil, sys, tempfile


def canonical(name):
    return re.sub(r'[-_.]+', '-', name).lower()


def lock_item(parser, stack, root, name):
    # Serialize writers for the same project without holding a SQLite transaction.
    locks = root / 'locks'
    if locks.is_symlink():
        parser.error('Недопустимый каталог блокировок')
    locks.mkdir(mode=0o700, exist_ok=True)
    key = hashlib.sha256(canonical(name).encode()).hexdigest()
    handle = stack.enter_context((locks / key).open('a'))
    try:
        fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        parser.error('Для этого имени уже выполняется операция')


def registered_name(parser, db, name):
    # Preserve legacy spelling because existing virtual environments embed absolute paths.
    matches = [item for item, in db.execute("SELECT name FROM packages WHERE kind='pip'")
               if canonical(item) == canonical(name)]
    if name in matches:
        return name
    if len(matches) > 1:
        parser.error('Несколько окружений для этого проекта. Укажите точное имя из list')
    return matches[0] if matches else name


def remove_files(db, root, paths, unregister):
    # Keep every original on the same filesystem until the registry commit succeeds.
    staging = Path(tempfile.mkdtemp(prefix='.remove-', dir=root))
    moved = []
    try:
        for path in paths:
            backup = staging / str(len(moved))
            path.rename(backup)
            moved.append((backup, path))
        unregister()
        db.commit()
    except BaseException:
        db.rollback()
        for backup, path in reversed(moved):
            if os.path.lexists(path):
                sys.exit(f'Путь занят. Резервная копия сохранена в {staging}')
            backup.rename(path)
        staging.rmdir()
        raise
    try:
        shutil.rmtree(staging)
    except OSError as error:
        print(f'Удаление зарегистрировано. Не удалось очистить {staging} · {error}', file=sys.stderr)
