# Почему `cachedContentTokenCount` равен нулю: где умирает префикс-кэш Gemini и Vertex AI

**cachelab** — локальный офлайн-инструмент, который сравнивает два соседних JSON-тела `generateContent`, находит **первый байт расхождения** и объясняет, почему implicit или explicit context caching не срабатывает.

- Репозиторий: [github.com/pathchainflue/cachelab](https://github.com/pathchainflue/cachelab)
- Установка: [Releases](https://github.com/pathchainflue/cachelab/releases) (бинарь без Go и без облака)

---

## Симптом: в логах кэш «есть», в счёте — как будто его нет

Типичная картина в Gemini API и Vertex AI:

- `cachedContentTokenCount: 0` при каждом запросе;
- счёт за input-токены не падает, хотя system prompt и tools не менялись;
- после включения **explicit caching** экономии нет, зато появляются плата за запись и хранение;
- в **Gemini 4** explicit caching недоступен — остаётся только implicit, и он тоже промахивается.

Причина почти никогда не в «кэш выключен». Чаще префикс **ломается в середине payload**: другой порядок полей, пробел, дата в system message, новый tool call в истории, UUID в шаблоне.

Поисковые запросы, под которые написана эта страница:

- why is cachedContentTokenCount 0 gemini
- gemini context caching not working
- vertex ai cache hit rate drops
- implicit caching gemini 4 bill unchanged
- explicit caching not worth it vertex ai

---

## Проверка за 30 секунд без установки

Снимите **два подряд идущих** полных тела запроса (`generateContent`) в JSON или JSONL. Сравните **побайтово** (не «похоже по смыслу»).

1. Если первое расхождение **внутри `contents[i]`** — кэш убивает **история диалога** (новое сообщение, изменённый tool result, другой порядок сообщений).
2. Если расхождение **до `contents`** — смотрите `systemInstruction`, `tools`, порядок ключей и пробелы в JSON.
3. Если в system prompt есть **текущая дата, время, UUID, session id** — префикс меняется каждый запрос или каждый час. Implicit TTL до 24 часов вам не поможет стабильно попадать.

cachelab автоматизирует то же самое: цветная полоса сегментов, смещение в байтах и символах, оценка стоимости implicit vs explicit (с явными допущениями).

```text
cachelab analyze requests.jsonl
cachelab analyze requests.jsonl --mode raw --json
```

Режим `--mode raw` важен: Gemini считает кэш по **сырым байтам**, а не по «структурно одинаковому» JSON.

---

## Implicit vs explicit: почему explicit — не «скидка»

| | Implicit | Explicit |
|---|---|---|
| Включение | по умолчанию | через API / cachedContents |
| Скидка на **чтение** кэша | 75–95% в зависимости от поколения модели | та же, что implicit |
| Хранение | бесплатно | платно (токен-час) |
| TTL | до ~24 ч, не гарантирован | задаёте вы |
| Gemini 4 (Hydrogen, Neon, …) | да | **нет** |

Скидка на чтение одинакова. Explicit покупает **предсказуемость**: именованный кэш, TTL, гарантированное попадание по ссылке на ресурс. Если implicit уже попадает, explicit **увеличит** счёт. Если префикс сломан датой в system prompt, explicit заставит вас **перезаписывать кэш** снова и снова.

Упрощённая формула, которую показывает cachelab:

```text
explicit выгоден, если  D · N · (1 − h)  >  W + s·H/p
```

где `h` — доля попаданий implicit, `W` и хранение — стоимость explicit, `D` и `N` — ваш трафик. Один запрос не доказывает стабильный `h`; инструмент помечает такие случаи как `insufficient_data`.

---

## Частые поломки префикса (реальные классы багов)

### 1. System message не в начале сериализации

Некоторые SDK и прокси кладут `messages` раньше `system` / `tools`. Для API это **другой префикс**, кэш промахивается при каждом вызове, хотя «логически» system тот же.

### 2. Напоминание агенту на каждом шаге

Добавление одной строки в середину `contents` обнуляет общий префикс для всех последующих токенов. В логах это выглядит как «кэш включён, hit rate 3%».

### 3. Дата или UUID в system prompt

`Today's date is 2026-12-10` — классический летучий литерал. Без фиксации префикса вы платите полный input снова. cachelab помечает такие фрагменты и считает worst/best по `--volatile-every request|hour|day`.

### 4. Пробелы и порядок ключей

`--mode structural` в cachelab игнорирует незначимые пробелы; **кэш Gemini — нет**. Для продакшена всегда проверяйте `raw`.

### 5. Gemini 4 только implicit

Если вы мигрировали на Gemini 4 и ждали explicit cachedContents — их нет. Нужно чинить префикс под implicit, а не покупать то, что API не предлагает.

---

## Безопасность для корпоративного использования

- Ключ API **не уходит** в отчёты HTML/JSON/Markdown (покрыто тестами).
- Офлайн-режимы **не открывают** HTTP-клиент.
- Live ходит только на `generativelanguage.googleapis.com` и `*.aiplatform.googleapis.com`.
- Инструмент **не создаёт и не удаляет** `cachedContents` в вашем GCP-проекте — только диагностика по снятым payload.

Подробнее: [SECURITY.md](../SECURITY.md) в корне репозитория.

---

## Чего cachelab намеренно не обещает

- Офлайн-оценка токенов: ~4 символа на токен, погрешность ±15% (не-ASCII ±25%). Это не замена `countTokens`.
- Цены хранения explicit для части моделей Gemini 3.x могут быть не подтверждены в публичном прайсе — сценарий явно помечается в отчёте.
- Один JSONL из двух запросов не доказывает долгосрочный hit rate.

Честные ограничения в README — часть доверия. Инструмент не рисует «экономию 90%», если данных недостаточно.

---

## Быстрый старт

```text
# демо в браузере, без сети
cachelab

# два запроса в JSONL
cachelab analyze my-requests.jsonl --out report.html

# live против API (опционально)
cachelab live --key-env GEMINI_API_KEY --model gemini-2.5-flash my-requests.jsonl
```

Скачайте бинарь для Windows, Linux или macOS на [странице релизов](https://github.com/pathchainflue/cachelab/releases).

---

## Связанные материалы

- [Документация Google: context caching](https://cloud.google.com/vertex-ai/generative-ai/docs/context-cache/context-cache-overview)
- [Прайс Vertex AI](https://cloud.google.com/vertex-ai/generative-ai/pricing)
- Исходный код и CI: [pathchainflue/cachelab](https://github.com/pathchainflue/cachelab)

*Обновлено: 2026-12-10. Цифры скидок и доступность explicit сверяйте с актуальной документацией Google — cachelab вшивает прайс в `prices.json` и предупреждает, если ему больше 90 дней.*