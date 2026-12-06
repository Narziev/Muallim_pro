package ui

import (
	"fmt"
	"math"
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

const (
	finalFirstMarkCol = 3
	finalMarkColCount = 7
	finalDoubleClick  = 600 * time.Millisecond
)

const (
	markQuarter = iota
	markSemester
	markYear
)

var finalHeaders = []string{
	"№", "ФИО", "Ср.",
	"Четверть\n1", "Четверть\n2", "Полугодие\n1",
	"Четверть\n3", "Четверть\n4", "Полугодие\n2", "Годовая",
}

var finalMarkNames = []string{
	"Четверть 1", "Четверть 2", "Полугодие 1",
	"Четверть 3", "Четверть 4", "Полугодие 2", "Годовая",
}

// finalProps holds the server-side property IDs required when creating marks.
type finalProps struct {
	quarter  [4]int
	semester [2]int
	year     int
	current  int      // index of the current quarter
	days     []string // assignment date IDs of the current quarter
}

type finalCtx struct {
	groupID, subjectID, curriculumID int
	students                         []client.FinalGradeStudent
	quarters                         []client.Quarter
	prop                             finalProps
}

type finalJob struct {
	row, col  int
	value     int
	studentID int
}

type finalProgress struct {
	ok, fail, skip atomic.Int64
}

func (p *finalProgress) counts() (int, int, int) {
	return int(p.ok.Load()), int(p.fail.Load()), int(p.skip.Load())
}

// FinalGradesTab is the "Итоговые" tab.
type FinalGradesTab struct {
	c    Controller
	f    *filters
	view fyne.CanvasObject

	table                *widget.Table
	bRandom, bRec, bSign *widget.Button
	status               *widget.Label

	students []client.FinalGradeStudent
	quarters []client.Quarter
	prop     finalProps

	loadSeq atomic.Int64
	loading atomic.Bool
	busy    atomic.Bool

	lastCell widget.TableCellID
	lastTap  time.Time
}

// NewFinalGradesTab creates the final grades tab.
func NewFinalGradesTab(c Controller) *FinalGradesTab {
	t := &FinalGradesTab{c: c}
	t.f = newFilters(c, false, func() {
		if t.f != nil && t.f.ready() {
			go t.loadData()
		}
	})
	// The shared callback only starts loading; the actual filter state must be
	// updated here, otherwise group/subject stay nil and nothing ever loads.
	t.f.classSel.OnChanged = func(name string) {
		t.f.selectClass(name)
		t.f.subjectSel.OnChanged(t.f.subjectSel.Selected)
	}
	t.f.subjectSel.OnChanged = func(name string) {
		t.f.selectSubject(name)
		if t.f.ready() {
			go t.loadData()
		}
	}

	t.status = widget.NewLabel("Выберите класс и предмет")
	t.table = widget.NewTable(
		func() (int, int) { return len(t.students), len(finalHeaders) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Alignment = fyne.TextAlignCenter
			return l
		},
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			t.updateCell(id, obj.(*widget.Label))
		},
	)
	t.table.ShowHeaderRow = true
	t.table.CreateHeader = func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.Alignment = fyne.TextAlignCenter
		l.TextStyle.Bold = true
		l.Wrapping = fyne.TextWrapWord
		return l
	}
	t.table.UpdateHeader = func(id widget.TableCellID, obj fyne.CanvasObject) {
		l := obj.(*widget.Label)
		if id.Row == -1 && id.Col >= 0 && id.Col < len(finalHeaders) {
			l.SetText(finalHeaders[id.Col])
		}
	}
	for i, w := range []float32{40, 180, 50, 50, 50, 50, 50, 50, 50, 50} {
		t.table.SetColumnWidth(i, w)
	}
	t.table.SetRowHeight(-1, 48) // two-line header
	t.table.OnSelected = func(id widget.TableCellID) {
		t.table.Unselect(id) // unselect after every OnSelected
		now := time.Now()
		if id == t.lastCell && now.Sub(t.lastTap) <= finalDoubleClick {
			t.lastCell = widget.TableCellID{}
			t.lastTap = time.Time{}
			fyne.Do(func() { t.openMarkEditor(id.Row, id.Col) })
			return
		}
		t.lastCell, t.lastTap = id, now
	}

	t.bRandom = widget.NewButton("Рандом", t.onRandom)
	t.bRandom.Importance = widget.WarningImportance
	t.bRec = widget.NewButton("Принять рекомендации", t.onRecommend)
	t.bRec.Importance = widget.HighImportance
	t.bSign = widget.NewButton("Подписать итоговые", t.onSign)
	t.bSign.Importance = widget.MediumImportance
	t.setButtons(false)

	top := container.NewHBox(t.f.container(), t.bRandom, t.bRec, t.bSign)
	t.view = container.NewBorder(top, t.status, nil, nil, t.table)
	return t
}

// Container returns the tab's root object.
func (t *FinalGradesTab) Container() fyne.CanvasObject { return t.view }

// Refresh reloads the final grades from the server.
func (t *FinalGradesTab) Refresh() { go t.loadData() }

func (t *FinalGradesTab) setButtons(enabled bool) {
	for _, b := range []*widget.Button{t.bRandom, t.bRec, t.bSign} {
		if enabled {
			b.Enable()
		} else {
			b.Disable()
		}
	}
}

// ---------- Helpers ----------

func finalColumnSpec(col int) (kind, idx int, ok bool) {
	switch col {
	case 3:
		return markQuarter, 0, true
	case 4:
		return markQuarter, 1, true
	case 5:
		return markSemester, 0, true
	case 6:
		return markQuarter, 2, true
	case 7:
		return markQuarter, 3, true
	case 8:
		return markSemester, 1, true
	case 9:
		return markYear, 0, true
	}
	return 0, 0, false
}

func finalMarkAt(s *client.FinalGradeStudent, col int) (value, id string) {
	switch col {
	case 3:
		return s.QuarterMarks[0].ShortName, s.QuarterMarks[0].QuarterMarkID
	case 4:
		return s.QuarterMarks[1].ShortName, s.QuarterMarks[1].QuarterMarkID
	case 5:
		return s.SemesterMarks[0].ShortName, s.SemesterMarks[0].SemesterMarkID
	case 6:
		return s.QuarterMarks[2].ShortName, s.QuarterMarks[2].QuarterMarkID
	case 7:
		return s.QuarterMarks[3].ShortName, s.QuarterMarks[3].QuarterMarkID
	case 8:
		return s.SemesterMarks[1].ShortName, s.SemesterMarks[1].SemesterMarkID
	case 9:
		if s.YearMark != nil {
			return s.YearMark.ShortName, s.YearMark.YearMarkID
		}
	}
	return "", ""
}

func finalSetMark(s *client.FinalGradeStudent, col int, value, id string) {
	switch col {
	case 3:
		s.QuarterMarks[0] = client.QuarterMark{QuarterMarkID: id, ShortName: value}
	case 4:
		s.QuarterMarks[1] = client.QuarterMark{QuarterMarkID: id, ShortName: value}
	case 5:
		s.SemesterMarks[0] = client.SemesterMark{SemesterMarkID: id, ShortName: value}
	case 6:
		s.QuarterMarks[2] = client.QuarterMark{QuarterMarkID: id, ShortName: value}
	case 7:
		s.QuarterMarks[3] = client.QuarterMark{QuarterMarkID: id, ShortName: value}
	case 8:
		s.SemesterMarks[1] = client.SemesterMark{SemesterMarkID: id, ShortName: value}
	case 9:
		if value == "" && id == "" {
			s.YearMark = nil
			return
		}
		m := client.YearMark{}
		if s.YearMark != nil {
			m = *s.YearMark
		}
		m.YearMarkID, m.ShortName = id, value
		s.YearMark = &m
	}
}

func finalHasMark(value string) bool {
	return value != "" && value != "0" && parseGrade(value) >= 0
}

func roundHalfUp(v float64) int { return int(math.Floor(v + 0.5)) }

// finalWorkerPool runs jobs with two workers: one from the left, one from the right.
func finalWorkerPool(count int, fn func(i int)) {
	twoSidedPool(count, fn)
}

func semProp(dates [][]client.QuarterDates, qi int, last bool) int {
	if qi < 0 || qi >= len(dates) {
		return 0
	}
	for _, d := range dates[qi] {
		if len(d.Semester) == 0 {
			continue
		}
		if last {
			if id := d.Semester[len(d.Semester)-1].SemesterPropertyID; id != 0 {
				return id
			}
			continue
		}
		if id := d.Semester[0].SemesterPropertyID; id != 0 {
			return id
		}
	}
	return 0
}

func collectFinalProps(quarters []client.Quarter, dates [][]client.QuarterDates) finalProps {
	p := finalProps{}
	for i := range quarters {
		if i < len(p.quarter) {
			p.quarter[i] = quarters[i].ID
			if i < len(dates) && len(dates[i]) > 0 && dates[i][0].QuarterPropertyID != 0 {
				p.quarter[i] = dates[i][0].QuarterPropertyID
			}
		}
		if quarters[i].CurrentQuarter {
			p.current = i
		}
	}
	// H1 comes from Q1 (fallback Q2), H2 from Q3 (fallback Q4).
	p.semester[0] = semProp(dates, 0, false)
	if p.semester[0] == 0 {
		p.semester[0] = semProp(dates, 1, false)
	}
	p.semester[1] = semProp(dates, 2, true)
	if p.semester[1] == 0 {
		p.semester[1] = semProp(dates, 3, true)
	}
	for _, ds := range dates {
		for _, d := range ds {
			for _, y := range d.EducationYear {
				if y.EducationYearID != 0 {
					p.year = y.EducationYearID
					break
				}
			}
		}
	}
	if p.current >= len(dates) {
		p.current = 0
	}
	if p.current < len(dates) {
		for _, d := range dates[p.current] {
			for _, day := range d.Days {
				if day.AssignmentDateID != "" {
					p.days = append(p.days, day.AssignmentDateID)
				}
			}
		}
	}
	return p
}

// snapshot copies everything the background workers need on the UI thread.
func (t *FinalGradesTab) snapshot() finalCtx {
	var ctx finalCtx
	fyne.DoAndWait(func() {
		ctx.groupID, ctx.subjectID, ctx.curriculumID, _ = t.f.ids()
		ctx.students = append([]client.FinalGradeStudent(nil), t.students...)
		ctx.quarters = append([]client.Quarter(nil), t.quarters...)
		ctx.prop = t.prop
	})
	return ctx
}

// statusTicker updates the status every 200ms; the returned function stops it
// and waits until the ticker goroutine is gone.
func (t *FinalGradesTab) statusTicker(p *finalProgress, format func(int, int, int) string) func() {
	ticker := time.NewTicker(200 * time.Millisecond)
	done := make(chan struct{})
	tickerStopped := make(chan struct{})
	go func() {
		defer close(tickerStopped)
		for {
			select {
			case <-ticker.C:
				a, b, c := p.counts()
				msg := format(a, b, c)
				fyne.Do(func() { t.status.SetText(msg) })
			case <-done:
				ticker.Stop()
				return
			}
		}
	}()
	return func() {
		close(done)
		<-tickerStopped
	}
}

// ---------- Loading ----------

func (t *FinalGradesTab) loadData(quiet ...bool) {
	if !t.loading.CompareAndSwap(false, true) {
		return
	}
	defer t.loading.Store(false)

	seq := t.loadSeq.Add(1)
	silent := len(quiet) > 0 && quiet[0]
	if !silent {
		fyne.Do(func() {
			t.setButtons(false)
			t.status.SetText("Загрузка итоговых оценок…")
		})
	}

	var groupID, subjectID int
	var quarters []client.Quarter
	fyne.DoAndWait(func() {
		groupID, subjectID, _, _ = t.f.ids()
		if t.f.group != nil {
			quarters = append([]client.Quarter(nil), t.f.group.Quarters...)
		}
	})
	if len(quarters) == 0 {
		if !silent {
			fyne.Do(func() { t.status.SetText("Нет четвертей для загрузки") })
		}
		return
	}

	cl := t.c.GetClient()
	students, err := cl.GetFinalGradesAll(groupID, subjectID, quarters)
	if err != nil {
		fyne.Do(func() {
			if seq != t.loadSeq.Load() {
				return
			}
			if !silent {
				t.status.SetText("Ошибка загрузки: " + err.Error())
			}
			dialog.ShowError(err, t.c.GetWindow())
		})
		return
	}

	// Semester/year property IDs are taken from journal dates of all quarters.
	dates := make([][]client.QuarterDates, len(quarters))
	finalWorkerPool(len(quarters), func(i int) {
		d, e := cl.GetJournalDatesFull(groupID, subjectID, quarters[i].ID)
		if e == nil {
			dates[i] = d
		}
	})
	prop := collectFinalProps(quarters, dates)

	fyne.Do(func() {
		if seq != t.loadSeq.Load() {
			return
		}
		t.students = students
		t.quarters = quarters
		t.prop = prop
		t.lastCell, t.lastTap = widget.TableCellID{}, time.Time{}
		t.table.Refresh()
		t.setButtons(true)
		if !silent {
			t.status.SetText(fmt.Sprintf("Загружено учеников: %d", len(students)))
		}
	})
}

// ---------- Table ----------

func (t *FinalGradesTab) updateCell(id widget.TableCellID, l *widget.Label) {
	l.Alignment = fyne.TextAlignCenter
	l.TextStyle = fyne.TextStyle{}
	if id.Row < 0 || id.Row >= len(t.students) {
		l.SetText("")
		return
	}
	s := &t.students[id.Row]
	switch id.Col {
	case 0:
		l.SetText(strconv.Itoa(id.Row + 1))
	case 1:
		l.Alignment = fyne.TextAlignLeading
		l.SetText(formatStudentName(s.LastName, s.FirstName, s.MiddleName))
	case 2:
		l.SetText(averageText(s.AverageScore))
	default:
		value, _ := finalMarkAt(s, id.Col)
		if finalHasMark(value) {
			l.SetText(value)
			l.TextStyle.Bold = true
		} else {
			l.SetText(fmt.Sprintf("(%d)", averageToGrade(s.GetAverageScore())))
			l.TextStyle.Italic = true
		}
	}
	l.Refresh()
}

// ---------- Single mark editor ----------

func (t *FinalGradesTab) openMarkEditor(row, col int) {
	kind, idx, ok := finalColumnSpec(col)
	if !ok || row < 0 || row >= len(t.students) {
		return
	}
	s := &t.students[row]
	value, markID := finalMarkAt(s, col)
	studentID := s.StudentID
	name := formatStudentName(s.LastName, s.FirstName, s.MiddleName)
	_, subjectID, curriculumID, _ := t.f.ids()

	propID := 0
	switch kind {
	case markQuarter:
		if idx < len(t.prop.quarter) {
			propID = t.prop.quarter[idx]
		}
	case markSemester:
		propID = t.prop.semester[idx]
	case markYear:
		propID = t.prop.year
	}

	entry := widget.NewEntry()
	entry.SetPlaceHolder("от 2 до 10")
	if finalHasMark(value) {
		entry.SetText(value)
	}
	content := container.NewVBox(
		widget.NewLabel("Ученик: "+name),
		widget.NewLabelWithStyle(finalHeaders[col], fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewForm(widget.NewFormItem("Оценка:", entry)),
	)

	var dlg dialog.Dialog
	dlg = dialog.NewCustomConfirm("Итоговая оценка", "Сохранить", "Отмена", content, func(save bool) {
		if !save {
			return
		}
		mark := parseGrade(entry.Text)
		if mark < 2 || mark > 10 {
			dialog.ShowError(fmt.Errorf("введите оценку от 2 до 10"), t.c.GetWindow())
			return
		}
		if markID == "" && propID == 0 {
			dialog.ShowError(fmt.Errorf("не найден ID свойства для «%s»", finalHeaders[col]), t.c.GetWindow())
			return
		}
		go func() {
			cl := t.c.GetClient()
			var err error
			if markID != "" {
				err = cl.UpdateFinalGrade(markID, mark)
			} else {
				switch kind {
				case markQuarter:
					err = cl.CreateQuarterMark(studentID, propID, mark, subjectID, curriculumID)
				case markSemester:
					err = cl.CreateSemesterMark(studentID, propID, mark, subjectID, curriculumID)
				case markYear:
					err = cl.CreateYearMark(studentID, propID, mark, subjectID, curriculumID)
				}
			}
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, t.c.GetWindow())
					return
				}
				if row < len(t.students) && t.students[row].StudentID == studentID {
					finalSetMark(&t.students[row], col, strconv.Itoa(mark), markID)
				}
				t.table.Refresh()
				t.status.SetText(fmt.Sprintf("Оценка сохранена: %s — %d", name, mark))
			})
		}()
	}, t.c.GetWindow())

	if markID != "" {
		del := widget.NewButtonWithIcon("Удалить оценку", theme.DeleteIcon(), func() {
			dlg.Dismiss()
			dialog.ShowConfirm("Удалить оценку",
				fmt.Sprintf("Удалить оценку «%s» у ученика %s?", value, name),
				func(yes bool) {
					if !yes {
						return
					}
					id := markID
					go func() {
						err := t.c.GetClient().DeleteFinalGrade(id)
						fyne.Do(func() {
							if err != nil {
								dialog.ShowError(err, t.c.GetWindow())
								return
							}
							if row < len(t.students) && t.students[row].StudentID == studentID {
								finalSetMark(&t.students[row], col, "", "")
							}
							t.table.Refresh()
							t.status.SetText("Оценка удалена: " + name)
						})
					}()
				}, t.c.GetWindow())
		})
		del.Importance = widget.DangerImportance
		content.Add(del)
	}
	dlg.Show()
}

// ---------- Shared creation runner ----------

func (t *FinalGradesTab) createMarks(ctx finalCtx, jobs []finalJob, p *finalProgress,
	progress, final func(int, int, int) string) {

	stop := t.statusTicker(p, progress)
	finalWorkerPool(len(jobs), func(i int) {
		j := jobs[i]
		kind, idx, valid := finalColumnSpec(j.col)
		if !valid {
			p.skip.Add(1)
			return
		}
		cl := t.c.GetClient()
		var err error
		switch kind {
		case markQuarter:
			if idx >= len(ctx.prop.quarter) || ctx.prop.quarter[idx] == 0 {
				err = fmt.Errorf("нет ID четверти %d", idx+1)
			} else {
				err = cl.CreateQuarterMark(j.studentID, ctx.prop.quarter[idx], j.value, ctx.subjectID, ctx.curriculumID)
			}
		case markSemester:
			if ctx.prop.semester[idx] == 0 {
				err = fmt.Errorf("нет ID полугодия %d", idx+1)
			} else {
				err = cl.CreateSemesterMark(j.studentID, ctx.prop.semester[idx], j.value, ctx.subjectID, ctx.curriculumID)
			}
		case markYear:
			if ctx.prop.year == 0 {
				err = fmt.Errorf("нет ID годовой оценки")
			} else {
				err = cl.CreateYearMark(j.studentID, ctx.prop.year, j.value, ctx.subjectID, ctx.curriculumID)
			}
		}
		if err != nil {
			p.fail.Add(1)
		} else {
			p.ok.Add(1)
		}
	})
	stop()
	ok, bad, skip := p.counts()
	msg := final(ok, bad, skip)
	fyne.DoAndWait(func() { t.status.SetText(msg) })
	if len(jobs) > 0 {
		go t.loadData(true) // refresh mark IDs silently, keep the final status
	}
}

// ---------- "Принять рекомендации" ----------

func (t *FinalGradesTab) onRecommend() {
	if !t.busy.CompareAndSwap(false, true) {
		return
	}
	message := "Правила расчёта:\n" +
		"• Четверть — среднее оценок по предмету (половина округляется вверх).\n" +
		"• Полугодие 1 = (Ч1 + Ч2) / 2, Полугодие 2 = (Ч3 + Ч4) / 2.\n" +
		"• Годовая = (Ч1 + Ч2 + Ч3 + Ч4) / 4, половина вверх.\n" +
		"• Существующие оценки НЕ перезаписываются.\n\nОбработка в 2 потока: один с начала списка, второй с конца."
	dialog.ShowConfirm("Принять рекомендации", message, func(yes bool) {
		if !yes {
			t.busy.Store(false)
			return
		}
		go t.runRecommendations()
	}, t.c.GetWindow())
}

func (t *FinalGradesTab) runRecommendations() {
	defer t.busy.Store(false)
	ctx := t.snapshot()
	if len(ctx.students) == 0 {
		return
	}

	// Recommended quarter grade = rounded average of subject marks per quarter.
	rec := make([]map[int]int, len(ctx.quarters))
	cl := t.c.GetClient()
	finalWorkerPool(len(ctx.quarters), func(i int) {
		perStudent := map[int]int{}
		students, err := cl.GetJournalStudents(ctx.groupID, ctx.subjectID, ctx.quarters[i].ID)
		if err == nil {
			for _, s := range students {
				sum, count := 0, 0
				for _, m := range s.SubjectMarks {
					if v := parseGrade(m.ShortName); v >= 2 && v <= 10 {
						sum += v
						count++
					}
				}
				if count > 0 {
					perStudent[s.StudentID] = roundHalfUp(float64(sum) / float64(count))
				}
			}
		}
		rec[i] = perStudent
	})

	qOf := func(qi, studentID int) int {
		if qi < 0 || qi >= len(rec) {
			return 0
		}
		return rec[qi][studentID]
	}

	p := &finalProgress{}
	total := len(ctx.students) * finalMarkColCount
	jobs := make([]finalJob, 0, total)
	for row := range ctx.students {
		s := &ctx.students[row]
		q := [4]int{qOf(0, s.StudentID), qOf(1, s.StudentID), qOf(2, s.StudentID), qOf(3, s.StudentID)}
		for col := finalFirstMarkCol; col < finalFirstMarkCol+finalMarkColCount; col++ {
			old, _ := finalMarkAt(s, col)
			if finalHasMark(old) {
				p.skip.Add(1)
				continue
			}
			var grade int
			switch col {
			case 3:
				grade = q[0]
			case 4:
				grade = q[1]
			case 5:
				if q[0] > 0 && q[1] > 0 {
					grade = roundHalfUp(float64(q[0]+q[1]) / 2)
				}
			case 6:
				grade = q[2]
			case 7:
				grade = q[3]
			case 8:
				if q[2] > 0 && q[3] > 0 {
					grade = roundHalfUp(float64(q[2]+q[3]) / 2)
				}
			case 9:
				if q[0] > 0 && q[1] > 0 && q[2] > 0 && q[3] > 0 {
					grade = roundHalfUp(float64(q[0]+q[1]+q[2]+q[3]) / 4)
				}
			}
			if grade < 2 || grade > 10 {
				p.skip.Add(1)
				continue
			}
			jobs = append(jobs, finalJob{row: row, col: col, value: grade, studentID: s.StudentID})
		}
	}

	t.createMarks(ctx, jobs, p,
		func(ok, bad, skip int) string {
			return fmt.Sprintf("Рекомендации: ✓ %d / ✗ %d / ⊘ %d из %d", ok, bad, skip, total)
		},
		func(ok, bad, skip int) string {
			return fmt.Sprintf("Рекомендации приняты: ✓ %d / ✗ %d / ⊘ %d пропущено", ok, bad, skip)
		})
}

// ---------- "Подписать итоговые" ----------

func (t *FinalGradesTab) onSign() {
	if !t.busy.CompareAndSwap(false, true) {
		return
	}
	scorers := make([]AvgScorer, len(t.students))
	for i := range t.students {
		scorers[i] = &t.students[i]
	}
	avg := classAverage(scorers)
	diligence, comment := averageCategory(avg)
	message := fmt.Sprintf("Средний балл: %s\nКатегория: %s\nКомментарий: %s\nУчеников: %d\n\nПодписать дневники?",
		strconv.FormatFloat(avg, 'f', 2, 64), diligence, comment, len(t.students))
	dialog.ShowConfirm("Подписать итоговые", message, func(yes bool) {
		if !yes {
			t.busy.Store(false)
			return
		}
		go t.runSign(diligence, comment)
	}, t.c.GetWindow())
}

func (t *FinalGradesTab) runSign(diligence, comment string) {
	defer t.busy.Store(false)
	ctx := t.snapshot()
	total := len(ctx.students)
	if total == 0 || len(ctx.prop.days) == 0 {
		fyne.Do(func() { t.status.SetText("Нет учеников или дат для подписи") })
		return
	}
	text := fmt.Sprintf("%s. %s", diligence, comment)
	p := &finalProgress{}
	stop := t.statusTicker(p, func(ok, bad, skip int) string {
		return fmt.Sprintf("Подпись %d/%d: ✓ %d / ✗ %d", ok+bad, total, ok, bad)
	})
	quarterID := 0
	if ctx.prop.current < len(ctx.prop.quarter) {
		quarterID = ctx.prop.quarter[ctx.prop.current]
	}
	cl := t.c.GetClient()
	finalWorkerPool(total, func(i int) {
		dateID := ctx.prop.days[i%len(ctx.prop.days)]
		var err error
		if quarterID == 0 {
			err = fmt.Errorf("нет ID текущей четверти")
		} else {
			err = cl.CreateDiaryComment(ctx.students[i].StudentID, dateID, quarterID, text)
		}
		if err != nil {
			p.fail.Add(1)
		} else {
			p.ok.Add(1)
		}
	})
	stop()
	ok, _, _ := p.counts()
	msg := fmt.Sprintf("Подписано: %d/%d учеников — %s", ok, total, text)
	fyne.DoAndWait(func() { t.status.SetText(msg) })
}

// ---------- "Рандом" ----------

func (t *FinalGradesTab) onRandom() {
	if !t.busy.CompareAndSwap(false, true) {
		return
	}
	rangeSel := widget.NewSelect(comboNames(), func(string) {})
	rangeSel.SetSelectedIndex(0)
	checks := make([]*widget.Check, finalMarkColCount)
	boxes := make([]fyne.CanvasObject, finalMarkColCount)
	for i, name := range finalMarkNames {
		ch := widget.NewCheck(name, nil)
		if i < 2 {
			ch.SetChecked(true)
		}
		checks[i], boxes[i] = ch, ch
	}
	items := []*widget.FormItem{
		widget.NewFormItem("Диапазон:", rangeSel),
		widget.NewFormItem("Колонки:", container.NewVBox(boxes...)),
	}
	dialog.ShowForm("Рандомные оценки", "Заполнить", "Отмена", items, func(yes bool) {
		if !yes {
			t.busy.Store(false)
			return
		}
		lo, hi := 7, 10
		if i := rangeSel.SelectedIndex(); i >= 0 && i < len(GradeCombos) {
			lo, hi = GradeCombos[i].MinVal, GradeCombos[i].Max
		}
		var cols []int
		for i, ch := range checks {
			if ch.Checked {
				cols = append(cols, finalFirstMarkCol+i)
			}
		}
		if len(cols) == 0 {
			t.busy.Store(false)
			fyne.Do(func() { t.status.SetText("Не выбрана ни одна колонка") })
			return
		}
		go t.runRandom(cols, lo, hi)
	}, t.c.GetWindow())
}

func (t *FinalGradesTab) runRandom(cols []int, lo, hi int) {
	defer t.busy.Store(false)
	ctx := t.snapshot()
	total := len(ctx.students) * len(cols)
	p := &finalProgress{}
	jobs := make([]finalJob, 0, total)
	for row := range ctx.students {
		s := &ctx.students[row]
		for _, col := range cols {
			value, _ := finalMarkAt(s, col)
			if finalHasMark(value) {
				p.skip.Add(1)
				continue
			}
			jobs = append(jobs, finalJob{row: row, col: col, value: randomGrade(lo, hi), studentID: s.StudentID})
		}
	}
	t.createMarks(ctx, jobs, p,
		func(ok, bad, skip int) string {
			return fmt.Sprintf("Рандом: ✓ %d / ✗ %d / ⊘ %d из %d", ok, bad, skip, total)
		},
		func(ok, bad, skip int) string {
			return fmt.Sprintf("Рандом заполнен: ✓ %d / ✗ %d / ⊘ %d пропущено, учеников: %d",
				ok, bad, skip, len(ctx.students))
		})
}
