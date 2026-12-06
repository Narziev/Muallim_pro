package ui

import (
	"fmt"
	"image/color"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/4codegit/MUALLIM_PRO/client"
)

// diaryCombo describes one diligence button on the Дневник tab.
type diaryCombo struct {
	label       string
	behaviors   []string
	description string
}

var diaryCombos = []diaryCombo{
	{"Отлично", []string{"Отличный"}, "Ставит «Отличный» на все недели до сегодняшнего дня"},
	{"Отлично && Хорошо", []string{"Отличный", "Хорошо"}, "Случайный выбор: «Отличный» или «Хорошо» на каждую дату"},
	{"Хорошо && Удовлетворительный", []string{"Хорошо", "Удовлетворительный"}, "Случайный выбор: «Хорошо» или «Удовлетворительный» на каждую дату"},
	{"Неудовлетворительный", []string{"Неудовлетворительно"}, "Ставит «Неудовлетворительно» на все недели до сегодняшнего дня"},
}

// DiariesTab is the "Дневник" tab: pick a student, then fill the diary up to
// today with one of the diligence presets. All shared state is changed only
// inside fyne.Do because widget callbacks also run on the UI thread.
type DiariesTab struct {
	controller  Controller
	container   *fyne.Container
	content     *fyne.Container
	heading     *widget.Label
	status      *widget.Label
	placeholder *widget.Label
	buttons     []*widget.Button

	groups    []client.MyClassGroup
	students  []client.MyClassStudent
	behaviors []client.DiaryBehaviorOption
	group     *client.MyClassGroup
	selected  int // -1 = none

	list  *widget.List
	cells map[*fyne.Container]*diaryStudentCell

	busy int32
}

// diaryStudentCell keeps typed references to the children of one list row.
type diaryStudentCell struct {
	num, name, group *widget.Label
	marker           *canvas.Text
}

// diaryStats counts successful and failed requests of one fill job.
type diaryStats struct {
	ok, failed int
	firstErr   string
}

func (s *diaryStats) add(err error) {
	if err != nil {
		s.failed++
		if s.firstErr == "" {
			s.firstErr = err.Error()
		}
	} else {
		s.ok++
	}
}

func NewDiariesTab(c Controller) *DiariesTab {
	t := &DiariesTab{
		controller:  c,
		selected:    -1,
		cells:       make(map[*fyne.Container]*diaryStudentCell),
		heading:     widget.NewLabelWithStyle("Дневник", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		status:      widget.NewLabel("Загрузка..."),
		placeholder: widget.NewLabelWithStyle("Выберите ученика и нажмите кнопку прилежания", fyne.TextAlignCenter, fyne.TextStyle{Italic: true}),
	}
	t.placeholder.Wrapping = fyne.TextWrapWord
	t.buildUI()
	go t.load()
	return t
}

func (t *DiariesTab) Container() fyne.CanvasObject { return t.container }

func (t *DiariesTab) Refresh() { go t.load() }

func (t *DiariesTab) buildUI() {
	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() { t.Refresh() })
	actions := container.NewHBox()
	for i, combo := range diaryCombos {
		idx := i
		btn := widget.NewButton(combo.label, func() { t.onDiligence(idx) })
		if i == 0 {
			btn.Importance = widget.HighImportance
		}
		btn.Disable()
		t.buttons = append(t.buttons, btn)
		actions.Add(btn)
	}
	top := container.NewVBox(
		container.NewHBox(t.heading, refresh),
		actions,
		widget.NewSeparator(),
	)
	t.content = container.NewStack(t.placeholder)
	t.container = container.NewBorder(top, t.status, nil, nil, t.content)
}

func (t *DiariesTab) setButtons(enabled bool) {
	for _, btn := range t.buttons {
		if enabled {
			btn.Enable()
		} else {
			btn.Disable()
		}
	}
}

// ---------- Loading ----------

func (t *DiariesTab) load() {
	fyne.Do(func() {
		t.status.SetText("Загрузка данных дневника...")
		t.setButtons(false)
	})

	api := t.controller.GetClient()
	groups, err := api.GetMyClassGroups()
	if err != nil {
		fyne.Do(func() { t.status.SetText(fmt.Sprintf("Ошибка загрузки классов: %v", err)) })
		return
	}
	if len(groups) == 0 {
		fyne.Do(func() { t.status.SetText("Нет доступных классов") })
		return
	}
	group := groups[0] // the first class is selected automatically
	students, err := api.GetMyClassStudents(group.ID)
	if err != nil {
		fyne.Do(func() { t.status.SetText(fmt.Sprintf("Ошибка загрузки учеников: %v", err)) })
		return
	}
	behaviors, behaviorErr := api.GetDiaryBehaviorOptions()

	fyne.Do(func() {
		t.groups = groups
		t.group = &group
		t.students = students
		t.behaviors = behaviors
		if behaviorErr != nil {
			t.behaviors = nil // the legacy journal fallback will be used
		}
		t.selected = -1
		t.setButtons(false)
		t.heading.SetText("Дневник — " + group.Name)

		if len(students) == 0 {
			t.placeholder.SetText("Нет учеников")
			t.content.Objects = []fyne.CanvasObject{t.placeholder}
			t.content.Refresh()
			t.status.SetText(fmt.Sprintf("Класс «%s» — нет учеников", group.Name))
			return
		}

		t.buildStudentList()
		t.content.Objects = []fyne.CanvasObject{t.list}
		t.content.Refresh()
		msg := fmt.Sprintf("Класс «%s» — %d учеников. Выберите ученика.", group.Name, len(students))
		if behaviorErr != nil {
			msg += fmt.Sprintf("\nВарианты поведения недоступны: %v", behaviorErr)
		}
		t.status.SetText(msg)
	})
}

// ---------- Student list ----------

func (t *DiariesTab) buildStudentList() {
	t.list = widget.NewList(
		func() int { return len(t.students) },
		func() fyne.CanvasObject {
			num := widget.NewLabel("")
			num.TextStyle = fyne.TextStyle{Bold: true}
			name := widget.NewLabel("")
			name.TextStyle = fyne.TextStyle{Bold: true}
			grp := widget.NewLabel("")
			grp.TextStyle = fyne.TextStyle{Italic: true}
			marker := canvas.NewText("", color.NRGBA{R: 56, G: 189, B: 248, A: 255})
			marker.TextSize = 14
			marker.TextStyle = fyne.TextStyle{Bold: true}

			// Fyne reuses list cells, so keep typed child references in a
			// registry keyed by the cell container instead of relying on
			// container.Objects indexes (border layouts can reorder them).
			cell := &diaryStudentCell{num: num, name: name, group: grp, marker: marker}
			box := container.NewBorder(nil, nil, container.NewHBox(num, name), marker, grp)
			t.cells[box] = cell
			return box
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			box, ok := obj.(*fyne.Container)
			if !ok {
				return
			}
			cell := t.cells[box]
			if cell == nil || int(id) >= len(t.students) {
				return
			}
			s := t.students[id]
			cell.num.SetText(fmt.Sprintf("%d.", id+1))
			cell.name.SetText(formatStudentName(s.LastName, s.FirstName, ""))
			cell.group.SetText(s.GroupName)
			if int(id) == t.selected {
				cell.marker.Text = "▶"
			} else {
				cell.marker.Text = ""
			}
			cell.marker.Refresh()
		},
	)
	t.list.OnSelected = func(id widget.ListItemID) {
		t.list.Unselect(id)
		if int(id) >= len(t.students) {
			return
		}
		t.selected = int(id)
		t.setButtons(true)
		t.list.Refresh()
		t.status.SetText(fmt.Sprintf("Выбран: %s — нажмите кнопку прилежания",
			formatStudentName(t.students[id].LastName, t.students[id].FirstName, "")))
	}
}

// ---------- Buttons and confirmation ----------

func (t *DiariesTab) findBehaviorID(title string) int {
	want := strings.TrimSpace(title)
	for _, opt := range t.behaviors {
		if strings.EqualFold(strings.TrimSpace(opt.Title), want) {
			return opt.ID
		}
	}
	return 0
}

func (t *DiariesTab) onDiligence(idx int) {
	if t.selected < 0 || t.selected >= len(t.students) || t.group == nil {
		dialog.ShowInformation("Внимание", "Сначала выберите ученика из списка", t.controller.GetWindow())
		return
	}
	combo := diaryCombos[idx]
	student := t.students[t.selected]
	name := formatStudentName(student.LastName, student.FirstName, "")
	msg := fmt.Sprintf("Ученик: %s\nДействие: %s\nОписание: %s\n\n"+
		"Будут подписаны все недели до текущей даты.\nПродолжить?",
		name, combo.label, combo.description)

	dialog.ShowConfirm("Заполнить дневник", msg, func(ok bool) {
		if !ok {
			return
		}
		if !atomic.CompareAndSwapInt32(&t.busy, 0, 1) {
			dialog.ShowInformation("Внимание", "Дождитесь окончания текущего заполнения", t.controller.GetWindow())
			return
		}
		// Snapshot everything needed by the background job on the UI thread.
		groupID := t.group.ID
		ids := make([]int, 0, len(combo.behaviors))
		for _, title := range combo.behaviors {
			ids = append(ids, t.findBehaviorID(title))
		}
		go func() {
			defer atomic.StoreInt32(&t.busy, 0)
			t.fill(student, groupID, combo, ids)
		}()
	}, t.controller.GetWindow())
}

// ---------- Background job ----------

func (t *DiariesTab) fill(student client.MyClassStudent, groupID int, combo diaryCombo, ids []int) {
	valid := make([]int, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		t.fillLegacy(student, groupID, combo)
		return
	}

	api := t.controller.GetClient()
	today := time.Now()
	studentID := student.StudentID
	schoolStudentID := student.DiarySchoolStudentID()
	var st diaryStats

	if len(valid) == 1 {
		t.signWeeks(api, studentID, schoolStudentID, groupID, valid[0], today, &st)
	} else {
		t.signDays(api, studentID, schoolStudentID, groupID, valid, today, &st)
	}

	name := formatStudentName(student.LastName, student.FirstName, "")
	fyne.Do(func() {
		msg := fmt.Sprintf("Готово: %d подписей для %s (ошибок: %d) "+
			"[studentID=%d schoolStudentID=%d myclassID=%d groupID=%d]",
			st.ok, name, st.failed, student.StudentID, student.SchoolStudentID, student.ID, groupID)
		if st.failed > 0 && st.firstErr != "" {
			shortErr := st.firstErr
			if len(shortErr) > 200 {
				shortErr = shortErr[:200] + "..."
			}
			msg += "\nПервая ошибка: " + shortErr
		}
		t.status.SetText(msg)
	})
}

// signWeeks signs one whole Monday–Saturday week per request, starting at
// September 1 of the current school year and clipping the last week to today.
func (t *DiariesTab) signWeeks(api *client.MuallimClient, studentID, schoolStudentID, groupID, behaviorID int, today time.Time, st *diaryStats) {
	weekStart := diaryYearStart(today)
	if weekStart.Weekday() == time.Sunday {
		weekStart = weekStart.AddDate(0, 0, 1)
	}
	for !weekStart.After(today) {
		daysToSaturday := (int(time.Saturday) - int(weekStart.Weekday()) + 7) % 7
		weekEnd := weekStart.AddDate(0, 0, daysToSaturday)
		clipped := weekEnd.After(today)
		if clipped {
			weekEnd = today
		}

		n, ws, we := st.ok+1, weekStart, weekEnd
		fyne.Do(func() {
			t.status.SetText(fmt.Sprintf("Подписываю неделю %s ... %s (%d)",
				ws.Format("02.01"), we.Format("02.01"), n))
		})
		err := api.SignDiary(studentID, schoolStudentID, groupID, behaviorID,
			weekStart.Format("2006-01-02"), weekEnd.Format("2006-01-02"))
		st.add(err)

		if clipped {
			break
		}
		weekStart = weekEnd.AddDate(0, 0, 2) // next Monday
	}
}

// signDays signs day by day, skipping Sundays and choosing a random behavior
// from the pool for every date.
func (t *DiariesTab) signDays(api *client.MuallimClient, studentID, schoolStudentID, groupID int, behaviorIDs []int, today time.Time, st *diaryStats) {
	for day := diaryYearStart(today); !day.After(today); day = day.AddDate(0, 0, 1) {
		if day.Weekday() == time.Sunday {
			continue
		}
		chosen := behaviorIDs[randomGrade(0, len(behaviorIDs)-1)]
		n, current := st.ok+1, day
		fyne.Do(func() {
			t.status.SetText(fmt.Sprintf("Подписываю %s (%d)", current.Format("02.01"), n))
		})
		date := day.Format("2006-01-02")
		st.add(api.SignDiary(studentID, schoolStudentID, groupID, chosen, date, date))
	}
}

func diaryYearStart(today time.Time) time.Time {
	year := today.Year()
	if today.Month() < time.September {
		year--
	}
	return time.Date(year, time.September, 1, 0, 0, 0, 0, today.Location())
}

// ---------- Legacy fallback via /journal/comment ----------

func (t *DiariesTab) fillLegacy(student client.MyClassStudent, myClassGroupID int, combo diaryCombo) {
	name := formatStudentName(student.LastName, student.FirstName, "")
	api := t.controller.GetClient()

	opts, err := api.GetJournalOptions()
	if err != nil {
		fyne.Do(func() { t.status.SetText(fmt.Sprintf("Ошибка (legacy): %v", err)) })
		return
	}
	if len(opts.Groups) == 0 {
		fyne.Do(func() { t.status.SetText("Нет классов для заполнения") })
		return
	}
	group := opts.Groups[0]
	for _, g := range opts.Groups {
		if g.ID == myClassGroupID {
			group = g
			break
		}
	}
	if len(group.Subjects) == 0 || len(group.Quarters) == 0 {
		fyne.Do(func() { t.status.SetText("Нет предметов или четвертей") })
		return
	}
	subject := group.Subjects[0]
	quarter := group.Quarters[0]
	for _, q := range group.Quarters {
		if q.CurrentQuarter {
			quarter = q
			break
		}
	}

	students, errS := api.GetJournalStudents(group.ID, subject.SubjectID, quarter.ID)
	dates, errD := api.GetJournalDates(group.ID, subject.SubjectID, quarter.ID)
	if errS != nil || errD != nil {
		err := errS
		if err == nil {
			err = errD
		}
		fyne.Do(func() { t.status.SetText(fmt.Sprintf("Ошибка загрузки журнала: %v", err)) })
		return
	}

	// Never write a comment into another child's diary: the signature FK uses
	// the journal-side student id, which may differ from the MyClass row id.
	wantID := student.DiarySignStudentID()
	var journalStudent *client.Student
	for i := range students {
		if students[i].StudentID == wantID {
			journalStudent = &students[i]
			break
		}
	}
	if journalStudent == nil {
		fyne.Do(func() {
			t.status.SetText(fmt.Sprintf("Ученик %s не найден в журнале (id=%d) — заполнение отменено", name, wantID))
		})
		return
	}

	today := time.Now().Format("2006-01-02")
	var st diaryStats
	for _, day := range dates {
		if day.AssignmentDate > today {
			continue
		}
		if mark := markForDate(journalStudent.SubjectMarks, day.AssignmentDateID); mark.ShortName != "" && mark.ShortName != "—" {
			continue
		}
		behavior := combo.behaviors[randomGrade(0, len(combo.behaviors)-1)]
		n, date := st.ok+1, day
		fyne.Do(func() {
			t.status.SetText(fmt.Sprintf("Ставлю «%s»: %s — %s (%d)",
				behavior, name, shortDate(date.AssignmentDate), n))
		})
		st.add(api.CreateDiaryComment(journalStudent.StudentID, day.AssignmentDateID, quarter.ID, diaryComment(behavior)))
	}
	fyne.Do(func() {
		t.status.SetText(fmt.Sprintf("Готово (legacy): %d записей для %s (ошибок: %d)", st.ok, name, st.failed))
	})
}

func diaryComment(behavior string) string {
	switch behavior {
	case "Отличный":
		return "Отличная работа"
	case "Хорошо":
		return "Хорошая работа"
	case "Удовлетворительный":
		return "Удовлетворительно"
	default:
		return "Неудовлетворительно"
	}
}
