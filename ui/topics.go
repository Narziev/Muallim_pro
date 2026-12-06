package ui

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/4codegit/MUALLIM_PRO/client"
)

// TopicsTab — вкладка «Темы и ДЗ»: загружает даты за год по всем четвертям
// и позволяет разом записать темы/ДЗ циклической выдачей по спискам.
type TopicsTab struct {
	c    Controller
	f    *filters
	root *fyne.Container

	topics   *widget.Entry
	homework *widget.Entry
	preview  *fyne.Container
	saveBtn  *widget.Button
	status   *widget.Label

	dates  []client.Day
	qIDs   []int          // quarter_property_id для каждой даты
	qNames map[int]string // ID четверти -> название

	loadSeq int64
	saving  int32
}

func NewTopicsTab(c Controller) *TopicsTab {
	t := &TopicsTab{c: c, status: widget.NewLabel("Выберите класс и предмет")}

	t.topics = widget.NewMultiLineEntry()
	t.topics.SetPlaceHolder("Введите темы по строкам...")
	t.topics.SetMinRowsVisible(8)
	t.homework = widget.NewMultiLineEntry()
	t.homework.SetPlaceHolder("Введите ДЗ по строкам...")
	t.homework.SetMinRowsVisible(8)
	t.preview = container.NewVBox(widget.NewLabel("(нет дат)"))
	t.saveBtn = widget.NewButton("Сохранить темы и ДЗ за год", t.onSave)
	t.saveBtn.Disable()

	onChanged := func() {
		if t.f.ready() {
			go t.loadData()
		}
	}
	t.f = newFilters(c, false, onChanged)
	// newFilters уже повесил onChanged на свои селекты — переопределяем,
	// чтобы обновлять внутреннее состояние фильтров и чистить даты.
	t.f.classSel.OnChanged = func(name string) {
		fyne.Do(func() {
			t.dates, t.qIDs, t.qNames = nil, nil, nil
			t.saveBtn.Disable()
			t.updatePreview()
		})
		t.f.selectClass(name) // смена класса дёргает subjectSel -> onChanged
	}
	t.f.subjectSel.OnChanged = func(name string) {
		t.f.selectSubject(name)
		onChanged()
	}

	left := container.NewVBox(
		widget.NewLabel("Темы:"), t.topics,
		widget.NewLabel("ДЗ:"), t.homework,
	)
	previewPane := container.NewBorder(
		widget.NewLabel("Предпросмотр:"), nil, nil, nil,
		container.NewScroll(t.preview),
	)
	t.root = container.NewVBox(
		t.f.container(),
		container.NewHSplit(left, previewPane),
		t.saveBtn,
		t.status,
	)
	return t
}

func (t *TopicsTab) Container() fyne.CanvasObject { return t.root }

func (t *TopicsTab) Refresh() {
	if t.f.ready() {
		go t.loadData()
		return
	}
	fyne.Do(func() {
		t.dates, t.qIDs, t.qNames = nil, nil, nil
		t.saveBtn.Disable()
		t.updatePreview()
	})
}

// updatePreview меняет только содержимое блока предпросмотра.
func (t *TopicsTab) updatePreview() {
	var b strings.Builder
	if len(t.dates) == 0 {
		b.WriteString("(нет дат)")
	}
	for i, d := range t.dates {
		if i > 0 {
			b.WriteByte('\n')
		}
		qname := "—"
		if i < len(t.qIDs) {
			if n := t.qNames[t.qIDs[i]]; n != "" {
				qname = n
			}
		}
		fmt.Fprintf(&b, "%d. %s — %s\n", i+1, strings.ReplaceAll(formatWeekday(d), "\n", " "), qname)
		topic, hw := d.Topic, d.HomeWork
		if topic == "" {
			topic = "(пусто)"
		}
		if hw == "" {
			hw = "(пусто)"
		}
		fmt.Fprintf(&b, "   Тема: %s\n   ДЗ: %s", topic, hw)
	}
	t.preview.Objects = []fyne.CanvasObject{widget.NewLabel(b.String())}
	t.preview.Refresh()
}

func (t *TopicsTab) loadData() {
	var groupID, subjectID int
	var quarters []client.Quarter
	fyne.DoAndWait(func() {
		if t.f == nil || !t.f.ready() || t.f.group == nil {
			return
		}
		groupID, subjectID, _, _ = t.f.ids()
		quarters = append([]client.Quarter(nil), t.f.group.Quarters...)
	})
	if len(quarters) == 0 {
		return
	}
	seq := atomic.AddInt64(&t.loadSeq, 1)
	cl := t.c.GetClient()

	type qResult struct {
		idx  int
		days []client.Day
		err  error
	}
	results := make(chan qResult, len(quarters))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, q := range quarters {
		wg.Add(1)
		go func(i int, q client.Quarter) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			days, err := cl.GetJournalDates(groupID, subjectID, q.ID)
			results <- qResult{i, days, err}
		}(i, q)
	}
	wg.Wait()
	close(results)

	byQ := make([][]client.Day, len(quarters))
	errs := make([]error, len(quarters))
	for r := range results {
		byQ[r.idx], errs[r.idx] = r.days, r.err
	}
	var firstErr error
	for _, err := range errs {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	type entry struct {
		day client.Day
		qid int
	}
	entries := make([]entry, 0)
	for i, days := range byQ {
		for _, d := range days {
			entries = append(entries, entry{d, quarters[i].ID})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].day.AssignmentDate < entries[j].day.AssignmentDate
	})
	dates := make([]client.Day, 0, len(entries))
	qIDs := make([]int, 0, len(entries))
	for _, e := range entries {
		dates, qIDs = append(dates, e.day), append(qIDs, e.qid)
	}
	names := make(map[int]string, len(quarters))
	for _, q := range quarters {
		names[q.ID] = q.Name
	}

	fyne.Do(func() {
		if seq != atomic.LoadInt64(&t.loadSeq) { // устаревший результат
			return
		}
		t.dates, t.qIDs, t.qNames = dates, qIDs, names
		t.status.SetText(fmt.Sprintf("Загружено: %d дат за год", len(dates)))
		t.updatePreview()
		if len(dates) > 0 {
			t.saveBtn.Enable()
		} else {
			t.saveBtn.Disable()
		}
		if firstErr != nil {
			dialog.ShowError(firstErr, t.c.GetWindow())
		}
	})
}

func (t *TopicsTab) onSave() {
	if !atomic.CompareAndSwapInt32(&t.saving, 0, 1) {
		dialog.ShowInformation("Внимание", "Сохранение уже выполняется", t.c.GetWindow())
		return
	}
	win := t.c.GetWindow()
	if len(t.dates) == 0 {
		atomic.StoreInt32(&t.saving, 0)
		dialog.ShowInformation("Внимание", "Сначала загрузите данные", win)
		return
	}
	topics, homework := splitLines(t.topics.Text), splitLines(t.homework.Text)
	if len(topics) == 0 && len(homework) == 0 {
		atomic.StoreInt32(&t.saving, 0)
		dialog.ShowInformation("Внимание", "Введите хотя бы одну тему или ДЗ", win)
		return
	}
	msg := fmt.Sprintf("Даты: %d. Строк тем: %d, ДЗ: %d.\n\n⚠️ Существующие темы и ДЗ будут ПЕРЕЗАПИСАНЫ.\nПараллельных запросов: 4",
		len(t.dates), len(topics), len(homework))
	dialog.ShowConfirm("Сохранить темы и ДЗ за год", msg, func(ok bool) {
		if !ok {
			atomic.StoreInt32(&t.saving, 0)
			return
		}
		go t.executeSave(topics, homework)
	}, win)
}

func (t *TopicsTab) executeSave(topics, homework []string) {
	defer atomic.StoreInt32(&t.saving, 0)

	var dates []client.Day
	var qIDs []int
	fyne.DoAndWait(func() {
		dates = append([]client.Day(nil), t.dates...)
		qIDs = append([]int(nil), t.qIDs...)
	})

	at := func(lines []string, i int) string {
		if len(lines) == 0 {
			return ""
		}
		return lines[i%len(lines)]
	}
	type job struct {
		dateID, topic, hw string
		qid               int
	}
	jobs := make([]job, 0, len(dates))
	for i, d := range dates {
		topic, hw := at(topics, i), at(homework, i)
		if topic == "" && hw == "" {
			continue
		}
		jobs = append(jobs, job{d.AssignmentDateID, topic, hw, qIDs[i]})
	}
	total := len(jobs)

	var okCount, failCount int64
	var firstErr error
	var errMu sync.Mutex
	doneCh := make(chan struct{})
	fyne.Do(func() {
		t.status.SetText(fmt.Sprintf("Сохранение: ✓ 0 / ✗ 0 из %d", total))
	})

	ticker := time.NewTicker(200 * time.Millisecond)
	tickerStopped := make(chan struct{})
	go func() {
		defer close(tickerStopped)
		for {
			select {
			case <-ticker.C:
				ok, bad := atomic.LoadInt64(&okCount), atomic.LoadInt64(&failCount)
				fyne.Do(func() {
					t.status.SetText(fmt.Sprintf("Сохранение: ✓ %d / ✗ %d из %d", ok, bad, total))
				})
			case <-doneCh:
				ticker.Stop()
				return
			}
		}
	}()

	work := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range work {
				err := t.c.GetClient().UpdateAssignment(j.dateID, j.topic, j.hw, j.qid)
				if err != nil {
					atomic.AddInt64(&failCount, 1)
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
				} else {
					atomic.AddInt64(&okCount, 1)
				}
			}
		}()
	}
	for _, j := range jobs {
		work <- j
	}
	close(work)
	wg.Wait()
	close(doneCh)
	<-tickerStopped

	msg := fmt.Sprintf("Готово: ✓ %d / ✗ %d из %d дат", atomic.LoadInt64(&okCount), atomic.LoadInt64(&failCount), total)
	if firstErr != nil {
		msg += ". Ошибка: " + firstErr.Error()
	}
	fyne.Do(func() { t.status.SetText(msg) })
	go t.loadData()
}
