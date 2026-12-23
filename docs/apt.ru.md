# Публикация Kitpick в отдельном репозитории APT

Настройка выполняется в браузере. В `Bafomet111/kitpick` остаются код, сборка, релизы и секреты. В `Bafomet111/apt-repo` GitHub Pages раздаёт подписанные индексы, пакеты и публичный ключ. Pages основного проекта остаётся свободным.

## 1. Создай публичный репозиторий apt-repo

1. Открой [New repository](https://github.com/new). Выбери владельца **Bafomet111**, имя **apt-repo** и видимость **Public**.
2. Включи **Add README**, чтобы сразу появилась ветка. Нажми **Create repository**. Проверь, что ветка называется `main` и владелец может отправлять в неё коммиты напрямую.
3. В [настройках Pages нового репозитория](https://github.com/Bafomet111/apt-repo/settings/pages) выбери **Deploy from a branch → main → / (root) → Save**. Первым сайтом будет README.
4. Убедись, что в [основном проекте](https://github.com/Bafomet111/kitpick/actions) в ветке `main` уже доступны **Initialize APT**, **Build kitpick** и **Publish APT**. Копировать workflow в `apt-repo` не нужно.

Каждый выпуск полностью заменяет содержимое `apt-repo/kitpick/`. Храни файлы других утилит в соседних каталогах. Файл `.nojekyll` в корне создаётся автоматически.

## 2. Настрой окружение в kitpick

В [Settings → Environments](https://github.com/Bafomet111/kitpick/settings/environments) создай окружение `apt`. В **Deployment branches and tags → Selected branches and tags** разреши только ветку `main`. Ограничь право записи в эту ветку доверенными сопровождающими.

Создай [fine-grained personal access tokens](https://github.com/settings/personal-access-tokens/new) с владельцем **Bafomet111**. Для каждого выбери **Only select repositories** и только один указанный репозиторий. Добавь значения как **Environment secrets** в окружение `apt` проекта **kitpick**. В публичный репозиторий и в поля запуска Actions токены не вставляй.

| Секрет в kitpick → apt | Доступ к репозиторию | Repository permissions | Срок |
| --- | --- | --- | --- |
| `APT_REPO_TOKEN` | `apt-repo` | Contents → Read and write | Нужен при каждом релизе. Обновляй до истечения срока |
| `APT_SETUP_TOKEN` | `kitpick` | Environments → Read and write | Только для инициализации ключа. Выбери минимальный срок |

Если `APT_SIGNING_KEY` уже есть в этом окружении, сохрани его. Тогда нужен только `APT_REPO_TOKEN`, а шаг 3 можно пропустить.

## 3. Один раз создай ключ на GitHub

1. В **kitpick → Actions → Initialize APT → Run workflow** выбери `main`. На временном раннере создаётся отдельный ключ подписи RSA 4096. GitHub CLI записывает его в секрет окружения `APT_SIGNING_KEY`. Запиши полный публичный отпечаток из лога `Create signing key once`.
2. Убедись, что появился `APT_SIGNING_KEY`. **Отзови временный токен** в настройках аккаунта и удали `APT_SETUP_TOKEN` из окружения. Сохрани `APT_REPO_TOKEN` и `APT_SIGNING_KEY`.

Ключ создаётся без срока действия и пароля. Единственная постоянная копия находится в секрете окружения. GitHub не позволяет прочитать её через интерфейс. Не удаляй окружение и ключ. При потере ключа понадобится повторная инициализация и ручная замена публичного ключа у пользователей. Для проекта с обязательным резервным копированием ключей используй заранее созданный ключ с защищённой резервной копией вместо Initialize APT.

## 4. Выпусти релиз и проверь публикацию

В **kitpick → Actions → Build kitpick → Run workflow** выбери `main` и укажи новый тег, например `v1.2.2`, если он свободен. Пустая версия запускает проверку сборки без публикации.

- Linux-раннеры собирают и проверяют `.deb` для amd64 и arm64. Зависимости от SQLite и glibc определяет `dpkg-shlibdeps`. Минимальные версии зависят от окружения сборки Ubuntu 24.04.
- В GitHub Releases появляются оба пакета и их контрольные суммы в `SHA256SUMS`.
- **Publish APT** берёт последний стабильный релиз, сверяет контрольные суммы и метаданные, создаёт индексы, подписывает `InRelease`, проверяет установку через APT и отправляет коммит в `apt-repo/main`. GitHub Pages публикует его отдельным запуском. Homebrew обновляется независимо.
- В Pages остаётся только текущая версия. При ошибке загрузки старого пакета обнови индексы через `sudo apt update`. Старые пакеты остаются в Releases.

Если релиз уже создан с обоими пакетами, после исправления настроек достаточно запустить **Actions → Publish APT → Run workflow** из `main`. Сверь отпечаток из сводки с записанным при инициализации и опубликуй его в README. В [Actions репозитория apt-repo](https://github.com/Bafomet111/apt-repo/actions) дождись завершения **pages build and deployment**. Проверь, что открываются [публичный ключ](https://bafomet111.github.io/apt-repo/kitpick/kitpick.asc) и [подписанный индекс](https://bafomet111.github.io/apt-repo/kitpick/dists/stable/InRelease). При ошибке 403 на этапе push проверь срок и права `APT_REPO_TOKEN` и правила ветки `main` в `apt-repo`. При нестандартном домене замени адрес ниже.

<a id="install"></a>
## Подключение на Debian или Ubuntu

После первой публикации открой сводку успешного запуска в [GitHub Actions](https://github.com/Bafomet111/kitpick/actions) и найди строку «Kitpick APT fingerprint». На клиенте с curl, gpg и ca-certificates скачай публичный ключ.

```sh
curl -fsSLo kitpick.asc https://bafomet111.github.io/apt-repo/kitpick/kitpick.asc
gpg --show-keys --fingerprint kitpick.asc
```

Сравни весь отпечаток со сводкой. Только при совпадении выполни команды ниже.

```sh
sudo install -Dm644 kitpick.asc /etc/apt/keyrings/kitpick.asc
sudo tee /etc/apt/sources.list.d/kitpick.sources >/dev/null <<'SOURCE'
Types: deb
URIs: https://bafomet111.github.io/apt-repo/kitpick/
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/kitpick.asc
SOURCE
sudo apt update
apt-cache policy kitpick
sudo apt install kitpick
type -a kitpick
/usr/bin/kitpick --version
```

Для обновления выполни `sudo apt update && sudo apt install --only-upgrade kitpick`, для удаления — `sudo apt remove kitpick`.

Подробнее в документации [GitHub Pages](https://docs.github.com/en/pages/getting-started-with-github-pages/configuring-a-publishing-source-for-your-github-pages-site), [секретов окружения](https://docs.github.com/en/rest/actions/secrets#create-or-update-an-environment-secret) и [apt-secure](https://manpages.debian.org/stable/apt/apt-secure.8.en.html).
