# Финальный проект 1 семестра — простой уровень

Учебный HTTP API на Go для загрузки CSV из ZIP в PostgreSQL и выгрузки содержимого БД обратно в ZIP. Следующий этап — расширение до продвинутого уровня (TAR и SSH-деплой).

## Требования

- Linux (Ubuntu/WSL2) с Bash и `curl`.
- Go 1.23.3 или новее в пределах совместимой версии.
- PostgreSQL 15+ и клиент `psql`, порт `5432`.
- Для автоматического создания учебной роли на локальной машине — доступ `sudo` к пользователю `postgres`.

## Подготовка в Ubuntu/WSL

```bash
sudo apt update
sudo apt install -y postgresql postgresql-client curl unzip zip
sudo service postgresql start
./scripts/prepare.sh
```

`prepare.sh` скачивает Go-зависимости, подключается к PostgreSQL и создаёт таблицу `prices`. Если локальная учебная роль/БД отсутствует, пытается создать их через `sudo -u postgres`.

Параметры подключения по умолчанию (заданы в задании): `POSTGRES_HOST=localhost`, `POSTGRES_PORT=5432`, `POSTGRES_USER=validator`, `POSTGRES_PASSWORD=val1dat0r`, `POSTGRES_DB=project-sem-1`.

**Это учебные реквизиты.** Для настоящего сервера нужны отдельные секреты и безопасная конфигурация подключения.

## Запуск и остановка

```bash
./scripts/run.sh
curl -i http://localhost:8080/healthz
```

Приложение запускается в фоне после сборки. Журнал: `.build/price-api.log`; PID: `.build/price-api.pid`. Остановить:

```bash
kill "$(cat .build/price-api.pid)"
```

Изменить порт HTTP можно через `APP_PORT`.

## API

`POST /api/v0/prices` принимает ZIP с одним CSV (с заголовком `id,name,category,price,create_date`). Поддерживаются загрузка через `multipart/form-data` в поле `file` (так делают автотесты) и прямое тело запроса с ZIP. Ограничение на размер HTTP-запроса — 20 MiB.

```bash
curl -F "file=@sample_data.zip" http://localhost:8080/api/v0/prices
```

Ответ — JSON: `total_items` (добавленные строки), `total_categories` (различные категории в БД), `total_price` (общая стоимость всех строк БД). На простом уровне дубликаты намеренно не фильтруются.

`GET /api/v0/prices` возвращает ZIP с файлом `data.csv`, содержащим все строки из БД:

```bash
curl -o prices.zip http://localhost:8080/api/v0/prices
unzip -p prices.zip data.csv
```

## Тестирование

```bash
go test ./...
./scripts/tests.sh 1
```

Исходный `scripts/tests.sh` и `.github/workflows/go_check.yaml` менять нельзя. После каждого коммита просматривайте результаты **Test Level 1** в GitHub Actions; общий зелёный статус не означает, что прошли все уровни.

## О проекте

Учебная работа первого семестра ИТМО. Для вопросов по реализации — автор репозитория.
