// Package client talks to the edonish.tj API.
package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	APIBase       = "https://api.edonish.tj"
	APILogin      = APIBase + "/auth/v1/login"
	APIRefresh    = APIBase + "/auth/v1/refresh_token"
	APIHeaderInfo = APIBase + "/auth/v1/header/info"
	LangRU        = 2
)

var RolePrefixMap = map[string]string{
	"teacher":              "/teacher/v1",
	"classroom-teacher":    "/teacher/v1",
	"school-administrator": "/school_admin/v1",
	"school_admin":         "/school_admin/v1",
	"school-director":      "/director/v1",
	"director":             "/director/v1",
	"head-teacher":         "/headteacher/v1",
	"headteacher":          "/headteacher/v1",
	"chief-curator":        "/chief_curator/v1",
	"chief_curator":        "/chief_curator/v1",
	"regional_curator":     "/regional_curator/v1",
	"parent":               "/parent/v1",
	"student":              "/student/v1",
}

// ---------- Data model ----------

type UserInfo struct {
	UID       string `json:"uid"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type LoginResponse struct {
	JWTToken     string `json:"jwt_token"`
	RefreshToken string `json:"refresh_token"`
	UID          string `json:"uid"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	StatusCode   int    `json:"status_code"`
}

type School struct {
	SchoolID   int    `json:"schoolId"`
	Name       string `json:"name"`
	SchoolName string `json:"schoolName"`
}

type JournalOptions struct {
	Groups []JournalGroup `json:"groups"`
}

type JournalGroup struct {
	ID       int       `json:"id"`
	Number   int       `json:"number"`
	Name     string    `json:"name"`
	Subjects []Subject `json:"subjects"`
	Quarters []Quarter `json:"quarters"`
}

type Subject struct {
	SubjectID            int    `json:"subjectId"`
	SubjectName          string `json:"subjectName"`
	CurriculumPropertyID int    `json:"curriculumPropertyId"`
}

type Quarter struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	StartDate      string `json:"startDate"`
	EndDate        string `json:"endDate"`
	CurrentQuarter bool   `json:"currentQuarter"`
}

type QuarterDates struct {
	Name              string          `json:"name"`
	QuarterPropertyID int             `json:"quarterPropertyId"`
	StartDate         string          `json:"startDate"`
	EndDate           string          `json:"endDate"`
	CurrentDate       string          `json:"currentDate"`
	Semester          []SemesterInfo  `json:"semester"`
	EducationYear     []EducationYear `json:"educationYear"`
	Days              []Day           `json:"days"`
}

type SemesterInfo struct {
	SemesterName       string `json:"semesterName"`
	SemesterPropertyID int    `json:"semesterPropertyId"`
}

type EducationYear struct {
	EducationYearName string `json:"educationYearName"`
	EducationYearID   int    `json:"educationYearId"`
}

type Day struct {
	AssignmentDate   string `json:"assignmentDate"`
	AssignmentDateID string `json:"assignmentDateId"`
	WeekdayName      string `json:"weekdayName"`
	WeekdayShortName string `json:"weekdayShortName"`
	SubjectID        int    `json:"subjectId"`
	SubjectName      string `json:"subjectName"`
	Topic            string `json:"topic"`
	HomeWork         string `json:"homeWork"`
}

type SubjectMark struct {
	AssignmentDateID string `json:"assignmentDateId"`
	AssignmentMarkID string `json:"assignmentMarkId"`
	ShortName        string `json:"shortName"`
	IsNum            bool   `json:"isNum"`
	Comment          string `json:"comment"`
}

type QuarterMark struct {
	QuarterMarkID string `json:"quarterMarkId"`
	ShortName     string `json:"shortName"`
}

type SemesterMark struct {
	SemesterMarkID string `json:"semesterMarkId"`
	ShortName      string `json:"shortName"`
}

type YearMark struct {
	YearMarkID string `json:"yearMarkId"`
	ShortName  string `json:"shortName"`
}

type AccessInfo struct {
	Edit bool `json:"edit"`
}

type Student struct {
	StudentID     int            `json:"studentId"`
	LastName      string         `json:"lastName"`
	FirstName     string         `json:"firstName"`
	MiddleName    string         `json:"middleName"`
	GroupID       int            `json:"groupId"`
	GroupName     string         `json:"groupName"`
	SubjectMarks  []SubjectMark  `json:"subjectMarks"`
	QuarterMarks  []QuarterMark  `json:"quarterMark"`
	SemesterMarks []SemesterMark `json:"semesterMark"`
	YearMarks     []YearMark     `json:"yearMark"`
	AverageScore  string         `json:"averageScore"`
	Access        []AccessInfo   `json:"access"`
}

func (s *Student) GetYearMark() *YearMark {
	if len(s.YearMarks) > 0 {
		return &s.YearMarks[0]
	}
	return nil
}

func (s *Student) GetAverageScore() float64 { return parseAverage(s.AverageScore) }

func parseAverage(s string) float64 {
	if s == "" || s == "0.0" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

type CreateMarkRequest struct {
	MarkTypeID             int    `json:"mark_type_id"`
	GroupSubgroupStudentID int    `json:"group_subgroup_student_id"`
	ScheduleDateID         string `json:"schedule_date_id"`
	QuarterPropertyID      int    `json:"quarter_property_id"`
	Mark                   int    `json:"mark"`
}

type DiaryCommentRequest struct {
	GroupSubgroupStudentID int    `json:"group_subgroup_student_id"`
	ScheduleDateID         string `json:"schedule_date_id"`
	QuarterPropertyID      int    `json:"quarter_property_id"`
	Comment                string `json:"comment"`
}

type FinalGrade struct {
	QuarterMarkID string `json:"quarterMarkId"`
	StudentID     int    `json:"studentId"`
	ShortName     string `json:"shortName"`
	MarkType      string `json:"markType"`
	QuarterName   string `json:"quarterName"`
}

type UpdateFinalGradeRequest struct {
	MarkID  string `json:"mark_id"`
	NewMark int    `json:"new_mark"`
}

type UpdateAssignmentRequest struct {
	ScheduleDateID    string `json:"schedule_date_id"`
	Topic             string `json:"topic"`
	HomeWork          string `json:"homeWork"`
	HomeWorkSnake     string `json:"home_work"`
	HomeWorkLower     string `json:"homework"`
	QuarterPropertyID int    `json:"quarter_property_id"`
}

type MyClassGroup struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type MyClassStudent struct {
	ID              int    `json:"id"`
	StudentID       int    `json:"studentId"`
	SchoolStudentID int    `json:"schoolStudentId"`
	UserID          int    `json:"userId"`
	LastName        string `json:"lastName"`
	FirstName       string `json:"firstName"`
	GroupID         int    `json:"groupId"`
	GroupName       string `json:"groupName"`
}

// DiarySignStudentID returns the journal-side ID, which the signature FK expects.
func (s MyClassStudent) DiarySignStudentID() int {
	if s.StudentID != 0 {
		return s.StudentID
	}
	if s.SchoolStudentID != 0 {
		return s.SchoolStudentID
	}
	return s.ID
}

// DiarySchoolStudentID returns the ID expected by the school_student_id query parameter.
func (s MyClassStudent) DiarySchoolStudentID() int {
	if s.SchoolStudentID != 0 {
		return s.SchoolStudentID
	}
	if s.ID != 0 {
		return s.ID
	}
	return s.StudentID
}

type DiaryBehaviorOption struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

type DiaryDay struct {
	Date     string `json:"date"`
	DayName  string `json:"dayName"`
	IsSunday bool   `json:"isSunday"`
	Signed   bool   `json:"signed"`
	Behavior string `json:"behavior"`
	Comment  string `json:"comment"`
}

type FinalGradeStudent struct {
	StudentID     int
	LastName      string
	FirstName     string
	MiddleName    string
	AverageScore  string
	QuarterMarks  [4]QuarterMark
	SemesterMarks [2]SemesterMark
	YearMark      *YearMark
}

func (f *FinalGradeStudent) GetAverageScore() float64 { return parseAverage(f.AverageScore) }

// ---------- Client ----------

type MuallimClient struct {
	httpClient *http.Client

	JWTToken     string
	RefreshToken string
	UserInfo     *UserInfo
	SchoolID     int
	Role         string
	RolePrefix   string
	Schools      []School

	tokenMu sync.Mutex
}

func NewMuallimClient() *MuallimClient {
	transport := &http.Transport{
		MaxIdleConns:          50,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &MuallimClient{httpClient: &http.Client{Transport: transport, Timeout: 30 * time.Second}}
}

func (c *MuallimClient) IsSchoolViewer() bool {
	return c.RolePrefix == "/director/v1" || c.RolePrefix == "/headteacher/v1"
}

func (c *MuallimClient) RoleDisplayName() string {
	switch c.Role {
	case "school-director", "director":
		return "Директор"
	case "head-teacher", "headteacher":
		return "Завуч"
	case "classroom-teacher":
		return "Классный руководитель"
	case "school-administrator", "school_admin":
		return "Администратор школы"
	default:
		return c.Role
	}
}

func (c *MuallimClient) buildURL(endpoint string, params map[string]string) string {
	u, _ := url.Parse(APIBase + c.RolePrefix + endpoint)
	q := u.Query()
	q.Set("school_id", strconv.Itoa(c.SchoolID))
	q.Set("lang", strconv.Itoa(LangRU))
	for k, v := range params {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (c *MuallimClient) currentToken() string {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	return c.JWTToken
}

func (c *MuallimClient) refreshIfStale(rejected string) error {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	if c.JWTToken != "" && c.JWTToken != rejected {
		return nil // another worker already refreshed
	}
	return c.refreshLocked()
}

func (c *MuallimClient) refreshLocked() error {
	if c.RefreshToken == "" {
		return fmt.Errorf("нет refresh-токена")
	}
	req, err := http.NewRequest(http.MethodGet, APIRefresh, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.RefreshToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ошибка обновления токена (%d): %s", resp.StatusCode, string(data))
	}
	var tokens struct {
		JWTToken     string `json:"jwt_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(data, &tokens); err != nil {
		return err
	}
	c.JWTToken = tokens.JWTToken
	if tokens.RefreshToken != "" {
		c.RefreshToken = tokens.RefreshToken
	}
	return nil
}

// RefreshJWT updates the access token on demand.
func (c *MuallimClient) RefreshJWT() error {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	return c.refreshLocked()
}

func truncateForError(body []byte, n int) string {
	if len(body) <= n {
		return string(body)
	}
	return string(body[:n]) + "...(truncated)"
}

func unwrapResponse(body []byte) []byte {
	trimmed := bytes.TrimLeft(body, " \t\r\n")
	if len(trimmed) > 0 && trimmed[0] == '[' {
		return body
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return body
	}
	keys := []string{"data", "result", "results", "items", "list", "groups", "classes", "students", "options", "days"}
	find := func(list []string) []byte {
		for _, k := range list {
			v, ok := obj[k]
			if !ok {
				continue
			}
			v = bytes.TrimLeft(v, " \t\r\n")
			if len(v) > 0 && v[0] == '[' {
				return v
			}
		}
		return nil
	}
	if found := find(keys); found != nil {
		return found
	}
	all := make([]string, 0, len(obj))
	for k := range obj {
		all = append(all, k)
	}
	if found := find(all); found != nil {
		return found
	}
	// Nested objects (e.g. {"data":{"items":[...]}}).
	for _, v := range obj {
		var nested map[string]json.RawMessage
		if json.Unmarshal(v, &nested) == nil {
			for _, nv := range nested {
				nv = bytes.TrimLeft(nv, " \t\r\n")
				if len(nv) > 0 && nv[0] == '[' {
					return nv
				}
			}
		}
	}
	return body
}

func (c *MuallimClient) doRequest(req *http.Request, body any) ([]byte, int, error) {
	var jsonData []byte
	if body != nil {
		var err error
		jsonData, err = json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
	}
	explicitAuth := req.Header.Get("Authorization") != ""
	retryAfter := ""

	send := func() ([]byte, int, string, error) {
		token := ""
		if !explicitAuth {
			token = c.currentToken()
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
		}
		if jsonData != nil {
			req.Body = io.NopCloser(bytes.NewReader(jsonData))
			req.GetBody = func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(jsonData)), nil
			}
			req.ContentLength = int64(len(jsonData))
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, 0, token, err
		}
		defer resp.Body.Close()
		retryAfter = resp.Header.Get("Retry-After")
		data, err := io.ReadAll(resp.Body)
		return data, resp.StatusCode, token, err
	}

	data, status, token, err := send()
	if err != nil {
		return nil, status, err
	}
	if (status == 401 || status == 403) && !explicitAuth && c.refreshIfStale(token) == nil {
		data, status, token, err = send()
		if err != nil {
			return nil, status, err
		}
	}
	if status == 429 && !explicitAuth {
		for attempt := 0; attempt < 3; attempt++ {
			wait := time.Duration(1<<attempt) * time.Second
			if secs, e := strconv.Atoi(strings.TrimSpace(retryAfter)); e == nil && secs > 0 {
				if secs > 10 {
					secs = 10
				}
				wait = time.Duration(secs) * time.Second
			}
			wait += time.Duration(rand.Int63n(int64(300 * time.Millisecond)))
			log.Printf("429 от сервера, повтор через %v (попытка %d/3)", wait.Round(time.Millisecond), attempt+1)
			time.Sleep(wait)
			data, status, token, err = send()
			if err != nil {
				return nil, status, err
			}
			if status != 429 {
				break
			}
		}
		if status == 429 {
			return nil, status, fmt.Errorf("сервер перегружен (код 429: слишком много запросов), попробуйте позже")
		}
	}
	if status >= 400 {
		return nil, status, fmt.Errorf("сервер вернул ошибку (код %d): %s", status, truncateForError(data, 500))
	}
	return data, status, nil
}

func (c *MuallimClient) request(method, endpoint string, params map[string]string, body any) ([]byte, int, error) {
	req, err := http.NewRequest(method, c.buildURL(endpoint, params), nil)
	if err != nil {
		return nil, 0, err
	}
	return c.doRequest(req, body)
}

func decodeArray[T any](data []byte) ([]T, error) {
	var result []T
	if err := json.Unmarshal(unwrapResponse(data), &result); err != nil {
		return nil, err
	}
	if result == nil {
		return []T{}, nil
	}
	return result, nil
}

// ---------- Authentication ----------

func (c *MuallimClient) Login(login, password string) error {
	body, err := json.Marshal(map[string]string{"login": login, "password": password})
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Post(APILogin, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ошибка входа (код %d): %s", resp.StatusCode, string(data))
	}
	var result LoginResponse
	if err := json.Unmarshal(data, &result); err != nil {
		return err
	}
	if result.StatusCode != 0 {
		return fmt.Errorf("ошибка авторизации (код %d)", result.StatusCode)
	}
	c.JWTToken, c.RefreshToken = result.JWTToken, result.RefreshToken
	c.UserInfo = &UserInfo{UID: result.UID, FirstName: result.FirstName, LastName: result.LastName}
	return nil
}

func (c *MuallimClient) FetchHeaderInfo() error {
	u, _ := url.Parse(APIHeaderInfo)
	q := u.Query()
	q.Set("lang", strconv.Itoa(LangRU))
	u.RawQuery = q.Encode()
	req, _ := http.NewRequest(http.MethodGet, u.String(), nil)
	data, _, err := c.doRequest(req, nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &c.Schools); err != nil {
		return err
	}
	return nil
}

func (c *MuallimClient) SelectSchool(schoolID int) error {
	for _, s := range c.Schools {
		if s.SchoolID == schoolID {
			c.SchoolID = schoolID
			c.Role = s.Name
			c.RolePrefix = RolePrefixMap[s.Name]
			if c.RolePrefix == "" {
				c.RolePrefix = "/teacher/v1"
			}
			return nil
		}
	}
	return fmt.Errorf("школа с ID %d не найдена", schoolID)
}

// ---------- Journal ----------

func (c *MuallimClient) GetJournalOptions() (*JournalOptions, error) {
	data, _, err := c.request(http.MethodOptions, "/journal", nil, nil)
	if err != nil {
		return nil, err
	}
	var options JournalOptions
	if err := json.Unmarshal(data, &options); err != nil {
		return nil, err
	}
	return &options, nil
}

func (c *MuallimClient) GetJournalDatesFull(groupID, subjectID, quarterID int) ([]QuarterDates, error) {
	return requestArray[QuarterDates](c, http.MethodGet, "/journal/dates", map[string]string{
		"group_id": strconv.Itoa(groupID), "subject_id": strconv.Itoa(subjectID),
		"quarter_property_id": strconv.Itoa(quarterID),
	}, nil)
}

func (c *MuallimClient) GetJournalDates(groupID, subjectID, quarterID int) ([]Day, error) {
	dates, err := c.GetJournalDatesFull(groupID, subjectID, quarterID)
	if err != nil || len(dates) == 0 {
		return []Day{}, err
	}
	return dates[0].Days, nil
}

func (c *MuallimClient) GetJournalStudents(groupID, subjectID, quarterID int) ([]Student, error) {
	return requestArray[Student](c, http.MethodGet, "/journal/students", map[string]string{
		"group_id": strconv.Itoa(groupID), "subject_id": strconv.Itoa(subjectID),
		"quarter_property_id": strconv.Itoa(quarterID),
	}, nil)
}

func requestArray[T any](c *MuallimClient, method, endpoint string, params map[string]string, body any) ([]T, error) {
	data, _, err := c.request(method, endpoint, params, body)
	if err != nil {
		return nil, err
	}
	return decodeArray[T](data)
}

func (c *MuallimClient) CreateMark(studentID int, dateID string, quarterID, mark int) error {
	markType := mark
	if mark == 0 {
		markType = 1
	}
	_, _, err := c.request(http.MethodPost, "/journal/10_point_mark/create", nil, CreateMarkRequest{
		MarkTypeID: markType, GroupSubgroupStudentID: studentID,
		ScheduleDateID: dateID, QuarterPropertyID: quarterID, Mark: mark,
	})
	return err
}

func (c *MuallimClient) DeleteMark(markID string) error {
	_, _, err := c.request(http.MethodPost, "/journal/mark/delete", map[string]string{"mark_id": markID}, nil)
	return err
}

func (c *MuallimClient) UpdateAssignment(scheduleDateID, topic, homeWork string, quarterPropertyID int) error {
	_, _, err := c.request(http.MethodPost, "/journal/assignment/update", nil, UpdateAssignmentRequest{
		ScheduleDateID: scheduleDateID, Topic: topic, HomeWork: homeWork,
		HomeWorkSnake: homeWork, HomeWorkLower: homeWork, QuarterPropertyID: quarterPropertyID,
	})
	return err
}

func (c *MuallimClient) CreateDiaryComment(studentID int, scheduleDateID string, quarterPropertyID int, comment string) error {
	_, _, err := c.request(http.MethodPost, "/journal/comment", nil, DiaryCommentRequest{
		GroupSubgroupStudentID: studentID, ScheduleDateID: scheduleDateID,
		QuarterPropertyID: quarterPropertyID, Comment: comment,
	})
	return err
}

// ---------- MyClass / diary ----------

func (c *MuallimClient) GetMyClassGroups() ([]MyClassGroup, error) {
	data, _, err := c.request(http.MethodOptions, "/myclass", nil, nil)
	if err != nil {
		return nil, err
	}
	groups, err := decodeArray[MyClassGroup](data)
	if err != nil {
		return nil, fmt.Errorf("не удалось разобрать список классов: %v (ответ сервера: %s)", err, truncateForError(data, 300))
	}
	return groups, nil
}

func (c *MuallimClient) GetMyClassStudents(groupID int) ([]MyClassStudent, error) {
	data, _, err := c.request(http.MethodGet, "/myclass/students", map[string]string{"group_id": strconv.Itoa(groupID)}, nil)
	if err != nil {
		return nil, err
	}
	students, err := decodeArray[MyClassStudent](data)
	if err != nil {
		return nil, fmt.Errorf("не удалось разобрать список учеников: %v (ответ сервера: %s)", err, truncateForError(data, 300))
	}
	return students, nil
}

func (c *MuallimClient) GetDiaryBehaviorOptions() ([]DiaryBehaviorOption, error) {
	data, _, err := c.request(http.MethodOptions, "/myclass/student/diary/signature", nil, nil)
	if err != nil {
		return nil, err
	}
	options, err := decodeArray[DiaryBehaviorOption](data)
	if err != nil {
		return nil, fmt.Errorf("не удалось разобрать вариант поведения: %v (ответ сервера: %s)", err, truncateForError(data, 300))
	}
	return options, nil
}

func (c *MuallimClient) GetDiaryData(groupID, studentID int, startDate, endDate string) ([]DiaryDay, error) {
	data, _, err := c.request(http.MethodGet, "/myclass/diary", map[string]string{
		"group_id": strconv.Itoa(groupID), "school_student_id": strconv.Itoa(studentID),
		"start_date": startDate, "end_date": endDate,
	}, nil)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return []DiaryDay{}, nil
	}
	days, err := decodeArray[DiaryDay](data)
	if err != nil {
		return nil, fmt.Errorf("не удалось разобрать дневник: %v (ответ сервера: %s)", err, truncateForError(data, 300))
	}
	return days, nil
}

func (c *MuallimClient) SignDiary(studentID, schoolStudentID, groupID, behaviorID int, startDate, endDate string) error {
	data, status, err := c.request(http.MethodPost, "/myclass/student/diary/signature", map[string]string{
		"student_id": strconv.Itoa(studentID), "school_student_id": strconv.Itoa(schoolStudentID),
		"group_id": strconv.Itoa(groupID), "behavior_id": strconv.Itoa(behaviorID),
		"start_date": startDate, "end_date": endDate,
	}, nil)
	log.Printf("[SignDiary] HTTP %d, body=%q", status, truncateForError(data, 500))
	if err != nil {
		return err
	}
	switch strings.TrimSpace(string(data)) {
	case "", "null", "{}", `{"data":null}`, `{"data":[]}`, "[]", "0":
		return fmt.Errorf("сервер вернул пустой ответ (подписи не созданы). HTTP %d, body: «%s»", status, truncateForError(data, 300))
	}
	return nil
}

// ---------- Final grades ----------

func (c *MuallimClient) GetFinalGradesStudents(groupID, curriculumPropertyID int) ([]Student, error) {
	data, _, err := c.request(http.MethodGet, "/journal/students/final", map[string]string{
		"group_id": strconv.Itoa(groupID), "curriculum_property_id": strconv.Itoa(curriculumPropertyID),
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("ошибка загрузки итоговых оценок (код): %v", err)
	}
	var students []Student
	if err := json.Unmarshal(data, &students); err != nil {
		return nil, fmt.Errorf("ошибка разбора ответа: %v (первые 200 символов: %s)", err, truncateForError(data, 200))
	}
	return students, nil
}

func (c *MuallimClient) GetFinalGradesAll(groupID, subjectID int, quarters []Quarter) ([]FinalGradeStudent, error) {
	if len(quarters) == 0 {
		return nil, fmt.Errorf("нет четвертей для загрузки итоговых оценок")
	}
	byID := map[int]*FinalGradeStudent{}
	var order []int
	var firstErr error
	failed := 0
	for qi, q := range quarters {
		students, err := c.GetJournalStudents(groupID, subjectID, q.ID)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			failed++
			continue
		}
		for _, s := range students {
			fg, ok := byID[s.StudentID]
			if !ok {
				fg = &FinalGradeStudent{StudentID: s.StudentID, LastName: s.LastName,
					FirstName: s.FirstName, MiddleName: s.MiddleName, AverageScore: s.AverageScore}
				byID[s.StudentID] = fg
				order = append(order, s.StudentID)
			}
			if qi < 4 && len(s.QuarterMarks) > 0 {
				fg.QuarterMarks[qi] = s.QuarterMarks[0]
			}
			if len(s.SemesterMarks) > 0 {
				if qi <= 1 {
					fg.SemesterMarks[0] = s.SemesterMarks[0]
				} else if len(s.SemesterMarks) > 1 {
					fg.SemesterMarks[1] = s.SemesterMarks[1]
				}
			}
			if fg.YearMark == nil {
				fg.YearMark = s.GetYearMark()
			}
		}
	}
	if failed == len(quarters) {
		return nil, firstErr
	}
	result := make([]FinalGradeStudent, 0, len(order))
	for _, id := range order {
		result = append(result, *byID[id])
	}
	return result, nil
}

func (c *MuallimClient) createFinalMark(endpoint, propertyKey string, studentID, propertyID, mark, subjectID, curriculumID int) error {
	body := map[string]any{
		"group_subgroup_student_id": studentID,
		propertyKey:                 propertyID,
		"mark":                      mark,
		"mark_id":                   mark,
		"subject_id":                subjectID,
		"curriculum_property_id":    curriculumID,
	}
	_, _, err := c.request(http.MethodPost, endpoint, nil, body)
	return err
}

func (c *MuallimClient) CreateQuarterMark(studentID, quarterPropertyID, mark, subjectID, curriculumPropertyID int) error {
	return c.createFinalMark("/journal/10_point_quarter_mark/create", "quarter_property_id", studentID, quarterPropertyID, mark, subjectID, curriculumPropertyID)
}

func (c *MuallimClient) CreateSemesterMark(studentID, semesterPropertyID, mark, subjectID, curriculumPropertyID int) error {
	return c.createFinalMark("/journal/10_point_semester/create", "semester_property_id", studentID, semesterPropertyID, mark, subjectID, curriculumPropertyID)
}

func (c *MuallimClient) CreateYearMark(studentID, yearPropertyID, mark, subjectID, curriculumPropertyID int) error {
	return c.createFinalMark("/journal/10_point_year/create", "year_property_id", studentID, yearPropertyID, mark, subjectID, curriculumPropertyID)
}

func (c *MuallimClient) UpdateFinalGrade(markID string, newMark int) error {
	_, _, err := c.request(http.MethodPost, "/journal/quarter_mark/update", nil, UpdateFinalGradeRequest{MarkID: markID, NewMark: newMark})
	return err
}

func (c *MuallimClient) DeleteFinalGrade(markID string) error {
	_, _, err := c.request(http.MethodPost, "/journal/quarter_mark/delete", map[string]string{"mark_id": markID}, nil)
	return err
}
