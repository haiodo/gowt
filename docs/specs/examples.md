# Проверка примеров на macOS arm64

19 декабря 2026 года, main, 5bcb1816. Из 52 исполняемых пакетов 51 показал окно, один создал файл. Подтверждены две визуальные проблемы. Отдельно выявлена ошибка проверки снимков.

## Воспроизведение

1. Список исполняемых пакетов получен через `go list -f '{{if eq .Name "main"}}{{.ImportPath}}{{end}}' ./examples/...`. Вложенных модулей нет. [controlexample](../../examples/controlexample/controlexample_manual.go) объявляет пакет библиотеки.
2. Прошли `make examples-check`, `go build -o /tmp/gowt-example-bins/ ./examples/...` и `go test -count=1 ./examples/...`. Сборка `go build ./examples/...` прошла также с CGO_ENABLED=0 для windows/amd64 и linux/amd64 с предупреждением о запрете записи кеша метаданных Go. GUI на этих ОС не запускался.
3. [Сценарий снимков](../../tooling/docs-shots.sh) запускался с OUT во временном каталоге и меткой audit. Получены 42 снимка обычных примеров, 8 приложений и 24 варианта catalog. Сценарий проверяет наличие непустого файла. Код завершения каждого приложения отдельно не сохраняет.
4. Дополнительно выполнены GUI-тесты с GOWT_GUI_TEST=1 и три [интерактивных сценария](interaction.md). Обычное закрытие пользователем для каждого окна не проверялось.

## Проблемы

1. [booker](../../examples/booker/main.go). После Book правая часть подтверждения и списка перелетов была обрезана. [Снимок до исправления](booked.png). После исправления [регрессионный тест](../../examples/booker/booker_gui_test.go) прошел для обоих направлений на macOS.
2. [theme](../../examples/theme/main.go). Заголовок пересекает системные кнопки окна на двух снимках с GOWT_SNAP_SCREEN=1, включая повтор с задержкой 1500 мс. [Снимок](theme.png). Причина не установлена. Нужна проверка обычного запуска без режима захвата.
3. [gfxpng](../../examples/gfxpng/main.go). Сценарий завершился с кодом 1 и единственным сообщением FAILED example-gfxpng-audit.png. Пример штатно записывает hello.png в рабочий каталог. После аудита локальный [сценарий macOS](../../tooling/docs-shots.sh) запускает этот пример в отдельном временном каталоге и проверяет формат файла. В отдельной проверке получен PNG 320x160. Существующий hello.png сохранил контрольное содержимое. Полный набор снимков после изменения не запускался.

Сообщение Multiline does not apply to Label в [boundary](../../examples/boundary/main.go) предусмотрено примером.

## Покрытие 52 программ

Пути указаны относительно examples. Каждая программа в таблице собрана и запущена. Снимок подтверждает появление окна. Остальные действия перечислены только там, где их проверяли.

| Программы | Результат |
|---|---|
| apps/chat, apps/dashboard, apps/editor, apps/files, apps/mail, apps/monitor, apps/settings, apps/tracker | Восемь снимков. Monitor накапливает данные 62 секунды. В settings поиск и кнопки навигации имеют пустые обработчики. |
| catalog | 24 снимка виджетов |
| gfxpng | Выходной файл проверен отдельно |
| booker, counter, timer | Снимки и действия через QA. Обрезание в booker исправлено после первого запуска. |
| theme | Два снимка с перекрытием заголовка |
| chatmock | Снимок и шесть тестов с тегом gowtqa. Смена канала, отправка, нижняя панель, прокрутка, изменение ширины и ошибки опций. |
| qa | Снимок, TestGreet, TestLoad, TestClear |
| rex | Снимок, TestAppearanceSwitch, TestSidebarStates, TestSidebarHideShowRestoresToolbar, TestSettingsUpDown |
| tempconv | Снимок и TestTemperatureConversion |
| boundary, browser, brush, circledraw, clipboard, dialogs, dnd, events, fps | Снимки начального состояния |
| gfxcanvas, gfxeditor, graphics, hello, hybrid, icons, jface, large-text, layouts | Снимки начального состояния |
| livereload, logviewer, master, materialpanel, openfiles, panesoverlay, print, puzzle | Снимки начального состояния |
| quit, rows, sidebartable, styledtext, swtdirect, syntax, webview, widgets | Снимки начального состояния |

Просмотрены все 74 снимка начального состояния. На этом этапе заметили перекрытие в theme. Для выявления обрезания в booker понадобился дополнительный снимок после нажатия кнопки.

Все 14 перечисленных GUI-тестов примеров прошли. Проверка не охватывает все действия, системную печать, межпроцессное перетаскивание и долгую работу.
