package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type LoginScreen struct {
	controller Controller
	container  *fyne.Container

	loginEntry *widget.Entry
	passEntry  *widget.Entry
	remember   *widget.Check
	loginBtn   *widget.Button
	schoolSel  *widget.Select
	schoolBox  *fyne.Container
	formBox    *fyne.Container
}

func NewLoginScreen(c Controller) *LoginScreen {
	l := &LoginScreen{controller: c}
	l.buildUI()
	return l
}

func (l *LoginScreen) buildUI() {
	l.loginEntry = widget.NewEntry()
	l.loginEntry.SetPlaceHolder("Логин")
	l.passEntry = widget.NewPasswordEntry()
	l.passEntry.SetPlaceHolder("Пароль")
	l.remember = widget.NewCheck("Запомнить меня", nil)
	l.loginBtn = widget.NewButtonWithIcon("Войти", theme.LoginIcon(), l.onLoginTapped)
	l.loginBtn.Importance = widget.HighImportance

	login, password, remember := l.controller.GetSavedSession()
	l.loginEntry.SetText(login)
	if remember {
		l.passEntry.SetText(password)
		l.remember.SetChecked(true)
	}

	l.loginEntry.OnSubmitted = func(string) {
		l.controller.GetWindow().Canvas().Focus(l.passEntry)
	}
	l.passEntry.OnSubmitted = func(string) { l.onLoginTapped() }

	l.formBox = container.NewVBox(
		widget.NewLabel("Логин"), l.loginEntry,
		widget.NewLabel("Пароль"), l.passEntry,
		l.remember, l.loginBtn,
	)

	l.schoolSel = widget.NewSelect([]string{}, l.onSchoolSelected)
	l.schoolSel.PlaceHolder = "Выберите школу..."
	l.schoolBox = container.NewVBox(
		widget.NewLabelWithStyle("Выберите школу/роль:", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		l.schoolSel,
	)
	l.schoolBox.Hide()

	title := widget.NewLabelWithStyle("MUALLIM PRO", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	subtitle := widget.NewLabelWithStyle("Автоматизация электронного журнала edonish.tj",
		fyne.TextAlignCenter, fyne.TextStyle{Italic: true})

	box := container.NewVBox(title, subtitle, widget.NewSeparator(), l.formBox, l.schoolBox)
	l.container = container.NewPadded(container.NewCenter(box))
}

func (l *LoginScreen) Container() fyne.CanvasObject { return l.container }

func (l *LoginScreen) GetLoginEntry() *widget.Entry { return l.loginEntry }

func (l *LoginScreen) onLoginTapped() {
	login, password := strings.TrimSpace(l.loginEntry.Text), l.passEntry.Text
	if login == "" || password == "" {
		dialog.ShowInformation("Внимание", "Введите логин и пароль", l.controller.GetWindow())
		return
	}
	l.loginBtn.Disable()
	l.loginBtn.SetText("Вход...")
	go func() {
		err := l.controller.Login(login, password)
		fyne.Do(func() {
			l.loginBtn.Enable()
			l.loginBtn.SetText("Войти")
			if err != nil {
				dialog.ShowError(err, l.controller.GetWindow())
				return
			}
			schools := l.controller.GetClient().Schools
			options := make([]string, 0, len(schools))
			for _, s := range schools {
				options = append(options, fmt.Sprintf("%s (%s)", s.SchoolName, s.Name))
			}
			l.schoolSel.Options = options
			l.schoolSel.Refresh()
			l.formBox.Hide()
			l.schoolBox.Show()
			if len(options) == 1 {
				l.schoolSel.SetSelectedIndex(0)
			} else {
				l.schoolSel.ClearSelected()
			}
		})
	}()
}

func (l *LoginScreen) onSchoolSelected(selected string) {
	for i, option := range l.schoolSel.Options {
		if option != selected {
			continue
		}
		schools := l.controller.GetClient().Schools
		if i >= len(schools) {
			return
		}
		if err := l.controller.SelectSchool(schools[i].SchoolID); err != nil {
			dialog.ShowError(err, l.controller.GetWindow())
			return
		}
		l.controller.SaveSession(strings.TrimSpace(l.loginEntry.Text), l.passEntry.Text,
			schools[i].SchoolID, l.remember.Checked)
		l.controller.ShowDashboard()
		return
	}
}
