package ui

import (
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/4codegit/MUALLIM_PRO/client"
)

type Dashboard struct {
	controller Controller
	container  *fyne.Container

	statusLabel *widget.Label
	stack       *fyne.Container
	page        fyne.CanvasObject
	tabBar      *fyne.Container
	tabButtons  []*widget.Button
	activeTab   int
	tabs        []fyne.CanvasObject
	refreshers  []func()

	filters    *filters
	refreshBtn *widget.Button
	deleteBtn  *widget.Button

	journalPage     *fyne.Container
	gradesContainer *fyne.Container
	gradesTable     *widget.Table
	keyGrabber      *keyInterceptor
	students        []client.Student
	dates           []client.Day
	selectedCell    *widget.TableCellID
	loadSeq         int64
	suppressTap     bool
}

func NewDashboard(c Controller) *Dashboard {
	d := &Dashboard{controller: c, statusLabel: widget.NewLabel("Загрузка настроек журнала...")}
	d.buildUI()
	return d
}

func (d *Dashboard) Container() fyne.CanvasObject { return d.container }

func (d *Dashboard) buildUI() {
	user := ""
	if c := d.controller.GetClient().UserInfo; c != nil {
		user = c.LastName + " " + c.FirstName
	}
	api := d.controller.GetClient()
	header := container.NewHBox(
		widget.NewLabelWithStyle("MUALLIM PRO", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabelWithStyle(AppVersion, fyne.TextAlignLeading, fyne.TextStyle{Italic: true}),
		widget.NewLabel("  "+user+"  ·  "+api.RoleDisplayName()+" — "+d.schoolName()),
		widget.NewButtonWithIcon("Тема", theme.ColorPaletteIcon(), d.controller.ToggleTheme),
		widget.NewButtonWithIcon("Выйти", theme.LogoutIcon(), d.controller.Logout),
	)

	d.refreshBtn = widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() { go d.loadData() })
	d.refreshBtn.Disable()
	d.deleteBtn = widget.NewButtonWithIcon("", theme.DeleteIcon(), d.deleteSelectedCell)
	d.deleteBtn.Importance = widget.DangerImportance
	d.deleteBtn.Disable()

	d.filters = newFilters(d.controller, true, d.onFilterChanged)
	// Each select updates only its own state; the shared callback just starts
	// the load. Re-applying the class here would reset the subject choice.
	d.filters.classSel.OnChanged = func(string) {
		d.filters.selectClass(d.filters.classSel.Selected)
		d.onFilterChanged()
	}
	d.filters.subjectSel.OnChanged = func(string) {
		d.filters.selectSubject(d.filters.subjectSel.Selected)
		d.onFilterChanged()
	}
	d.filters.quarterSel.OnChanged = func(string) {
		d.filters.selectQuarter(d.filters.quarterSel.Selected)
		d.onFilterChanged()
	}
	filterBox := container.NewHBox(widget.NewLabel("Фильтры:"), d.filters.container(), d.refreshBtn, d.deleteBtn)

	d.gradesContainer = container.NewStack(widget.NewLabel("Выберите класс, предмет и четверть"))
	d.journalPage = container.NewBorder(filterBox, nil, nil, nil, d.gradesContainer)

	topics := NewTopicsTab(d.controller)
	diary := NewDiariesTab(d.controller)
	final := NewFinalGradesTab(d.controller)
	school := NewSchoolTab(d.controller)
	d.tabs = []fyne.CanvasObject{d.journalPage, topics.Container(), diary.Container(), final.Container(), school.Container()}
	d.refreshers = []func(){func() {}, topics.Refresh, diary.Refresh, final.Refresh, school.Refresh}

	d.stack = container.NewStack()
	d.stack.Objects = []fyne.CanvasObject{d.journalPage}
	d.page = d.journalPage

	names := []string{"Журнал", "Темы и ДЗ", "Дневник", "Итоговые", "Школа"}
	d.tabButtons = make([]*widget.Button, 0, len(names))
	for i, name := range names {
		i := i
		btn := widget.NewButton(name, func() { d.switchTab(i) })
		d.tabButtons = append(d.tabButtons, btn)
	}
	bar := container.NewGridWithColumns(len(names), toObjects(d.tabButtons)...)
	barBg := container.NewPadded(bar)
	d.tabBar = container.NewVBox(barBg, d.statusLabel)
	d.highlightTab()

	d.container = container.NewBorder(header, d.tabBar, nil, nil, d.stack)
}

func (d *Dashboard) schoolName() string {
	for _, s := range d.controller.GetClient().Schools {
		if s.SchoolID == d.controller.GetClient().SchoolID {
			return s.SchoolName
		}
	}
	return ""
}

func toObjects(buttons []*widget.Button) []fyne.CanvasObject {
	objects := make([]fyne.CanvasObject, 0, len(buttons))
	for _, b := range buttons {
		objects = append(objects, b)
	}
	return objects
}

func (d *Dashboard) switchTab(idx int) {
	if idx < 0 || idx >= len(d.tabs) {
		return
	}
	if idx > 0 && d.refreshers[idx] != nil {
		go d.refreshers[idx]()
	}
	d.activeTab = idx
	d.page = d.tabs[idx]
	d.stack.Objects = []fyne.CanvasObject{d.page}
	d.stack.Refresh()
	d.highlightTab()
}

func (d *Dashboard) highlightTab() {
	for i, b := range d.tabButtons {
		if i == d.activeTab {
			b.Importance = widget.HighImportance
		} else {
			b.Importance = widget.MediumImportance
		}
		b.Refresh()
	}
}

// onFilterChanged starts the journal load once class+subject+quarter are set.
// Filter state itself is applied by the per-select handlers in buildUI.
func (d *Dashboard) onFilterChanged() {
	if d.filters.ready() {
		d.refreshBtn.Enable()
		go d.loadData()
	} else {
		d.refreshBtn.Disable()
	}
}

func (d *Dashboard) loadData() {
	gID, sID, _, qID := d.filters.ids()
	seq := atomic.AddInt64(&d.loadSeq, 1)
	fyne.Do(func() { d.statusLabel.SetText("Загрузка данных журнала...") })

	students, err1 := d.controller.GetClient().GetJournalStudents(gID, sID, qID)
	dates, err2 := d.controller.GetClient().GetJournalDates(gID, sID, qID)
	if err1 != nil || err2 != nil {
		fyne.Do(func() {
			if err1 != nil {
				d.statusLabel.SetText("Ошибка учеников: " + err1.Error())
			} else {
				d.statusLabel.SetText("Ошибка дат: " + err2.Error())
			}
		})
		return
	}
	fyne.Do(func() {
		if seq != atomic.LoadInt64(&d.loadSeq) {
			return
		}
		d.students, d.dates, d.selectedCell = students, dates, nil
		d.deleteBtn.Disable()
		if len(students) == 0 {
			d.statusLabel.SetText("Нет данных")
		} else {
			d.statusLabel.SetText(fmt.Sprintf("Загружено: %d учеников, %d дат · клик по ФИО — рандом · Enter — оценка · двойной клик — удалить", len(students), len(dates)))
		}
		d.rebuildTable()
	})
}

func (d *Dashboard) rebuildTable() {
	if len(d.students) == 0 || len(d.dates) == 0 {
		d.gradesContainer.Objects = []fyne.CanvasObject{
			widget.NewLabelWithStyle("Нет данных для отображения", fyne.TextAlignCenter, fyne.TextStyle{Italic: true}),
		}
		d.gradesContainer.Refresh()
		return
	}
	totalCols := 2 + len(d.dates) + 1
	d.gradesTable = widget.NewTable(
		func() (int, int) { return len(d.students) + 1, totalCols },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("")
			lbl.Alignment = fyne.TextAlignCenter
			lbl.Wrapping = fyne.TextWrapOff
			return container.NewMax(lbl)
		},
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			lbl := obj.(*fyne.Container).Objects[0].(*widget.Label)
			lbl.Alignment = fyne.TextAlignCenter
			student, date, mark := client.Student{}, client.Day{}, client.SubjectMark{}
			if id.Row > 0 && id.Row <= len(d.students) {
				student = d.students[id.Row-1]
			}
			if id.Col >= 2 && id.Col-2 < len(d.dates) {
				date = d.dates[id.Col-2]
				mark = markForDate(student.SubjectMarks, date.AssignmentDateID)
			}
			switch {
			case id.Row == 0 && id.Col == 0:
				lbl.SetText("№")
			case id.Row == 0 && id.Col == 1:
				lbl.SetText("ФИО ученика")
			case id.Row == 0 && id.Col == totalCols-1:
				lbl.SetText("Ср.")
			case id.Row == 0:
				lbl.SetText(formatWeekday(date))
			case id.Col == 0:
				lbl.SetText(strconv.Itoa(id.Row))
			case id.Col == 1:
				lbl.SetText(formatStudentName(student.LastName, student.FirstName, ""))
				lbl.Alignment = fyne.TextAlignLeading
			case id.Col == totalCols-1:
				lbl.SetText(averageText(student.AverageScore))
			default:
				lbl.SetText(valueOrDash(mark.ShortName))
			}
		},
	)
	d.gradesTable.SetColumnWidth(0, 40)
	d.gradesTable.SetColumnWidth(1, 180)
	for i := range d.dates {
		d.gradesTable.SetColumnWidth(2+i, 50)
	}
	d.gradesTable.SetColumnWidth(totalCols-1, 50)
	d.gradesTable.SetRowHeight(0, 2*theme.TextSize()+4*theme.Padding())

	var lastTap time.Time
	var lastCell widget.TableCellID
	d.gradesTable.OnSelected = func(id widget.TableCellID) {
		d.selectedCell = &id
		isGrade := id.Row > 0 && id.Col >= 2 && id.Col < totalCols-1
		if isGrade {
			d.deleteBtn.Enable()
		} else {
			d.deleteBtn.Disable()
		}
		d.focusKeyGrabber()
		if !d.suppressTap {
			if id.Row > 0 && id.Col == 1 && id.Row <= len(d.students) {
				lastTap, lastCell = time.Time{}, widget.TableCellID{}
				d.showRandomFill(id.Row - 1)
			}
			if isGrade {
				now := time.Now()
				if id == lastCell && now.Sub(lastTap) < 600*time.Millisecond {
					lastTap, lastCell = time.Time{}, widget.TableCellID{}
					d.deleteGradeAt(id.Row-1, id.Col-2)
				} else {
					lastTap, lastCell = now, id
				}
			}
		}
		d.gradesTable.Unselect(id)
	}

	scroll := container.NewScroll(d.gradesTable)
	scroll.Direction = container.ScrollBoth
	d.keyGrabber = newKeyInterceptor(scroll, d.onKey)
	d.gradesContainer.Objects = []fyne.CanvasObject{d.keyGrabber}
	d.gradesContainer.Refresh()
	d.installKeyboardHandler()
}

func valueOrDash(s string) string {
	if s == "" || s == "—" {
		return "—"
	}
	return s
}

func (d *Dashboard) onKey(ev *fyne.KeyEvent) {
	if d.gradesTable == nil || d.page != d.journalPage {
		return
	}
	switch ev.Name {
	case fyne.KeyUp:
		d.navigateCell(0, -1)
	case fyne.KeyDown:
		d.navigateCell(0, 1)
	case fyne.KeyLeft:
		d.navigateCell(-1, 0)
	case fyne.KeyRight:
		d.navigateCell(1, 0)
	case fyne.KeyDelete, fyne.KeyBackspace:
		d.deleteSelectedCell()
	case fyne.KeyReturn, fyne.KeyEnter:
		d.editSelectedCell()
	case fyne.KeyF11:
		if c, ok := d.controller.(interface{ ToggleFullscreen() }); ok {
			c.ToggleFullscreen()
		}
	}
}

func (d *Dashboard) focusKeyGrabber() {
	if d.keyGrabber == nil || d.controller.GetWindow().Canvas() == nil {
		return
	}
	d.controller.GetWindow().Canvas().Focus(d.keyGrabber)
}

func (d *Dashboard) installKeyboardHandler() {
	canvas := d.controller.GetWindow().Canvas()
	if canvas == nil {
		return
	}
	canvas.SetOnTypedKey(d.onKey)
}

func (d *Dashboard) navigateCell(dCol, dRow int) {
	if d.gradesTable == nil {
		return
	}
	rows, cols := len(d.students)+1, 2+len(d.dates)+1
	if d.selectedCell == nil {
		if rows < 2 || len(d.dates) == 0 {
			return
		}
		d.selectedCell = &widget.TableCellID{Row: 1, Col: 2}
	}
	id := *d.selectedCell
	id.Row += dRow
	id.Col += dCol
	if id.Row < 1 {
		id.Row = 1
	}
	if id.Row >= rows {
		id.Row = rows - 1
	}
	if id.Col < 2 {
		id.Col = 2
	}
	if id.Col >= cols-1 {
		id.Col = cols - 2
	}
	d.selectedCell = &id
	d.suppressTap = true
	defer func() { d.suppressTap = false }()
	d.gradesTable.Select(id)
	if id.Col < cols-1 {
		d.deleteBtn.Enable()
	}
}

func (d *Dashboard) editSelectedCell() {
	if d.selectedCell == nil || d.gradesTable == nil || d.page != d.journalPage {
		return
	}
	id := *d.selectedCell
	if id.Row <= 0 || id.Col < 2 || id.Col >= 2+len(d.dates) {
		return
	}
	d.showEditGradePopup(id.Row-1, id.Col-2)
}

func (d *Dashboard) showEditGradePopup(studentIdx, dateIdx int) {
	if studentIdx >= len(d.students) || dateIdx >= len(d.dates) {
		return
	}
	student, date := d.students[studentIdx], d.dates[dateIdx]
	mark := markForDate(student.SubjectMarks, date.AssignmentDateID)
	entry := widget.NewEntry()
	entry.SetPlaceHolder("2-10")
	if v := parseGrade(mark.ShortName); v > 0 {
		entry.SetText(strconv.Itoa(v))
	}
	dialog.ShowForm("Оценка", "Сохранить", "Отмена", []*widget.FormItem{
		widget.NewFormItem("", container.NewVBox(
			widget.NewLabelWithStyle(formatStudentName(student.LastName, student.FirstName, "")+" — "+date.WeekdayShortName+" ("+shortDate(date.AssignmentDate)+")",
				fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			widget.NewLabel("Оценка (2-10):"), entry,
		)),
	}, func(ok bool) {
		if !ok || entry.Text == "" {
			return
		}
		grade, err := strconv.Atoi(entry.Text)
		if err != nil || grade < 2 || grade > 10 {
			dialog.ShowError(fmt.Errorf("Оценка от 2 до 10"), d.controller.GetWindow())
			return
		}
		quarterID := d.quarterID()
		go func() {
			err := d.controller.GetClient().CreateMark(student.StudentID, date.AssignmentDateID, quarterID, grade)
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, d.controller.GetWindow())
					return
				}
				d.statusLabel.SetText(fmt.Sprintf("Оценка %d: %s %s — %s", grade, student.LastName, student.FirstName, shortDate(date.AssignmentDate)))
				d.updateMark(studentIdx, date.AssignmentDateID, grade)
				go d.recalcAverages()
				d.gradesTable.Refresh()
			})
		}()
	}, d.controller.GetWindow())
}

func (d *Dashboard) quarterID() int {
	if d.filters.quarter != nil {
		return d.filters.quarter.ID
	}
	return 0
}

func (d *Dashboard) deleteSelectedCell() {
	if d.selectedCell == nil || d.gradesTable == nil {
		return
	}
	id := *d.selectedCell
	if id.Row <= 0 || id.Col < 2 || id.Col >= 2+len(d.dates) {
		return
	}
	d.deleteGradeWithConfirm(id.Row-1, id.Col-2)
}

func (d *Dashboard) deleteGradeWithConfirm(studentIdx, dateIdx int) {
	student, date, mark := d.cell(studentIdx, dateIdx)
	if mark.AssignmentMarkID == "" {
		d.statusLabel.SetText("Ячейка пуста — нечего удалять")
		return
	}
	dialog.ShowConfirm("Удалить оценку",
		fmt.Sprintf("Удалить оценку %s для %s %s — %s?", mark.ShortName, student.LastName, student.FirstName, shortDate(date.AssignmentDate)),
		func(ok bool) {
			if ok {
				go d.deleteMark(studentIdx, dateIdx, mark.AssignmentMarkID)
			}
		}, d.controller.GetWindow())
}

// deleteGradeAt removes a mark on double click — no dialog. The cell is
// cleared locally right away so a repeated double click sends no second
// request; recalcAverages restores the grade if the server rejects it.
func (d *Dashboard) deleteGradeAt(studentIdx, dateIdx int) {
	student, date, mark := d.cell(studentIdx, dateIdx)
	if mark.AssignmentMarkID == "" {
		d.statusLabel.SetText("Ячейка пуста — нечего удалять. Поставить оценку: Enter")
		return
	}
	d.clearMark(studentIdx, date.AssignmentDateID)
	d.gradesTable.Refresh()
	go func() {
		err := d.controller.GetClient().DeleteMark(mark.AssignmentMarkID)
		fyne.Do(func() {
			if err != nil {
				dialog.ShowError(fmt.Errorf("Ошибка удаления: %v", err), d.controller.GetWindow())
			} else {
				d.statusLabel.SetText(fmt.Sprintf("Удалена оценка %s: %s %s — %s (вернуть: Enter)",
					mark.ShortName, student.LastName, student.FirstName, shortDate(date.AssignmentDate)))
			}
			go d.recalcAverages()
			d.gradesTable.Refresh()
		})
	}()
}

func (d *Dashboard) deleteMark(studentIdx, dateIdx int, markID string) {
	student, date, _ := d.cell(studentIdx, dateIdx)
	err := d.controller.GetClient().DeleteMark(markID)
	fyne.Do(func() {
		if err != nil {
			dialog.ShowError(err, d.controller.GetWindow())
			return
		}
		d.statusLabel.SetText(fmt.Sprintf("Оценка удалена: %s %s — %s", student.LastName, student.FirstName, shortDate(date.AssignmentDate)))
		d.clearMark(studentIdx, date.AssignmentDateID)
		go d.recalcAverages()
		d.gradesTable.Refresh()
	})
}

func (d *Dashboard) cell(studentIdx, dateIdx int) (client.Student, client.Day, client.SubjectMark) {
	if studentIdx >= len(d.students) || dateIdx >= len(d.dates) {
		return client.Student{}, client.Day{}, client.SubjectMark{}
	}
	student, date := d.students[studentIdx], d.dates[dateIdx]
	return student, date, markForDate(student.SubjectMarks, date.AssignmentDateID)
}

func (d *Dashboard) clearMark(studentIdx int, dateID string) {
	if studentIdx >= len(d.students) {
		return
	}
	for i := range d.students[studentIdx].SubjectMarks {
		if d.students[studentIdx].SubjectMarks[i].AssignmentDateID == dateID {
			m := &d.students[studentIdx].SubjectMarks[i]
			m.AssignmentMarkID, m.ShortName, m.IsNum = "", "", false
			return
		}
	}
}

func (d *Dashboard) updateMark(studentIdx int, dateID string, grade int) {
	if studentIdx >= len(d.students) {
		return
	}
	for i := range d.students[studentIdx].SubjectMarks {
		if d.students[studentIdx].SubjectMarks[i].AssignmentDateID == dateID {
			m := &d.students[studentIdx].SubjectMarks[i]
			m.ShortName, m.IsNum = strconv.Itoa(grade), true
			return
		}
	}
	d.students[studentIdx].SubjectMarks = append(d.students[studentIdx].SubjectMarks, client.SubjectMark{
		AssignmentDateID: dateID, ShortName: strconv.Itoa(grade), IsNum: true,
	})
}

func (d *Dashboard) recalcAverages() {
	var gID, sID, qID int
	ok := false
	fyne.DoAndWait(func() {
		if d.filters.group == nil || d.filters.subject == nil || d.filters.quarter == nil {
			return
		}
		gID, sID, qID, ok = d.filters.group.ID, d.filters.subject.SubjectID, d.filters.quarter.ID, true
	})
	if !ok {
		return
	}
	seq := atomic.LoadInt64(&d.loadSeq)
	students, err := d.controller.GetClient().GetJournalStudents(gID, sID, qID)
	if err != nil {
		return
	}
	fyne.Do(func() {
		if seq != atomic.LoadInt64(&d.loadSeq) || d.gradesTable == nil {
			return
		}
		byID := make(map[int]client.Student, len(students))
		for _, s := range students {
			byID[s.StudentID] = s
		}
		for i := range d.students {
			if fresh, found := byID[d.students[i].StudentID]; found {
				d.students[i].AverageScore, d.students[i].SubjectMarks = fresh.AverageScore, fresh.SubjectMarks
			}
		}
		d.gradesTable.Refresh()
	})
}

// ---------- Random fill for one student (single click on the name) ----------

func (d *Dashboard) showRandomFill(studentIdx int) {
	if studentIdx >= len(d.students) {
		return
	}
	student := d.students[studentIdx]
	minEntry, maxEntry := widget.NewEntry(), widget.NewEntry()
	minEntry.SetText("7")
	maxEntry.SetText("10")
	combo := widget.NewSelect(comboNames(), func(name string) {
		for _, c := range GradeCombos {
			if c.Name == name {
				minEntry.SetText(strconv.Itoa(c.MinVal))
				maxEntry.SetText(strconv.Itoa(c.Max))
			}
		}
	})
	combo.PlaceHolder = "Быстрый выбор..."
	empty := 0
	for _, date := range d.dates {
		if markForDate(student.SubjectMarks, date.AssignmentDateID).ShortName == "" {
			empty++
		}
	}
	quarterName := ""
	if d.filters.quarter != nil {
		quarterName = d.filters.quarter.Name
	}
	content := container.NewVBox(
		widget.NewLabelWithStyle(formatStudentName(student.LastName, student.FirstName, "")+" — "+quarterName,
			fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel(fmt.Sprintf("Пустых дат: %d из %d", empty, len(d.dates))),
		widget.NewSeparator(), widget.NewLabel("Быстрый диапазон:"), combo,
		container.NewGridWithColumns(2, widget.NewLabel("Мин. оценка:"), minEntry, widget.NewLabel("Макс. оценка:"), maxEntry),
		widget.NewLabelWithStyle(fmt.Sprintf("Будут выставлены случайные оценки (%d шт) на все пустые даты", empty),
			fyne.TextAlignCenter, fyne.TextStyle{Italic: true}),
	)
	dialog.ShowForm("Рандомные оценки — все даты", "Заполнить", "Отмена", []*widget.FormItem{
		widget.NewFormItem("", content),
	}, func(ok bool) {
		if !ok {
			return
		}
		minVal, e1 := strconv.Atoi(minEntry.Text)
		maxVal, e2 := strconv.Atoi(maxEntry.Text)
		if e1 != nil || e2 != nil {
			dialog.ShowError(fmt.Errorf("Введите корректные числа"), d.controller.GetWindow())
			return
		}
		if minVal > maxVal {
			minVal, maxVal = maxVal, minVal
		}
		if minVal < 2 || maxVal > 10 {
			dialog.ShowError(fmt.Errorf("Оценки должны быть от 2 до 10"), d.controller.GetWindow())
			return
		}
		dates := append([]client.Day(nil), d.dates...)
		go d.executeRandomFill(studentIdx, student, dates, d.quarterID(), minVal, maxVal)
	}, d.controller.GetWindow())
}

func (d *Dashboard) executeRandomFill(studentIdx int, student client.Student, dates []client.Day, quarterID, minVal, maxVal int) {
	api := d.controller.GetClient()
	seq := atomic.LoadInt64(&d.loadSeq)
	okCount, skip, failed := 0, 0, 0
	var firstErr error
	for _, date := range dates {
		if markForDate(student.SubjectMarks, date.AssignmentDateID).ShortName != "" {
			skip++
			continue
		}
		grade := randomGrade(minVal, maxVal)
		fyne.Do(func() {
			d.statusLabel.SetText(fmt.Sprintf("Ставлю %d: %s %s — %s (%d/%d)",
				grade, student.LastName, student.FirstName, shortDate(date.AssignmentDate), okCount+failed+1, len(dates)-skip))
		})
		err := api.CreateMark(student.StudentID, date.AssignmentDateID, quarterID, grade)
		if err != nil {
			failed++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		okCount++
		dateID := date.AssignmentDateID
		fyne.Do(func() {
			if seq == atomic.LoadInt64(&d.loadSeq) {
				d.updateMark(studentIdx, dateID, grade)
			}
		})
	}
	fyne.Do(func() {
		msg := fmt.Sprintf("Готово: %d оценок для %s %s (пропущено: %d, ошибок: %d)",
			okCount, student.LastName, student.FirstName, skip, failed)
		if firstErr != nil {
			msg += " | первая ошибка: " + firstErr.Error()
		}
		d.statusLabel.SetText(msg)
		go d.recalcAverages()
		if d.gradesTable != nil {
			d.gradesTable.Refresh()
		}
	})
}
