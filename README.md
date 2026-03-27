# codechat

CLI чат-ассистент разработчика на базе локальной LLM (Ollama + llama3.2).

Свободный диалог про код: генерация, рефакторинг, отладка, объяснение. Встроенная система бенчмарков для сравнения конфигураций модели.

## Требования

- Go 1.21+
- [Ollama](https://ollama.com/) запущен локально
- Модель `llama3.2` установлена: `ollama pull llama3.2`

## Сборка

```bash
go build -o codechat ./cmd/codechat/
```

## Использование

### Интерактивный чат

```bash
./codechat
```

Флаги:
- `-config path` — путь к файлу конфигурации
- `-profile name` — профиль модели (default, precise, creative)
- `-model name` — переопределение модели
- `-temperature N` — переопределение temperature
- `-session ID` — продолжить сессию
- `-url URL` — URL Ollama (по умолчанию http://localhost:11434)

### Команды REPL

| Команда | Описание |
|---|---|
| `/new` | Новая сессия |
| `/history` | Список сессий |
| `/load <id>` | Загрузить сессию |
| `/context` | Информация о текущем контексте |
| `/profile <name>` | Переключить профиль |
| `/profiles` | Список профилей |
| `/system <text>` | Переопределить system prompt |
| `/clear` | Очистить контекст |
| `/help` | Справка |
| `/exit` | Выход |

### Подкоманды

```bash
./codechat models      # список моделей в Ollama
./codechat sessions    # список сохранённых сессий
./codechat bench       # запуск бенчмарков
```

### Бенчмарки

Сравнение конфигураций модели по качеству и скорости:

```bash
# Все профили, 3 прогона (по умолчанию)
./codechat bench

# Конкретные профили
./codechat bench -profiles baseline,optimized-full -runs 3

# Свой набор тестов
./codechat bench -suite testdata/code_generation_suite.json -output reports/
```

Результат — сравнительная таблица в Markdown и CSV (`reports/`).

## Профили для бенчмарка

| Профиль | Модель | temperature | context | Назначение |
|---|---|---|---|---|
| baseline | llama3.2:3b | 0.7 | 4096 | Контроль: без system prompt |
| optimized-temp | llama3.2:3b | 0.2 | 4096 | Низкая temperature для кода |
| optimized-full | llama3.2:3b | 0.1 | 8192 | Максимальная оптимизация |
| 1b-fast | llama3.2:1b | 0.2 | 2048 | Быстрая лёгкая модель |

## Оптимизация через Modelfile

Кастомные модели для Ollama в `modelfiles/`:

```bash
ollama create llama32-code -f modelfiles/Modelfile.llama32-3b-code
```

## Архитектура

```
cmd/codechat/        — точка входа
internal/
  ollama/            — HTTP-клиент Ollama API
  history/           — JSONL-хранилище диалогов
  config/            — конфигурация и профили
  prompt/            — системные промпт-шаблоны
  bench/             — бенчмарки и отчёты
  ui/                — REPL-интерфейс
```

Стек: Go stdlib first. Без внешних зависимостей.

## Тесты

```bash
# Юнит-тесты
go test ./...

# Интеграционные тесты (требуют запущенный Ollama)
go test -tags=integration ./internal/ -v -timeout 10m
```
