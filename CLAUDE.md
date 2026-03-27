# CLAUDE.md

## Проект

**codechat** — Go CLI-утилита для диалога с локальной LLM (Ollama + llama3.2), оптимизированной под помощь с кодом. Включает систему бенчмарков для сравнения конфигураций модели.

## Стек

- **Go** (stdlib first — без внешних зависимостей)
- **Ollama REST API** (`http://localhost:11434`)
- **JSONL** для хранения истории диалогов

## Структура пакетов

```
cmd/codechat/        — точка входа, CLI-флаги, подкоманды
internal/ollama/     — HTTP-клиент Ollama API (Chat, ChatStream, ListModels, Ping, CreateModel)
internal/history/    — JSONL-хранилище сессий, TruncateToFit
internal/config/     — AppConfig, ModelProfile, LoadConfig, DefaultConfig
internal/prompt/     — системные промпт-шаблоны (4 предопределённых)
internal/bench/      — Runner, QualityChecker, Comparator, BenchReport
internal/ui/         — REPL-цикл, команды /new /load /profile /help и т.д.
```

## Сборка и запуск

```bash
go build -o codechat ./cmd/codechat/
./codechat                          # интерактивный чат
./codechat models                   # список моделей в Ollama
./codechat sessions                 # история сессий
./codechat bench -profiles baseline,optimized-full -runs 3
```

## Тесты

```bash
# Юнит-тесты (не требуют Ollama)
go test ./internal/ollama/ ./internal/history/ ./internal/prompt/ ./internal/bench/

# Интеграционные тесты (требуют запущенный Ollama)
go test -tags=integration ./internal/ -v -timeout 10m
```

Пакет `internal/config` имеет проблему с запуском тестов на Windows из-за антивируса (блокировка temp-бинарников). Код корректен, это ограничение среды.

## Ключевые соглашения

### Stdlib first
Никаких внешних зависимостей. Только стандартная библиотека Go.

### Конвертация Message
Существуют два типа сообщений:
- `ollama.Message` — для API-запросов (Role, Content)
- `history.Message` — для хранения (Role, Content, Timestamp, TokenEstimate)

Конвертация централизована в `internal/ui/repl.go:toOllamaMessages()`. При добавлении полей — менять только там.

### Профили модели
Конфигурации в `configs/default.json`. Профили для бенчмарка: `baseline`, `optimized-temp`, `optimized-full`, `1b-fast`. Профили для REPL: `default`, `precise`, `creative`.

Пустой `system_prompt_template: ""` в профиле допустим — модель работает без system prompt (используется в `baseline`).

### TruncateToFit
`history.TruncateToFit` удаляет сообщения **парами** (user+assistant) из середины истории, сохраняя первое (system) и последние 2 сообщения. При len==4 — удаляет одно.

### Бенчмарки
`bench.QualityChecker` использует `exec.CommandContext` с таймаутом 30s для компиляции Go-кода. Трейт `compiles_go` реально запускает `go build` во временной директории.

## Конфигурация

Конфиг загружается из файла (`-config path`) или через `config.DefaultConfig()`. CLI-флаги переопределяют значения из файла.

Для бенчмарков использовать: `./codechat -config configs/default.json bench ...`

## Что не реализовано (P2-P3 из code-review)

- Валидация полей конфигурации (Temperature в диапазоне, MaxTokens > 0)
- Structured logging (сейчас fmt.Fprintf)
- Оптимизация ListSessions (сейчас O(n) на файл)
- Улучшенная оценка токенов для UTF-8/кириллицы
