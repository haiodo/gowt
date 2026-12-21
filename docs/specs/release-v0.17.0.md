# Подготовка v0.17.0

1. Разобрать [CI для da964ed2](https://github.com/haiodo/gowt/actions/runs/50723424616). Проверить все завершившиеся задания.
2. Исправить выход Combo за границы окна Booker на Windows, сохранив проверку геометрии.
3. Добавить в docs/img снимки Login для трех платформ. Проверить shot-check и доступность примера в каталоге.
4. Проверить изменения после v0.16.9, обновить CHANGELOG и явно указать несовместимые изменения.
5. Проверить CI на итоговом коммите main, включая исправление слоев macOS. Создать аннотированный тег только для проверенного коммита.

## Проверки macOS

В [предыдущем запуске](https://github.com/haiodo/gowt/actions/runs/50511733697) после пропуска TestTitleToolbarHeightFallback следующий тест TestSidebarHide завис на отправке задачи в главный поток. Проверить оба теста в одном процессе. Перенести пропуск с потока обработки окон в горутину теста. Проверить захват первого кадра TestGfxShotShowsEditField по артефактам CI.

## Результаты локальных проверок

- GitHub Actions для da964ed2 завершился с ошибками Linux, Windows и macOS. Проверки robust и vuln прошли. В журнале macOS повторились зависание TestSidebarHide и выход изображения за границы холста в TestGfxShotShowsEditField.
- Исправления находятся в локальных коммитах 344c4a90 и 78c146f2. Прошли xcheck, api-check, licence-check, docs-counts, map-check, shot-check и go vet для затронутых пакетов. Проверка итогового коммита на GitHub остается условием выпуска.
- Windows и Linux ARM64 в UTM прошли TestBookingGeometry и TestTitleToolbarHeightFallback. На Linux использован Xvfb.
- На macOS TestBookingGeometry прошел. В одном процессе TestTitleToolbarHeightFallback пропущен для нативной панели, затем TestSidebarHide прошел. Раньше вызов Skip завершал поток TestMain.
- При создании редактора AllowFieldOverflow отключал обрезку изображения у родительского gfx-холста. Теперь холст сохраняет обрезку. Изменения не затрагивают обычные поля. На macOS прошли TestAllowFieldOverflow, TestGfxShotShowsEditField и TestGfxShotWaitsForFrame.
- Проверка снимков находит 75 комплектов по три платформы. Отсутствие снимков Login останавливало Linux до сборки Docker-образа. Последующие запуски контейнеров завершались кодом 125.

Для перехода на v0.17.0 нужно заменить обращения к `look.BarMetrics.Top` на `look.BarMetrics.CardTop`. При вызове из потока интерфейса `Job.Wait` возвращает ошибку. Для обработки завершения на этом потоке используется `Job.Then`.
