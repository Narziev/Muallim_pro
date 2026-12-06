package ui

import (
	"fmt"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/4codegit/MUALLIM_PRO/client"
)

// SchoolTab is a read-only, school-wide journal view. For a director or
// head-teacher the API returns every class of the school; for other roles only
// their own classes are visible. Nothing here writes to the server.
type SchoolTab struct {
	controller Controller
	container  *fyne.Container
	filters    *filters
	status     *widget.Label
	tableBox   *fyne.Container

	students []client.Student
	dates    []client.Day

	seq       uint64 // invalidates answers from outdated filter selections
	syncing   bool   // guards select callbacks fired while filters re-sync
	lastClass string // class already applied to the subject/quarter selects
}

func NewSchoolTab(c Controller) *SchoolTab {
	t := &SchoolTab{controller: c}
	t.buildUI()
	return t
}

func (t *SchoolTab) Container() fyne.CanvasObject { return t.container }

func (t *SchoolTab) Refresh() {
	atomic.AddUint64(&t.seq, 1)
	fyne.Do(func() {
		t.status.SetText("Загрузка классов...")
		t.lastClass = "" // re-apply the freshly loaded class options
	})
	go t.filters.load(t.controller, t.onFiltersChanged)
}

func (t *SchoolTab) buildUI() {
	t.filters = newFilters(t.controller, true, t.onFiltersChanged)
	t.status = widget.NewLabel("Загрузка классов...")
	t.tableBox = container.NewStack(widget.NewLabelWithStyle(
		"Выберите класс, предмет и четверть", fyne.TextAlignCenter, fyne.TextStyle{Italic: true}))

	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() { t.Refresh() })
	filterRow := container.NewBorder(nil, nil, nil, refresh, t.filters.container())
	top := container.NewVBox(t.roleBanner(), filterRow, widget.NewSeparator())
	t.container = container.NewBorder(top, t.status, nil, nil, t.tableBox)
}

func (t *SchoolTab) roleBanner() fyne.CanvasObject {
	api := t.controller.GetClient()
	role := api.RoleDisplayName()
	msg := fmt.Sprintf("Роль: %s. Здесь видны только ваши классы. "+
		"Полный просмотр школы доступен под аккаунтом директора или завуча.", role)
	if api.IsSchoolViewer() {
		msg = fmt.Sprintf("Роль: %s. Доступен просмотр журналов всех классов школы (только чтение).", role)
	}
	lbl := widget.NewLabel(msg)
	lbl.Wrapping = fyne.TextWrapWord
	return lbl
}

// onFiltersChanged is called by the shared filter selects on the UI thread.
// It must stay synchronous: selectClass internally clears the other selects,
// which fires this callback again; the syncing flag stops that recursion.
func (t *SchoolTab) onFiltersChanged() { t.syncFilters() }

func (t *SchoolTab) syncFilters() {
	if t.syncing || t.filters.options == nil {
		return
	}
	t.syncing = true
	defer func() { t.syncing = false }()

	f := t.filters
	if f.classSel.Selected != t.lastClass {
		t.lastClass = f.classSel.Selected
		f.selectClass(f.classSel.Selected) // also pre-selects the current quarter
	}
	f.selectSubject(f.subjectSel.Selected)
	f.selectQuarter(f.quarterSel.Selected)
	if !f.ready() {
		t.status.SetText("Выберите класс, предмет и четверть")
		return
	}
	groupID, subjectID, _, quarterID := f.ids()
	gen := atomic.AddUint64(&t.seq, 1)
	t.status.SetText("Загрузка журнала...")
	go t.loadJournal(gen, groupID, subjectID, quarterID)
}

func (t *SchoolTab) loadJournal(gen uint64, groupID, subjectID, quarterID int) {
	api := t.controller.GetClient()
	students, errS := api.GetJournalStudents(groupID, subjectID, quarterID)
	dates, errD := api.GetJournalDates(groupID, subjectID, quarterID)
	err := errS
	if err == nil {
		err = errD
	}
	if err != nil {
		fyne.Do(func() {
			if gen != atomic.LoadUint64(&t.seq) {
				return
			}
			t.students, t.dates = nil, nil
			t.status.SetText("Нет доступа или ошибка: " + err.Error())
			t.tableBox.Objects = []fyne.CanvasObject{widget.NewLabelWithStyle(
				"Не удалось загрузить журнал.\nВозможно, у этой роли нет доступа к данному классу.",
				fyne.TextAlignCenter, fyne.TextStyle{Italic: true})}
			t.tableBox.Refresh()
		})
		return
	}
	fyne.Do(func() {
		if gen != atomic.LoadUint64(&t.seq) {
			return
		}
		t.students, t.dates = students, dates
		t.renderTable()
	})
}

// renderTable draws the same read-only grid as the teacher journal:
// № | ФИО | date columns | Ср.
func (t *SchoolTab) renderTable() {
	t.status.SetText(fmt.Sprintf("Учеников: %d, дат: %d (только просмотр)", len(t.students), len(t.dates)))
	if len(t.students) == 0 {
		t.tableBox.Objects = []fyne.CanvasObject{widget.NewLabelWithStyle(
			"Нет данных для показа", fyne.TextAlignCenter, fyne.TextStyle{Italic: true})}
		t.tableBox.Refresh()
		return
	}

	dateCount := len(t.dates)
	cols := 3 + dateCount // №, ФИО, dates..., Ср.
	dates := t.dates
	students := t.students
	table := widget.NewTable(
		func() (int, int) { return len(students) + 1, cols },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("")
			lbl.Alignment = fyne.TextAlignCenter
			lbl.Wrapping = fyne.TextWrapOff
			return container.NewStack(lbl)
		},
		func(id widget.TableCellID, cell fyne.CanvasObject) {
			lbl := cell.(*fyne.Container).Objects[0].(*widget.Label)
			lbl.SetText("")
			lbl.Alignment = fyne.TextAlignCenter
			lbl.TextStyle = fyne.TextStyle{}

			if id.Row == 0 {
				lbl.TextStyle = fyne.TextStyle{Bold: true}
				switch id.Col {
				case 0:
					lbl.SetText("№")
				case 1:
					lbl.SetText("ФИО")
					lbl.Alignment = fyne.TextAlignLeading
				case cols - 1:
					lbl.SetText("Ср.")
				default:
					if idx := id.Col - 2; idx >= 0 && idx < len(dates) {
						lbl.SetText(formatWeekday(dates[idx])) // weekday + shortDate
					}
				}
				return
			}

			studentIdx := id.Row - 1
			if studentIdx >= len(students) {
				return
			}
			s := students[studentIdx]
			switch id.Col {
			case 0:
				lbl.SetText(fmt.Sprintf("%d", studentIdx+1))
			case 1:
				lbl.SetText(formatStudentName(s.LastName, s.FirstName, s.MiddleName))
				lbl.Alignment = fyne.TextAlignLeading
			case cols - 1:
				lbl.SetText(averageText(s.AverageScore))
			default:
				if idx := id.Col - 2; idx >= 0 && idx < len(dates) {
					mark := markForDate(s.SubjectMarks, dates[idx].AssignmentDateID)
					lbl.SetText(averageText(mark.ShortName))
				}
			}
		},
	)
	table.SetColumnWidth(0, 40)
	table.SetColumnWidth(1, 180)
	for i := 0; i < dateCount; i++ {
		table.SetColumnWidth(2+i, 50)
	}
	table.SetColumnWidth(cols-1, 50)
	table.SetRowHeight(0, 2*theme.TextSize()+4*theme.Padding())

	t.tableBox.Objects = []fyne.CanvasObject{table}
	t.tableBox.Refresh()
}
