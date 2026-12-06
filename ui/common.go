// Package ui contains the Fyne user interface of MUALLIM PRO.
package ui

import (
	"image/color"
	"math/rand"
	"strconv"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/4codegit/MUALLIM_PRO/client"
)

const AppVersion = "v1.0.0"

var (
	colorNavBG   = color.NRGBA{R: 15, G: 23, B: 42, A: 255}
	colorAccent  = color.NRGBA{R: 56, G: 189, B: 248, A: 255}
	colorGreen   = color.NRGBA{R: 46, G: 125, B: 50, A: 255}
	colorMuted   = color.NRGBA{R: 158, G: 158, B: 158, A: 255}
	colorDanger  = color.NRGBA{R: 198, G: 40, B: 40, A: 255}
	colorSuggest = color.NRGBA{R: 120, G: 120, B: 120, A: 255}
)

type Controller interface {
	Login(username, password string) error
	GetClient() *client.MuallimClient
	SelectSchool(schoolID int) error
	GetWindow() fyne.Window
	ShowDashboard()
	SaveSession(login, password string, schoolID int, remember bool)
	GetSavedSession() (string, string, bool)
	Logout()
	ToggleTheme()
}

// ---------- Small helpers ----------

func shortDate(date string) string {
	if len(date) < 5 {
		return date
	}
	return date[5:]
}

func formatStudentName(last, first, middle string) string {
	name := strings.TrimSpace(last + " " + first)
	if middle != "" {
		name += " " + strings.ToUpper(string([]rune(middle)[0])) + "."
	}
	return name
}

func parseGrade(s string) int {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '/'); i > 0 {
		if s[:i] == "0" {
			return -1
		}
		s = s[:i]
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 2 || v > 10 {
		return -1
	}
	return v
}

func averageToGrade(avg float64) int {
	switch {
	case avg >= 9.5:
		return 10
	case avg >= 8.5:
		return 9
	case avg >= 7.5:
		return 8
	case avg >= 6.5:
		return 7
	case avg >= 5.5:
		return 6
	case avg >= 4.5:
		return 5
	case avg >= 3.5:
		return 4
	case avg >= 2.5:
		return 3
	default:
		return 2
	}
}

func classAverage(scorers []AvgScorer) float64 {
	sum, count := 0.0, 0
	for _, s := range scorers {
		if v := s.GetAverageScore(); v > 0 {
			sum += v
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

type AvgScorer interface{ GetAverageScore() float64 }

func averageCategory(avg float64) (diligence, comment string) {
	switch {
	case avg >= 8.5:
		return "Отличный", "Хорошо и отлично"
	case avg >= 6.5:
		return "Хорошо", "Хорошо и удовлетворительно"
	default:
		return "Удовлетворительный", "Плохо и удовлетворительно"
	}
}

type GradeCombo struct {
	Name        string
	MinVal, Max int
}

var GradeCombos = []GradeCombo{
	{Name: "Хорошо и Отлично", MinVal: 7, Max: 10},
	{Name: "Хорошо и Плохо", MinVal: 4, Max: 8},
	{Name: "Удовлетворительно и Плохо", MinVal: 3, Max: 6},
	{Name: "Отлично только", MinVal: 9, Max: 10},
	{Name: "Хорошо только", MinVal: 7, Max: 8},
}

func comboNames() []string {
	names := make([]string, 0, len(GradeCombos))
	for _, c := range GradeCombos {
		names = append(names, c.Name)
	}
	return names
}

// twoSidedPool runs count jobs with exactly two workers: the first takes
// jobs from the left (0, 1, 2...), the second from the right (count-1,
// count-2...). They meet in the middle, so every index is handled once.
func twoSidedPool(count int, fn func(i int)) {
	if count <= 0 {
		return
	}
	middle := (count + 1) / 2
	var wg sync.WaitGroup
	for side := 0; side < 2; side++ {
		wg.Add(1)
		go func(fromLeft bool) {
			defer wg.Done()
			if fromLeft {
				for i := 0; i < middle; i++ {
					fn(i)
				}
			} else {
				for i := count - 1; i >= middle; i-- {
					fn(i)
				}
			}
		}(side == 0)
	}
	wg.Wait()
}

func randomGrade(min, max int) int {
	if min > max {
		min, max = max, min
	}
	return min + rand.Intn(max-min+1)
}

func splitLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// ---------- Modern white theme ----------

type ModernWhiteTheme struct{}

func NewModernWhiteTheme() *ModernWhiteTheme { return &ModernWhiteTheme{} }

func (m *ModernWhiteTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground, theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return color.White
	case theme.ColorNameButton:
		return color.NRGBA{R: 245, G: 245, B: 245, A: 255}
	case theme.ColorNameHover:
		return color.NRGBA{R: 240, G: 240, B: 240, A: 255}
	case theme.ColorNamePressed:
		return color.NRGBA{R: 224, G: 224, B: 224, A: 255}
	case theme.ColorNameDisabledButton, theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 189, G: 189, B: 189, A: 255}
	case theme.ColorNameSeparator, theme.ColorNameInputBorder:
		return color.NRGBA{R: 158, G: 158, B: 158, A: 255}
	case theme.ColorNameForeground:
		return color.NRGBA{R: 33, G: 33, B: 33, A: 255}
	case theme.ColorNameError:
		return colorDanger
	case theme.ColorNameInputBackground:
		return color.NRGBA{R: 250, G: 250, B: 250, A: 255}
	case theme.ColorNamePrimary, theme.ColorNameSuccess:
		return colorGreen
	case theme.ColorNameSelection:
		return color.NRGBA{R: 200, G: 230, B: 201, A: 255}
	case theme.ColorNameWarning:
		return color.NRGBA{R: 230, G: 92, B: 0, A: 255}
	case theme.ColorNameShadow:
		return color.NRGBA{R: 0, G: 0, B: 0, A: 20}
	}
	return theme.DefaultTheme().Color(name, theme.VariantLight)
}

func (m *ModernWhiteTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

func (m *ModernWhiteTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

func (m *ModernWhiteTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNamePadding:
		return 5
	case theme.SizeNameInnerPadding:
		return 8
	case theme.SizeNameText:
		return 14
	case theme.SizeNameHeadingText:
		return 18
	case theme.SizeNameSubHeadingText:
		return 15
	case theme.SizeNameCaptionText:
		return 12
	case theme.SizeNameSeparatorThickness:
		return 1
	case theme.SizeNameLineSpacing:
		return 4
	}
	return theme.DefaultTheme().Size(name)
}

// ---------- Keyboard interceptor ----------

type keyInterceptor struct {
	widget.BaseWidget
	child     fyne.CanvasObject
	onKeyDown func(*fyne.KeyEvent)
}

func newKeyInterceptor(child fyne.CanvasObject, onKeyDown func(*fyne.KeyEvent)) *keyInterceptor {
	ki := &keyInterceptor{child: child, onKeyDown: onKeyDown}
	ki.ExtendBaseWidget(ki)
	return ki
}

func (ki *keyInterceptor) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(ki.child)
}

func (ki *keyInterceptor) TypedKey(ev *fyne.KeyEvent) {
	if ki.onKeyDown != nil {
		ki.onKeyDown(ev)
	}
}

func (ki *keyInterceptor) TypedRune(rune) {}

func (ki *keyInterceptor) FocusGained() {}
func (ki *keyInterceptor) FocusLost()   {}

// ---------- Common filters ----------

type filters struct {
	classSel   *widget.Select
	subjectSel *widget.Select
	quarterSel *widget.Select
	group      *client.JournalGroup
	subject    *client.Subject
	quarter    *client.Quarter
	options    *client.JournalOptions
}

func newFilters(controller Controller, withQuarter bool, onChanged func()) *filters {
	f := &filters{}
	f.classSel = widget.NewSelect([]string{}, func(string) { onChanged() })
	f.subjectSel = widget.NewSelect([]string{}, func(string) { onChanged() })
	if withQuarter {
		f.quarterSel = widget.NewSelect([]string{}, func(string) { onChanged() })
	}
	go f.load(controller, onChanged)
	return f
}

func (f *filters) container() *fyne.Container {
	items := []fyne.CanvasObject{
		widget.NewLabel("Класс:"), f.classSel,
		widget.NewLabel("Предмет:"), f.subjectSel,
	}
	if f.quarterSel != nil {
		items = append(items, widget.NewLabel("Четверть:"), f.quarterSel)
	}
	return containerGrid(items)
}

func (f *filters) load(controller Controller, onChanged func()) {
	options, err := controller.GetClient().GetJournalOptions()
	if err != nil {
		fyne.Do(func() {
			dialog.ShowError(err, controller.GetWindow())
		})
		return
	}
	fyne.Do(func() {
		f.options = options
		f.classSel.Options = groupNames(options.Groups)
		f.classSel.Refresh()
		if len(options.Groups) > 0 {
			withoutChange(f.classSel, func() { f.classSel.SetSelectedIndex(0) })
			f.selectClass(f.classSel.Selected)
			onChanged()
		}
	})
}

// withoutChange sets a Select value without firing its OnChanged callback.
// Needed when one filter programmatically fills another: otherwise the
// nested callback would select the first filter again and recurse forever.
func withoutChange(sel *widget.Select, fn func()) {
	if sel == nil {
		fn()
		return
	}
	old := sel.OnChanged
	sel.OnChanged = nil
	defer func() { sel.OnChanged = old }()
	fn()
}

func groupNames(groups []client.JournalGroup) []string {
	names := make([]string, 0, len(groups))
	for _, g := range groups {
		names = append(names, strconv.Itoa(g.Number)+" "+g.Name)
	}
	return names
}

func (f *filters) selectClass(name string) {
	f.group = nil
	if f.options != nil {
		for i := range f.options.Groups {
			if groupNames(f.options.Groups)[i] == name {
				f.group = &f.options.Groups[i]
				break
			}
		}
	}
	subjects, quarters := []string{}, []string{}
	var group client.JournalGroup
	if f.group != nil {
		group = *f.group
	}
	for _, s := range group.Subjects {
		subjects = append(subjects, s.SubjectName)
	}
	for _, q := range group.Quarters {
		quarters = append(quarters, q.Name)
	}
	withoutChange(f.subjectSel, func() {
		f.subjectSel.ClearSelected()
		f.subjectSel.Options = subjects
		f.subjectSel.Refresh()
	})
	if f.quarterSel != nil {
		withoutChange(f.quarterSel, func() {
			f.quarterSel.ClearSelected()
			f.quarterSel.Options = quarters
			f.quarterSel.Refresh()
			idx := 0
			for i, q := range group.Quarters {
				if q.CurrentQuarter {
					idx = i
				}
			}
			if len(quarters) > 0 {
				f.quarterSel.SetSelectedIndex(idx)
			}
		})
	}
	if len(subjects) > 0 {
		withoutChange(f.subjectSel, func() { f.subjectSel.SetSelectedIndex(0) })
		f.selectSubject(f.subjectSel.Selected)
	}
}

func (f *filters) selectSubject(name string) {
	f.subject = nil
	if f.group != nil {
		for i := range f.group.Subjects {
			if f.group.Subjects[i].SubjectName == name {
				f.subject = &f.group.Subjects[i]
			}
		}
	}
}

func (f *filters) selectQuarter(name string) {
	f.quarter = nil
	if f.group != nil {
		for i := range f.group.Quarters {
			if f.group.Quarters[i].Name == name {
				f.quarter = &f.group.Quarters[i]
			}
		}
	}
}

func (f *filters) ready() bool {
	return f.group != nil && f.subject != nil && (f.quarterSel == nil || f.quarter != nil)
}

func (f *filters) ids() (groupID, subjectID, curriculumID, quarterID int) {
	if f.group != nil {
		groupID = f.group.ID
	}
	if f.subject != nil {
		subjectID, curriculumID = f.subject.SubjectID, f.subject.CurriculumPropertyID
	}
	if f.quarter != nil {
		quarterID = f.quarter.ID
	}
	return
}

func formatWeekday(day client.Day) string {
	label := day.WeekdayShortName
	if label == "" {
		label = "—"
	}
	return label + "\n" + shortDate(day.AssignmentDate)
}

func markForDate(marks []client.SubjectMark, dateID string) client.SubjectMark {
	for _, m := range marks {
		if m.AssignmentDateID == dateID {
			return m
		}
	}
	return client.SubjectMark{}
}

func averageText(s string) string {
	if s == "" || s == "0.0" {
		return "—"
	}
	return s
}

// short helper for a two-column label grid
func containerGrid(objects []fyne.CanvasObject) *fyne.Container {
	return container.NewGridWithColumns(2, objects...)
}
