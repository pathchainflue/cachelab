# cachelab

**Вставь свои JSON-запросы и узнай, в каком байте умер твой кэш.**

![Пример отчёта: где обрывается префикс кэша](docs/screens/result-1280x800.png)

Локальный диагностический инструмент для implicit / explicit context caching в Gemini и Vertex AI. Работает на **уже снятых** JSON-запросах: без правок в коде приложения, без обязательного API-ключа, на любом языке. Один статический бинарь, без телеметрии, без записи в ваш GCP-проект.

**SEO-гайд:** [Почему cachedContentTokenCount = 0 и где умирает префикс кэша](docs/why-gemini-cache-misses.md) · **Безопасность:** [SECURITY.md](SECURITY.md)

## Implicit vs explicit

| | Implicit | Explicit |
|---|---|---|
| Включён | по умолчанию во всех проектах | вручную через API |
| Скидка на чтение | Gemini 4+: 95%, Gemini 3 и 2.5: 90%, Gemini 2 и старше: 75% | та же, что у implicit для моделей, где explicit есть |
| Хранение | бесплатно | платно за токен-час |
| Запись | по цене обычного input | 1.0× (с 2027-01-12 для Gemini 4 Hydrogen/Neon — 1.25×) |
| Время жизни | до 24 ч, чаще меньше | TTL, по умолчанию 60 минут, максимума нет |
| Доступность | все поддерживаемые модели | **не у Gemini 4** (Hydrogen, Neon, Carbon, Argon) |

Цифры сверены с [документацией кэша](https://docs.cloud.google.com/gemini/platform/models/capabilities/context-caching) и [прайсом](https://cloud.google.com/vertex-ai/generative-ai/pricing) на 2026-12-09. Если прайс в бинаре старше 90 дней, отчёт об этом скажет.

## Почему explicit не даёт скидки

Скидка на *чтение* кэша одинаковая. Explicit покупает не экономию, а **детерминированность**: именованный кэш, TTL под вашим контролем, гарантированное попадание, когда вы ссылаетесь на ресурс. За это вы платите запись и хранение.

Формула, которую печатает инструмент:

```
explicit выгоден, если  D · N · (1 − h)  >  W + s·H/p
```

Если implicit и так попадает, explicit вам навредит. Если префикс сломан датой в system prompt, explicit тоже не спасёт — вы будете писать новый кэш каждый день.

## Безопасность ключа

- Ключ живёт в памяти процесса. «Запомнить» — файл `0600` (Unix) или DPAPI-blob (Windows). В открытом виде на диск на Windows — никогда.
- Ключ не попадает в логи, HTML, JSON, Markdown. Это проверяет тест.
- Отчёт по умолчанию без текста промптов, только пути, смещения и короткие сниппеты. `--include-snippets` включает тексты и ставит предупреждение в шапку.
- Офлайн (`cachelab`, `analyze`, `scenarios --offline`) не создаёт HTTP-клиент. Live ходит только на `generativelanguage.googleapis.com` и `*.aiplatform.googleapis.com`.
- Инструмент не создаёт, не меняет и не удаляет `cachedContents` в вашем проекте.

## Установка

Скачайте архив с GitHub Releases и положите `cachelab` / `cachelab.exe` в PATH. Это и есть основной способ.

```
# winget (когда пакет опубликован)
winget install cachelab

# brew (когда tap опубликован)
brew install cachelab

# docker — опция, не требование
docker build -t cachelab .
docker run --rm -p 127.0.0.1:0:0 cachelab --no-open
```

Сборка из исходников:

```
CGO_ENABLED=0 go build -o cachelab .
```

## Использование

```
cachelab                                  # demo в браузере, офлайн
cachelab analyze req.jsonl
cachelab analyze req.jsonl --json
cachelab scenarios --offline
cachelab live --key-env GEMINI_API_KEY --model gemini-4-hydrogen req.jsonl
cachelab live --sa creds.json --project p --location global req.jsonl
```

Общие флаги: `--mode structural|raw`, `--segment-order system-first|contents-first|tools-last`, `--prices file.json`, `--out report.html`, `--max-cost-usd`, `--no-open`, `--include-snippets`, `--volatile-every request|hour|day|never`.

## Чего инструмент не знает

- Офлайн-токены — оценка «4 символа ≈ 1 токен», ±15% (не-ASCII ±25%). Это не `countTokens`.
- Частота летучего литерала (дата, UUID) по двум запросам не видна. Без `--volatile-every` инструмент ставит `day` только если литерал похож на дату/UUID, иначе `request`, и пишет это в `cost.assumption`. Диапазон worst/best всегда рядом. Если частота неизвестна — `h: null`, а не правдоподобный ноль.
- Цены хранения explicit для Gemini 3.x в публичной таблице на 2026-12-09 не подтверждены (`storageVerified: false`). Сценарий `explicit` в этом случае **не считается**, вместо нуля — «укажите `--prices`».
- Один запрос не доказывает стабильность префикса (`kind: insufficient_data`).
- `structural` игнорирует пробелы; кэш Gemini — нет. Для байтов используйте `--mode raw`.

Бросьте JSONL двух последовательных `generateContent` тел в окно. Полоса сегментов покажет, где префикс ещё зелёный и с какого байта всё красное.

## Для мейнтейнеров

Фикстуры `testdata/*.jsonl` (кроме `below-minimum` и `tiny/`) генерируются скриптом `testdata/gen.py`. Нужен Python 3:

```
python testdata/gen.py
```

Это не зависимость бинаря: пользователю Python не нужен. Golden-снимки обновляются так:

```
go test ./internal/analyze -update
```

## Лицензия

MIT. См. `DECISIONS.md` про расхождения с документацией и про то, что инструмент сознательно не врёт.
