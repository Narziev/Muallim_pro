package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/theme"

	"github.com/4codegit/MUALLIM_PRO/client"
	"github.com/4codegit/MUALLIM_PRO/ui"
)

type SessionData struct {
	LoginID  string `json:"login_id"`
	Password string `json:"password"`
	SchoolID int    `json:"school_id"`
	Remember bool   `json:"remember"`
}

type AppController struct {
	fyneApp     fyne.App
	window      fyne.Window
	apiClient   *client.MuallimClient
	themeMode   int
	fullscreen  bool
	session     *SessionData
	loginScreen *ui.LoginScreen
}

func NewAppController() *AppController {
	ac := &AppController{
		fyneApp:   app.NewWithID("com.muallim.pro"),
		apiClient: client.NewMuallimClient(),
	}
	ac.window = ac.fyneApp.NewWindow("MUALLIM PRO")
	ac.window.Resize(fyne.NewSize(1200, 800))
	ac.window.CenterOnScreen()
	ac.fyneApp.Settings().SetTheme(theme.DarkTheme())
	ac.loadSession()
	return ac
}

func (ac *AppController) Run() {
	ac.ShowLogin()
	// Open maximized so the whole UI is visible at once; F11 toggles back.
	ac.fullscreen = true
	ac.window.SetFullScreen(true)
	ac.window.ShowAndRun()
}

// ToggleFullscreen switches between maximized and normal window size (F11).
func (ac *AppController) ToggleFullscreen() {
	ac.fullscreen = !ac.fullscreen
	ac.window.SetFullScreen(ac.fullscreen)
}

func sessionFilePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".muallim_pro_session.json")
}

func (ac *AppController) loadSession() {
	path := sessionFilePath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var session SessionData
	if json.Unmarshal(data, &session) == nil {
		ac.session = &session
	}
}

func (ac *AppController) SaveSession(login, password string, schoolID int, remember bool) {
	if remember {
		ac.session = &SessionData{LoginID: login, Password: password, SchoolID: schoolID, Remember: true}
	} else {
		ac.session = &SessionData{LoginID: login, SchoolID: schoolID}
	}
	path := sessionFilePath()
	if path == "" {
		return
	}
	data, err := json.Marshal(ac.session)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0600)
}

func (ac *AppController) GetSavedSession() (string, string, bool) {
	if ac.session == nil {
		return "", "", false
	}
	return ac.session.LoginID, ac.session.Password, ac.session.Remember
}

func (ac *AppController) Login(login, password string) error {
	if err := ac.apiClient.Login(login, password); err != nil {
		return err
	}
	return ac.apiClient.FetchHeaderInfo()
}

func (ac *AppController) SelectSchool(schoolID int) error {
	return ac.apiClient.SelectSchool(schoolID)
}

func (ac *AppController) GetClient() *client.MuallimClient { return ac.apiClient }
func (ac *AppController) GetWindow() fyne.Window           { return ac.window }

func (ac *AppController) ShowLogin() {
	// A tiny handler replaces the journal shortcuts after logout and keeps
	// F11 working on the login screen.
	ac.window.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyF11 {
			ac.ToggleFullscreen()
		}
	})
	ac.loginScreen = ui.NewLoginScreen(ac)
	ac.window.SetContent(ac.loginScreen.Container())
	ac.window.Canvas().Focus(ac.loginScreen.GetLoginEntry())
}

func (ac *AppController) ShowDashboard() {
	ac.window.SetContent(ui.NewDashboard(ac).Container())
}

func (ac *AppController) Logout() {
	ac.apiClient = client.NewMuallimClient()
	ac.ShowLogin()
}

func (ac *AppController) ToggleTheme() {
	ac.themeMode = (ac.themeMode + 1) % 3
	switch ac.themeMode {
	case 0:
		ac.fyneApp.Settings().SetTheme(theme.DarkTheme())
	case 1:
		ac.fyneApp.Settings().SetTheme(ui.NewModernWhiteTheme())
	case 2:
		ac.fyneApp.Settings().SetTheme(theme.LightTheme())
	}
}
