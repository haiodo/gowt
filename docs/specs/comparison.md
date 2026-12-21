# Сравнение настольных API

Основание - [план](2026-12-19-facade-audit.md), [аудит исходников GOWT](api.md) и официальные справочники. Для SwiftUI выбрана macOS, для iced - Rust, для Qt 6 - QML. Ссылки ведут на обновляемые справочники. Код конкурентов не запускался. Сравнение описывает конкретные пути реализации, без выводов о скорости или превосходстве библиотеки.

## Регистрация

- GOWT. [Fields](../../fields.go) отвечает за пару подписи и контрола. [Form](../../layout.go) закрепляет края виджетов. При переносе привычек из SwiftUI это разные задачи. Разработчик отдельно передает доступное имя, состояние отправки и сообщение об ошибке.
- SwiftUI. [Form](https://developer.apple.com/documentation/swiftui/form) задает платформенное оформление ввода, [SecureField](https://developer.apple.com/documentation/swiftui/securefield) принимает подпись и привязку. Условия отправки задает приложение.
- iced. [TextInput](https://docs.iced.rs/iced/widget/struct.TextInput.html) получает значение и обработчик сообщения, пароль скрывает secure. Постоянная подпись и ошибка входят в композицию экрана.
- Qt. [TextInput](https://doc.qt.io/qt-6/qml-qtquick-textinput.html) предоставляет echoMode, validator и acceptableInput. Проверка повторного пароля и ответа сервера остается приложению.

Приоритет GOWT - показать один законченный путь от подписи до доступной ошибки. Проверять отдельно неверный адрес и отказ сервера после отправки.

## Справочник

- GOWT. [Split](../../widgets_container.go) и [Table](../../widgets_list.go) решают раскладку и отображение. При фильтрации приложение должно сохранить выбор по идентификатору или очистить детали.
- SwiftUI. [NavigationSplitView](https://developer.apple.com/documentation/swiftui/navigationsplitview) связывает колонки с навигацией и управляет их видимостью. Переход в стек при компактном классе размера нельзя автоматически переносить на узкое окно macOS.
- iced. [PaneGrid](https://docs.iced.rs/src/iced_widget/pane_grid.rs.html) передает событие изменения размера. Обновление состояния панелей явно описывается приложением.
- Qt. [SplitView](https://doc.qt.io/qt-6/qml-qtquick-controls-splitview.html) распределяет место между панелями с ограничениями размеров. Одной панели достается остаток.

Для GOWT важен пример с удалением выбранной строки из результатов поиска и возвратом из деталей в узком окне.

## Редактор

- GOWT. [Shortcut и Window.OnKey](../../menu.go) дают два способа назначить клавишу. Обработчик сохранения и состояние доступности должны быть общими для панели и меню. [Window.OnClose](../../gowt.go) позволяет отклонить закрытие.
- SwiftUI. [CommandMenu](https://developer.apple.com/documentation/swiftui/commandmenu) встраивает команды в строку меню macOS.
- iced. [Сообщения и update](https://docs.iced.rs/iced/) позволяют направить клавиатурное событие и нажатие кнопки в одну ветку обработки.
- Qt. [Action](https://doc.qt.io/qt-6/qml-qtquick-controls-action.html) объединяет доступность, клавишу и действие для нескольких представлений команды.

Критерий для GOWT - после отмены последней правки меню и кнопка одновременно выключаются. Сначала проверить общую привязку. История документа и восстановление после ошибки записи требуют отдельного теста.

## Монитор

- GOWT. [App.Job](../../jobs.go) передает контекст и поддерживает Cancel. Закрытие одного окна при открытом втором требует явной связи с окончанием работы. Обработчик попытки закрытия может сработать до отказа в закрытии.
- SwiftUI. [task](https://developer.apple.com/documentation/swiftui/view/task(priority:_:)) связывает отмену задачи с исчезновением представления. Работа должна реагировать на отмену.
- iced. [Subscription](https://docs.iced.rs/iced/struct.Subscription.html) описывает активный поток. Среда выполнения прекращает подписку, когда приложение перестает ее возвращать.
- Qt. [Timer](https://doc.qt.io/qt-6/qml-qtqml-timer.html) поддерживает периодическое обновление и остановку через running. Остановка таймера сама по себе не отменяет внешнюю операцию.

Критерий для GOWT - отмененное закрытие сохраняет поток, фактическое закрытие прекращает обновления только этого окна.

## Настройки

- GOWT. [Fields](../../fields.go) учитывает платформенное выравнивание. [Grid](../../layout.go) задает один интервал по обеим осям. [Section](../../section.go) задает собственные поля.
- SwiftUI. [Стандартный интервал](https://developer.apple.com/documentation/swiftui/hstacklayout/spacing) позволяет оставить расстояние системе. Form применяет оформление к содержимому.
- iced. [Композиция](https://docs.iced.rs/iced/) позволяет задавать интервал и внутренние отступы контейнера явно.
- Qt. [Qt Quick Layouts](https://doc.qt.io/qt-6/qtquicklayouts-overview.html) учитывает интервалы во внутреннем размере. Две растягиваемые колонки с разным содержимым могут получить разную ширину.

Вывод для GOWT - проверять вложенность и естественный размер элементов. В первую очередь нужны [правила компоновки](defaults.md) и проверенные примеры. Сравнение не обосновывает замену существующих контейнеров.

## Rust. Rune и GPUI Kit

Сравнение по исходникам двух закрепленных ревизий. Одинаковая единица сравнения - экран на публичном API с готовыми компонентами. Дополнительно отмечено, какие возможности дает нижний слой. Сборка, визуальная оценка и измерения производительности этих библиотек не проводились.

| Слой | [Rune 89439bf](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/README.md) | [GPUI Kit ac69073](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/README.md) |
|---|---|---|
| Основа | Rust, собственный рендерер и компоновка. Функция view строит дерево из состояния. Проект помечен как предварительная версия. | Rust, GPUI отвечает за основу интерфейса. gpui-base предоставляет поведение, gpui-component добавляет оформление. |
| Уровень сравнения с GOWT | [rune-kit](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/crates/rune-kit/README.md#L11-L19) для готовых элементов, rune для компоновки | gpui-component для готовых элементов. Пакет gpui-kit экспортирует также GPUI и gpui-base. |

### Регистрация

- Rune. [Field](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/crates/rune-kit-core/src/controls/field.rs#L14-L70) рисует подпись. TextInput отдельно получает доступное имя, secure и invalid. Приложение передает ошибку, которая заменяет нижнюю подсказку. [Реализация](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/crates/rune-kit-core/src/controls/field.rs#L136-L175) создает область для немедленного объявления ошибки. Реальное озвучивание не проверено.
- GPUI Kit. [Field](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/form/field.rs#L123-L178) принимает label, description и error. Ошибка временно заменяет описание. [Input](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/input/input.rs#L60-L70) различает роль PasswordInput. Связь ошибки с доступным именем не установлена.
- GOWT. [Field](../../fields.go) передает дополнительные параметры подписи. Для подсказки и ошибки потребуется собственная композиция. Общая для трех библиотек задача приложения - проверить данные и определить момент блокировки отправки.

Критерий для формы регистрации - после ошибки адреса заменяется только пояснение этого поля. После исправления возвращается подсказка. Подпись остается видимой, пароль скрыт, сообщение переносится в ширину поля.

### Справочник

- Rune. [Combobox, Table и SplitView](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/crates/rune-kit/README.md#L72-L89) дают фильтрацию вариантов, выбор ячеек и разделение панелей. Связь фильтра с таблицей и карточкой задает приложение.
- GPUI Kit. [TableDelegate.row_key](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/table/delegate.rs#L197-L214) позволяет сохранить выбор по устойчивому ключу. После обновления строк приложение вызывает refresh. Скрытый выбор возвращается после снятия фильтра. [Сортировку](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/table/delegate.rs#L28-L45) реализует приложение.
- GOWT. [TableView.Selected и Select](../../widgets_list.go) работают с индексами. Для макета справочника хранить ключ выбранной записи отдельно. После сортировки проверять, что карточка относится к прежней записи. Если фильтр скрыл ее, скрыть карточку и восстановить выбор после снятия фильтра.

### Редактор

- Rune. [TextEdit](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/crates/rune/README.md#L277-L289) содержит ограниченную историю правок. [Пример меню](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/examples/settings/src/controls.rs#L198-L249) показывает назначение клавиш.
- GPUI Kit. Компоненты предоставляют [AppMenuBar](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/menu/app_menu_bar.rs#L19-L55) и экспортируют [History и UndoHistory](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/history.rs#L1) из gpui-base.
- GOWT. Для сравнения разделить отмену ввода и отмену команды документа. Проверять изменение текста, переименование документа, сохранение и отклоненное закрытие. Автоматическое предупреждение о несохраненных данных в обоих Rust-проектах не подтверждено.

### Монитор

- Rune. [Live и task::serve](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/crates/rune/README.md#L96-L103) применимы для обновляемых данных. [Пример прокрутки](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/examples/todo/src/main.rs#L70-L73) показывает отдельную часть задачи.
- GPUI Kit. [VirtualList и VirtualListScrollHandle](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/virtual_list.rs#L1-L18) доступны в компонентном слое из gpui-base. Они покрывают отображение журнала. Владение источником данных требует отдельной проверки.
- GOWT. Сопоставлять VirtualTable с отображением журнала, App.Job с источником. Для обеих Rust-библиотек автоматическая отмена работы при закрытии одного окна не подтверждена. В GOWT проверить Window.OnDispose с Job.Cancel при двух открытых окнах.

### Настройки и компоновка

- Rune. [Пример настроек](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/examples/settings/src/controls.rs#L10-L48) собирает группы явно. [Базовая компоновка](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/crates/rune/README.md#L155-L187) поддерживает Flexbox, Grid и Block. Однострочный текст и нулевое сжатие требуют проверки длинных подписей.
- GPUI Kit. [SettingItem](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/setting/item.rs#L173-L198) объединяет описание настройки и поле. [Ключевые слова](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/setting/item.rs#L339-L388) расширяют поиск. [Form](https://github.com/longbridge/gpui-kit/blob/ac69073c389c36ab5d86dd6e1125f2d70dc49832/crates/component/src/form/form.rs#L40-L73) задает положение подписи отдельно от числа колонок. Автоматическая перестройка при сужении окна не подтверждена.
- GOWT. В [settings](../../examples/apps/settings/main.go) уже есть секции и поля. Проверить поиск по тексту и сохранение фокуса при смене темы. Варианты расположения подписи и интервалов включены в [испытание формы](defaults.md#сравнение-форм-на-macos).

### Проверка интерфейса агентом

[Rune](https://github.com/anomalyco/rune/blob/89439bfb666da46c625fc4b628b88808087bd95f/README.md) предлагает агенту запуск без окна, PNG, дерево элементов и сценарный ввод. В GOWT уже есть [gowtqa](../qa.md) для действий, дерева и снимков и [gowtsnap](../screenshots.md) для стартового кадра. На macOS в этой проверке требовался WindowServer. Для оценки первого результата агента использовать один сценарий с проверкой дерева и снимка после действия. В [booker](interaction.md) полное сообщение присутствовало в дереве даже при обрезании на экране.
