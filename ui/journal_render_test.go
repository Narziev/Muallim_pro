package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/4codegit/MUALLIM_PRO/client"
)

type fakeController struct{ win fyne.Window }

func (f *fakeController) Login(string, string) error              { return nil }
func (f *fakeController) GetClient() *client.MuallimClient        { return client.NewMuallimClient() }
func (f *fakeController) SelectSchool(int) error                  { return nil }
func (f *fakeController) GetWindow() fyne.Window                  { return f.win }
func (f *fakeController) ShowDashboard()                          {}
func (f *fakeController) SaveSession(string, string, int, bool)   {}
func (f *fakeController) GetSavedSession() (string, string, bool) { return "", "", false }
func (f *fakeController) Logout()                                 {}
func (f *fakeController) ToggleTheme()                            {}

func TestJournalTableRenders(t *testing.T) {
	test.NewApp()
	win := test.NewWindow(container.NewVBox())
	d := NewDashboard(&fakeController{win: win})

	d.students = []client.Student{
		{StudentID: 1, LastName: "Иванов", FirstName: "Иван", AverageScore: "8.5"},
		{StudentID: 2, LastName: "Петров", FirstName: "Пётр", AverageScore: "7.0"},
		{StudentID: 3, LastName: "Сидоров", FirstName: "Сидор", AverageScore: ""},
	}
	d.dates = []client.Day{
		{AssignmentDate: "2026-12-01", WeekdayShortName: "ПН"},
		{AssignmentDate: "2026-12-02", WeekdayShortName: "ВТ"},
		{AssignmentDate: "2026-12-03", WeekdayShortName: "СР"},
	}
	d.filters.group = &client.JournalGroup{ID: 1, Number: 5, Name: "Б"}
	d.filters.subject = &client.Subject{SubjectID: 1, SubjectName: "Русский язык"}
	d.filters.quarter = &client.Quarter{ID: 2, Name: "2 четверть"}
	d.rebuildTable()

	content := container.NewBorder(
		container.NewVBox(),
		nil, nil, nil,
		d.gradesContainer,
	)
	w := test.NewWindow(content)
	w.Resize(fyne.NewSize(1000, 600))

	markup := test.RenderToMarkup(w.Canvas())
	for _, want := range []string{"Иванов", "Петров", "Сидоров", "8.5", "Ср."} {
		if !strings.Contains(markup, want) {
			t.Errorf("в рендере не найдено: %q", want)
		} else {
			t.Logf("найдено: %q", want)
		}
	}
}
