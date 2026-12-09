# AGENTS.md — yamusic-tui (форк fl0p3r/yamusic)

> Локальное расположение: `/home/floper/Projects/yamusic-tui`  
> Репозиторий: `https://github.com/fl0p3r/yamusic.git` (ветка `main`)  
> Установленный бинарник: `/home/floper/.local/bin/yamusic`  
> Пользовательский конфиг: `~/.config/yamusic-tui/config.yaml`

---

## 1. Обзор и архитектура проекта

`yamusic-tui` — терминальный клиент Яндекс Музыки на Go + [Bubble Tea](https://github.com/charmbracelet/bubbletea) + [Lip Gloss](https://github.com/charmbracelet/lipgloss), адаптированный под Hyprland scratchpad в терминале `foot` (с поддержкой sixel-обложек).

### Структура пакетов
- `main.go` — точка входа, загрузка `config.InitialLoad()`, запуск Bubble Tea программы.
- `api/` — HTTP-клиент Яндекс Музыки и интеграции:
  - `api.go`, `types.go`, `constants.go`, `feedback.go`, `timeLimitedReader.go` — базовый клиент `YaMusicClient`, поиск (`Search`, `SearchWaves`, `SearchSuggest`), артисты (`ArtistPopularTracks`, `ArtistAlbums`, `ArtistTracks`), альбомы, плейлисты, «Моя волна» (`Rotor*`).
  - `uncensored.go`, `uncensored_test.go` — обход цензуры треков через внешний каталог (режим **Uncensored**).
- `config/` — загрузка/сохранение `config.yaml`, структуры `Config`, `Search`, `WaveConfig`, `Controls`, `Style`.
- `cache/`, `stream/`, `media/` — локальное кэширование треков, потоковое воспроизведение, MPRIS / медиа-хендлеры.
- `ui/components/` — переиспользуемые Bubble Tea компоненты:
  - `playlist/` — левая боковая панель (`Item`, `PlaylistType`: `NONE`, `MYWAVE`, `LIKES`, `LOCAL`, `ALBUMS`, `ARTIST`, `USER`).
  - `tracklist/` — центральная таблица треков/альбомов и заголовок карточки артиста.
  - `tracker/` — нижняя панель плеера (прогресс, громкость, тексты, ошибки).
  - `search/`, `input/`, `waveDialog/` — модальные окна поиска, ввода и настроек волны.
- `ui/model/mainPage/` — основная модель и контроллеры:
  - `mainPage.go` — главный `Update`/`View`, обработка горячих клавиш, раскладок (`Bento` / `Triple`), sixel-перерисовки, справки `[?]`.
  - `initialLoad.go` — стартовая загрузка библиотеки и волны, фоновое переподключение (`waitAndReconnect` -> `RECONNECT_READY`) при старте без сети.
  - `searchControl.go` — поиск треков/волн/артистов, загрузка карточек артистов (`fetchArtistCardData`, `fetchArtistAllTracks`, `openArtistCards`).
  - `playlistControl.go` — управление плейлистами, открытие альбомов (`openAlbum` с ленивой подгрузкой треков), отрисовка списка (`displayPlaylist`).
  - `playControl.go`, `likeControl.go`, `cacheControl.go`, `cover.go` — управление воспроизведением, лайками, кэшем и sixel-обложками.
- `ui/style/`, `ui/helpers/` — цвета, рамки (`RenderTitledBox`), хелперы форматирования.

---

## 2. Ключевые особенности этого форка

1. **Два режима интерфейса (`F2` / `Ctrl+L`)**:
   - `bento` (по умолчанию) и `triple` (с отдельной правой вкладкой для волны / текста песен по `Tab`).
   - При изменении рендера, отступов, ширин колонок или рамок **обязательно** проверять отсутствие разрывов рамок, обрезаний текста и мерцаний, а также прогонять `TestCompactLayoutExactBounds`.
2. **Sixel-обложки (`cover.go`, `drawSixelMsg`)**:
   - В `foot` обложка рисуется поверх TUI через escape-последовательность `\x1b[s\x1b[<row>;<col>H<sixel>\x1b[u` с инкрементальным `sixelSeq`, чтобы старые асинхронные отрисовки не портили экран.
   - При открытии/закрытии оверлеев (`?`, диалоги) или смене раскладки требуется `tea.ClearScreen` + `m.scheduleSixelDraw()`.
3. **Режим Uncensored (`u`)**:
   - Переключается клавишей `u` (сохраняется в `config.Current.Uncensored`).
   - Подменяет зацензуренные треки через каталог `api/uncensored.go`.
4. **Карточки артистов (`playlist.ARTIST`)**:
   - В `searchControl.go` убран жёсткий фильтр `strings.Contains` — поиск работает с опечатками (например, `deepeesh mode` -> `Depeche Mode`).
   - Открытие: через поиск `Ctrl+F` или прямо с любого трека по `Ctrl+J` (`SHOW_ARTIST`).
   - 3 вкладки (`1` / `2` / `3` или `[` / `]`):
     - `[1] Popular` — популярные треки артиста от самого популярного к менее (`ArtistPopularTracks`).
     - `[2] Albums` — альбомы, синглы (`[single]`) и сборники (`[comp]`) по убыванию года; треки конкретного альбома подгружаются лениво при нажатии `Enter` в `openAlbum`.
     - `[3] Search` — общий поиск треков (`res.Tracks.Results` или `Search(artist.Name, SEARCH_TRACK)`).
   - Клавиша `A` в карточке запускает волну по артисту на любой вкладке.
5. **Автопереподключение при старте без сети**:
   - Если при загрузке системы `yamusic` стартует раньше Wi-Fi/DNS (`*url.Error` в `initialLoad`), приложение открывается в локальном режиме и в фоне каждые 3 сек (до 40 попыток) вызывает `waitAndReconnect()`, после чего автоматически перезагружает онлайн-библиотеку через `RECONNECT_READY`.

---

## 3. Команды проверки, сборки и деплоя

### Проверка и тесты (изолированный `HOME`)
> **Важно:** `config.InitialLoad()` читает/пишет `~/.config/yamusic-tui/config.yaml`. При запуске тестов всегда подменяйте `HOME` на временную директорию, чтобы не затронуть реальный конфиг и токен пользователя!

```bash
cd /home/floper/Projects/yamusic-tui
go vet ./...
mkdir -p /tmp/ym_test_home
GOPATH=/home/floper/go HOME=/tmp/ym_test_home go test -v ./...
rm -rf /tmp/ym_test_home
```

### Сборка, установка и перезапуск scratchpad
> **Важно:** Не оставляйте скомпилированный бинарник `yamusic` в корне репозитория при коммите. Для остановки процесса используйте строго `pkill -x yamusic` (никогда `pkill -f yamusic`, чтобы не убить shell-обёртку).

```bash
cd /home/floper/Projects/yamusic-tui
go build -o /home/floper/.local/bin/yamusic .
pkill -x yamusic || true
sleep 0.5
WAYLAND_DISPLAY=wayland-1 XDG_RUNTIME_DIR=/run/user/1000 setsid -f foot --app-id=yamusic-scratchpad -e /home/floper/.local/bin/yamusic >/dev/null 2>&1
sleep 1
pgrep -fl yamusic
```

### Git
```bash
cd /home/floper/Projects/yamusic-tui
git status -s
git add -A && git commit -m "<conventional commit message>" && git push origin main
```

---

## 4. Правила для агента при работе с репозиторием
- Перед любым изменением UI/рендеринга читайте релевантные функции в `ui/model/mainPage/mainPage.go` и `ui/components/*`, не дублируйте логику вычисления ширин.
- При добавлении новых типов `playlist.PlaylistType` добавляйте их **перед** `playlist.USER` (так как `Kind >= playlist.USER` используется для определения пользовательских плейлистов).
- Не добавляйте в репозиторий временные файлы, бинарники или пользовательский `config.yaml` с токеном.
- После любой правки кода: `go vet ./...` -> `go test -v ./...` -> сборка и установка в `/home/floper/.local/bin/yamusic` -> перезапуск `yamusic` в `foot` -> `git commit` и `git push origin main` (если просили задеплоить/запушить).
