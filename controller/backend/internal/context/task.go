package context

import (
	cctx "context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Alonza0314/it-system/controller/backend/constant"
	"github.com/Alonza0314/it-system/controller/backend/internal/notify"
	"github.com/Alonza0314/it-system/controller/backend/logger"
	"github.com/Alonza0314/it-system/controller/backend/model"
)

var (
	// ErrTaskNotFound means no queue holds a task with the given id.
	ErrTaskNotFound = errors.New("task not found")
	// ErrTaskFinished means the task is already in the history.
	ErrTaskFinished = errors.New("task already finished")
	// ErrTaskNotOngoing means a runner reported output for a task that is not
	// running any more: it was canceled, or lost when the controller restarted.
	ErrTaskNotOngoing = errors.New("task is not running")
	// ErrInvalidTestName means a test name cannot be the name of a log file in
	// the task's log directory.
	ErrInvalidTestName = errors.New("invalid test name")
)

// checkTestName makes sure that testName is a single file name, so that its
// log file, <testName>.log, stays in the task's log directory.
func checkTestName(testName string) error {
	if testName == "" || testName == "." || testName == ".." || strings.ContainsAny(testName, "/\\\x00") {
		return fmt.Errorf("%w: %q", ErrInvalidTestName, testName)
	}

	return nil
}

type taskIdGenerator struct {
	dbContext *bboltDbContext
}

func newTaskIdGenerator(dbCtx *bboltDbContext) *taskIdGenerator {
	return &taskIdGenerator{
		dbContext: dbCtx,
	}
}

func (gen *taskIdGenerator) uint64ToBytes(id uint64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, id)

	return b
}

func (gen *taskIdGenerator) bytesToUint64(b []byte) uint64 {
	return binary.BigEndian.Uint64(b)
}

func (gen *taskIdGenerator) assignId() (uint64, error) {
	exist, err := gen.dbContext.Exists([]byte(constant.BUCKET_TASK_ID), []byte("currentId"))
	if err != nil {
		return 0, err
	}

	if !exist {
		if err := gen.dbContext.Save([]byte(constant.BUCKET_TASK_ID), []byte("currentId"), gen.uint64ToBytes(1)); err != nil {
			return 0, err
		}
		return 1, nil
	}

	currentIdBytes, err := gen.dbContext.Load([]byte(constant.BUCKET_TASK_ID), []byte("currentId"))
	if err != nil {
		return 0, err
	}

	assignedId := gen.bytesToUint64(currentIdBytes) + 1
	if err := gen.dbContext.Save([]byte(constant.BUCKET_TASK_ID), []byte("currentId"), gen.uint64ToBytes(assignedId)); err != nil {
		return 0, err
	}

	return assignedId, nil
}

type pipeline struct {
	name   string
	script string
	status string
}

func (p *pipeline) Name() string {
	return p.name
}

func (p *pipeline) Status() string {
	return p.status
}

func (p *pipeline) Script() string {
	return p.script
}

type nfPr struct {
	nfName string
	pr     int
}

func (p *nfPr) NFName() string {
	return p.nfName
}

func (p *nfPr) PR() int {
	return p.pr
}

type task struct {
	id         uint64
	username   string
	status     string
	createTime int64
	runner     string // the runner that took the task; empty while it is pending
	// selectedRunner is the only runner that may take the task; empty: any
	selectedRunner string
	pipelines      []pipeline
	nfPrList       []nfPr
}

func newTask(id uint64, username string, createTime int64, selectedRunner string, pipelines []pipeline, nfPrList []nfPr) *task {
	return &task{
		id:             id,
		username:       username,
		status:         constant.TASK_STATUS_PENDING,
		createTime:     createTime,
		selectedRunner: selectedRunner,
		pipelines:      pipelines,
		nfPrList:       nfPrList,
	}
}

func (t *task) ID() uint64 {
	return t.id
}

func (t *task) Username() string {
	return t.username
}

func (t *task) Status() string {
	return t.status
}

func (t *task) CreateTime() int64 {
	return t.createTime
}

func (t *task) Runner() string {
	return t.runner
}

func (t *task) SelectedRunner() string {
	return t.selectedRunner
}

// canRunOn reports whether runner may take the task.
func (t *task) canRunOn(runner string) bool {
	return t.selectedRunner == "" || t.selectedRunner == runner
}

func (t *task) Tests() []model.Test {
	tests := make([]model.Test, len(t.pipelines))
	for i, pipeline := range t.pipelines {
		tests[i].Name, tests[i].Script = pipeline.name, pipeline.script
	}

	return tests
}

func (t *task) Pipelines() []pipeline {
	return t.pipelines
}

func (t *task) NFPrList() []nfPr {
	return t.nfPrList
}

func (t *task) copy() task {
	pipelineCopy := make([]pipeline, len(t.pipelines))
	copy(pipelineCopy, t.pipelines)

	nfPrListCopy := make([]nfPr, len(t.nfPrList))
	copy(nfPrListCopy, t.nfPrList)

	return task{
		id:             t.id,
		username:       t.username,
		status:         t.status,
		createTime:     t.createTime,
		runner:         t.runner,
		selectedRunner: t.selectedRunner,
		pipelines:      pipelineCopy,
		nfPrList:       nfPrListCopy,
	}
}

func (t *task) getLogDir(logPath string) string {
	return fmt.Sprintf("%s/%d", logPath, t.id)
}

func (t *task) toDto() TaskDto {
	pipelines := make([]PipelineDto, len(t.pipelines))
	for i, p := range t.pipelines {
		pipelines[i] = PipelineDto{
			Name:   p.name,
			Status: p.status,
		}
	}

	nfPrList := make([]NfPrDto, len(t.nfPrList))
	for i, nfPr := range t.nfPrList {
		nfPrList[i] = NfPrDto{
			NfName: nfPr.nfName,
			Pr:     nfPr.pr,
		}
	}

	return TaskDto{
		Id:             t.id,
		Username:       t.username,
		Status:         t.status,
		CreateTime:     t.createTime,
		Runner:         t.runner,
		SelectedRunner: t.selectedRunner,
		Pipelines:      pipelines,
		NfPrList:       nfPrList,
	}
}

func (t *task) revertDto(dto TaskDto) {
	t.id = dto.Id
	t.username = dto.Username
	t.status = dto.Status
	t.createTime = dto.CreateTime
	t.runner = dto.Runner
	t.selectedRunner = dto.SelectedRunner
	t.pipelines = make([]pipeline, len(dto.Pipelines))
	for i, p := range dto.Pipelines {
		t.pipelines[i] = pipeline{
			name:   p.Name,
			status: p.Status,
		}
	}
	t.nfPrList = make([]nfPr, len(dto.NfPrList))
	for i, nfPrDto := range dto.NfPrList {
		t.nfPrList[i] = nfPr{
			nfName: nfPrDto.NfName,
			pr:     nfPrDto.Pr,
		}
	}
}

type taskQueue []*task

func newTaskQueue() taskQueue {
	return make([]*task, 0)
}

func (q *taskQueue) copy() []task {
	tasks := make([]task, len(*q))
	for i, t := range *q {
		tasks[i] = t.copy()
	}

	return tasks
}

func (q *taskQueue) Push(t *task) {
	*q = append(*q, t)
}

func (q *taskQueue) Pop() *task {
	if len(*q) == 0 {
		return nil
	}

	t := (*q)[0]
	*q = (*q)[1:]

	return t
}

// PopFirst removes and returns the first task that match accepts, or nil.
func (q *taskQueue) PopFirst(match func(*task) bool) *task {
	for i, t := range *q {
		if match(t) {
			*q = append((*q)[:i], (*q)[i+1:]...)
			return t
		}
	}

	return nil
}

func (q *taskQueue) RemoveById(id uint64) {
	for i, t := range *q {
		if t.id == id {
			*q = append((*q)[:i], (*q)[i+1:]...)
			return
		}
	}
}

func (q *taskQueue) FindById(id uint64) *task {
	for _, t := range *q {
		if t.id == id {
			return t
		}
	}

	return nil
}

type taskContext struct {
	pendingQueue taskQueue
	ongoingQueue taskQueue
	historyQueue taskQueue

	pendingQueueLock sync.RWMutex
	ongoingQueueLock sync.RWMutex
	historyQueueLock sync.RWMutex

	maxHistoryLength int

	taskIdGenerator *taskIdGenerator

	dbContext *bboltDbContext

	logPath string

	discordEnabled    bool
	discordWebhookURL string

	*logger.BackendLogger

	flushTimer  time.Duration
	flushCtx    cctx.Context
	flushCancel cctx.CancelFunc
}

func newTaskContext(logPath string, maxHistoryLength int, dbCtx *bboltDbContext, discordEnabled bool, discordWebhookURL string, flushTimer time.Duration, logger *logger.BackendLogger) *taskContext {
	tCtx := &taskContext{
		pendingQueue: newTaskQueue(),
		ongoingQueue: newTaskQueue(),
		historyQueue: newTaskQueue(),

		pendingQueueLock: sync.RWMutex{},
		ongoingQueueLock: sync.RWMutex{},
		historyQueueLock: sync.RWMutex{},

		maxHistoryLength: maxHistoryLength,

		taskIdGenerator: newTaskIdGenerator(dbCtx),

		dbContext: dbCtx,

		logPath: logPath,

		discordEnabled:    discordEnabled,
		discordWebhookURL: discordWebhookURL,

		BackendLogger: logger,

		flushTimer: flushTimer,
	}

	if err := os.MkdirAll(logPath, 0755); err != nil {
		panic(fmt.Sprintf("Failed to create log directory: %v", err))
	}

	historyTasksRaw, err := dbCtx.LoadAll([]byte(constant.BUCKET_HISTORY))
	if err != nil {
		panic(fmt.Sprintf("Failed to load history tasks from DB: %v", err))
	}

	for _, raw := range historyTasksRaw {
		var dto TaskDto
		if err := json.Unmarshal(raw, &dto); err != nil {
			panic(fmt.Sprintf("Failed to unmarshal history task with key %s: %v\n", raw, err))
		}
		var t task
		t.revertDto(dto)
		tCtx.historyQueue.Push(&t)
	}

	sort.Slice(tCtx.historyQueue, func(i, j int) bool {
		return tCtx.historyQueue[i].id < tCtx.historyQueue[j].id
	})

	tCtx.flushCtx, tCtx.flushCancel = cctx.WithCancel(cctx.Background())
	tCtx.startHistoryFlushLoop()

	return tCtx
}

func (ctx *taskContext) startHistoryFlushLoop() {
	go func() {
		ticker := time.NewTicker(ctx.flushTimer)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.flushCtx.Done():
				return
			case <-ticker.C:
				if err := ctx.flushHistoryToDB(); err != nil {
					ctx.CtxLog.Errorf("failed to flush history to DB: %v", err)
				}
			}
		}
	}()
}

func (ctx *taskContext) flushHistoryToDB() error {
	ctx.historyQueueLock.RLock()
	defer ctx.historyQueueLock.RUnlock()

	if err := ctx.dbContext.RemoveAll([]byte(constant.BUCKET_HISTORY)); err != nil {
		return fmt.Errorf("failed to clear history tasks from DB: %v", err)
	}

	for _, t := range ctx.historyQueue {
		raw, err := json.Marshal(t.toDto())
		if err != nil {
			return fmt.Errorf("failed to marshal history task: %v", err)
		}
		if err := ctx.dbContext.Save([]byte(constant.BUCKET_HISTORY), []byte(fmt.Sprintf("%d", t.ID())), raw); err != nil {
			return fmt.Errorf("failed to save history task to DB: %v", err)
		}
	}

	return nil
}

func releaseTaskContext(ctx *taskContext) error {
	if ctx.flushCancel != nil {
		ctx.flushCancel()
	}

	return ctx.flushHistoryToDB()
}

func (ctx *taskContext) getPendingQueue() []task {
	ctx.pendingQueueLock.RLock()
	defer ctx.pendingQueueLock.RUnlock()

	return ctx.pendingQueue.copy()
}

func (ctx *taskContext) getOngoingQueue() []task {
	ctx.ongoingQueueLock.RLock()
	defer ctx.ongoingQueueLock.RUnlock()

	return ctx.ongoingQueue.copy()
}

func (ctx *taskContext) getHistoryQueue() []task {
	ctx.historyQueueLock.RLock()
	defer ctx.historyQueueLock.RUnlock()

	return ctx.historyQueue.copy()
}

func (ctx *taskContext) getTaskById(id uint64) (*task, error) {
	ctx.pendingQueueLock.RLock()
	defer ctx.pendingQueueLock.RUnlock()

	for _, t := range ctx.pendingQueue {
		if t.ID() == id {
			copy := t.copy()
			return &copy, nil
		}
	}

	ctx.ongoingQueueLock.RLock()
	defer ctx.ongoingQueueLock.RUnlock()

	for _, t := range ctx.ongoingQueue {
		if t.ID() == id {
			copy := t.copy()
			return &copy, nil
		}
	}

	ctx.historyQueueLock.RLock()
	defer ctx.historyQueueLock.RUnlock()

	for _, t := range ctx.historyQueue {
		if t.ID() == id {
			copy := t.copy()
			return &copy, nil
		}
	}

	return nil, fmt.Errorf("task with id %d not found", id)
}

func (ctx *taskContext) createTask(username string, createTime int64, selectedRunner string, tests []pipeline, nfPrList []nfPr) error {
	id, err := ctx.taskIdGenerator.assignId()
	if err != nil {
		return err
	}

	task := newTask(id, username, createTime, selectedRunner, tests, nfPrList)

	ctx.pendingQueueLock.Lock()
	defer ctx.pendingQueueLock.Unlock()

	ctx.pendingQueue.Push(task)

	return nil
}

// getFirstPendingTaskAndMoveToOngoing gives runner the first pending task it
// may run, and moves the task to the ongoing queue. Tasks that chose another
// runner are skipped and keep their place in the queue.
func (ctx *taskContext) getFirstPendingTaskAndMoveToOngoing(runner string) (*task, error) {
	ctx.pendingQueueLock.Lock()
	defer ctx.pendingQueueLock.Unlock()

	task := ctx.pendingQueue.PopFirst(func(t *task) bool { return t.canRunOn(runner) })
	if task == nil {
		return nil, nil
	}

	task.status = constant.TASK_STATUS_RUNNING
	task.runner = runner

	ctx.ongoingQueueLock.Lock()
	defer ctx.ongoingQueueLock.Unlock()

	ctx.ongoingQueue.Push(task)

	return task, nil
}

// cancelTask drops a pending task, or moves a running task to the history as
// canceled. It reports whether the task was running, so the caller can release
// the runner. The runner itself learns about it from TASK_CANCELED_HEADER the
// next time it reports output.
func (ctx *taskContext) cancelTask(id uint64) (bool, error) {
	ctx.pendingQueueLock.Lock()
	defer ctx.pendingQueueLock.Unlock()

	if ctx.pendingQueue.FindById(id) != nil {
		ctx.pendingQueue.RemoveById(id)
		return false, nil
	}

	ctx.ongoingQueueLock.Lock()
	defer ctx.ongoingQueueLock.Unlock()

	task := ctx.ongoingQueue.FindById(id)
	if task == nil {
		ctx.historyQueueLock.RLock()
		finished := ctx.historyQueue.FindById(id) != nil
		ctx.historyQueueLock.RUnlock()

		if finished {
			return false, fmt.Errorf("task %d: %w", id, ErrTaskFinished)
		}
		return false, fmt.Errorf("task %d: %w", id, ErrTaskNotFound)
	}

	ctx.ongoingQueue.RemoveById(id)
	task.markCanceled()

	return true, ctx.pushHistory(task)
}

// moveOngoingTaskToHistory finds and removes the task under one lock, so a
// task canceled at the same moment cannot end up in the history twice.
func (ctx *taskContext) moveOngoingTaskToHistory(id uint64) error {
	ctx.ongoingQueueLock.Lock()
	defer ctx.ongoingQueueLock.Unlock()

	task := ctx.ongoingQueue.FindById(id)
	if task == nil {
		return fmt.Errorf("task %d: %w", id, ErrTaskNotOngoing)
	}

	ctx.ongoingQueue.RemoveById(id)
	task.setFinalStatus()

	return ctx.pushHistory(task)
}

// markCanceled keeps the result of the steps that already finished and marks
// the rest as canceled.
func (t *task) markCanceled() {
	t.status = constant.TASK_STATUS_CANCELED

	for i := range t.pipelines {
		switch t.pipelines[i].status {
		case constant.TASK_STATUS_SUCCESS, constant.TASK_STATUS_FAILED, constant.TASK_STATUS_TIMEOUT:
		default:
			t.pipelines[i].status = constant.TASK_STATUS_CANCELED
		}
	}
}

// setFinalStatus sets the status of a finished task from its steps. A cleanup
// that ran and failed does not count: the task keeps the result of its tests,
// and the cleanup step keeps its own status and log. A cleanup that never
// reported still fails the task.
func (t *task) setFinalStatus() {
	t.status = constant.TASK_STATUS_SUCCESS

	for _, p := range t.pipelines {
		if p.name == constant.TESTCASE_CLEANUP && (p.status == constant.TASK_STATUS_FAILED || p.status == constant.TASK_STATUS_TIMEOUT) {
			continue
		}
		if p.status == constant.TASK_STATUS_FAILED {
			t.status = constant.TASK_STATUS_FAILED
			return
		}
		if p.status == constant.TASK_STATUS_TIMEOUT {
			t.status = constant.TASK_STATUS_TIMEOUT
			continue
		}
		if p.status != constant.TASK_STATUS_SUCCESS {
			t.status = constant.TASK_STATUS_FAILED
			return
		}
	}
}

func (ctx *taskContext) pushHistory(task *task) error {
	ctx.historyQueueLock.Lock()
	defer ctx.historyQueueLock.Unlock()

	if len(ctx.historyQueue) >= ctx.maxHistoryLength {
		rTask := ctx.historyQueue.Pop()
		if rTask != nil {
			if err := os.RemoveAll(rTask.getLogDir(ctx.logPath)); err != nil {
				return fmt.Errorf("failed to remove log directory for task %d: %v", rTask.ID(), err)
			}
		}
	}

	ctx.historyQueue.Push(task)
	sort.Slice(ctx.historyQueue, func(i, j int) bool {
		return ctx.historyQueue[i].id < ctx.historyQueue[j].id
	})

	if ctx.discordEnabled && ctx.discordWebhookURL != "" {
		pipelines := make([]notify.PipelineResult, len(task.pipelines))
		for i, p := range task.pipelines {
			pipelines[i] = notify.PipelineResult{Name: p.name, Status: p.status}
		}
		nfPrList := make([]notify.NfPrResult, len(task.nfPrList))
		for i, nfPr := range task.nfPrList {
			nfPrList[i] = notify.NfPrResult{NfName: nfPr.nfName, PR: nfPr.pr}
		}
		go func(taskID uint64, username, status, runner string) {
			userDiscordId, err := ctx.dbContext.Load([]byte(constant.BUCKET_DISCORD_ID), []byte(username))
			if err != nil {
				ctx.DcrLog.Warnf("failed to load discord user ID for username %s: %v", username, err)
				userDiscordId = []byte(username)
			}

			if err := notify.SendTaskNotification(ctx.discordWebhookURL, taskID, username, string(userDiscordId), status, runner, pipelines, nfPrList); err != nil {
				if ctx.DcrLog != nil {
					ctx.DcrLog.Errorf("failed to send discord notification for task %d: %v", taskID, err)
				}
				ctx.DcrLog.Debugf("send discord notification for task: %d", taskID)
			}
		}(task.id, task.username, task.status, task.runner)
	}

	return nil
}

func (ctx *taskContext) writeLogToFile(id uint64, testName string, success bool, status string, log *string) error {
	if err := checkTestName(testName); err != nil {
		return err
	}

	ctx.ongoingQueueLock.Lock()
	defer ctx.ongoingQueueLock.Unlock()

	task := ctx.ongoingQueue.FindById(id)
	if task != nil {
		pipelineStatus := normalizePipelineStatus(success, status)
		for i, t := range task.pipelines {
			if t.name == testName {
				task.pipelines[i].status = pipelineStatus
				break
			}
		}
	}

	if task == nil {
		return fmt.Errorf("task %d: %w", id, ErrTaskNotOngoing)
	}

	logDir := task.getLogDir(ctx.logPath)
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return fmt.Errorf("failed to create log directory for task %d: %v", id, err)
	}

	logFilePath := fmt.Sprintf("%s/%s.log", logDir, testName)
	f, err := os.Create(logFilePath)
	if err != nil {
		return fmt.Errorf("failed to create log file for task %d: %v", id, err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			panic(fmt.Sprintf("Failed to close log file for task %d: %v", id, err))
		}
	}()

	if _, err := f.WriteString(*log); err != nil {
		return fmt.Errorf("failed to write log to file for task %d: %v", id, err)
	}

	return nil
}

func normalizePipelineStatus(success bool, status string) string {
	// Prefer the explicit status when it is one of the known values. This lets
	// the runner report timeout separately from failed, without trusting unknown
	// request strings and storing invalid pipeline states.
	switch strings.ToLower(status) {
	case constant.TASK_STATUS_SUCCESS:
		return constant.TASK_STATUS_SUCCESS
	case constant.TASK_STATUS_FAILED:
		return constant.TASK_STATUS_FAILED
	case constant.TASK_STATUS_TIMEOUT:
		return constant.TASK_STATUS_TIMEOUT
	}

	// Fall back to the legacy success flag for older runners or requests that do
	// not provide a valid status field.
	if success {
		return constant.TASK_STATUS_SUCCESS
	}
	return constant.TASK_STATUS_FAILED
}

func (ctx *taskContext) deleteHistory() error {
	ctx.historyQueueLock.Lock()
	defer ctx.historyQueueLock.Unlock()

	for _, t := range ctx.historyQueue {
		if err := os.RemoveAll(t.getLogDir(ctx.logPath)); err != nil {
			return fmt.Errorf("failed to remove log directory for task %d: %v", t.ID(), err)
		}
	}

	ctx.historyQueue = newTaskQueue()

	return nil
}

func (ctx *taskContext) getTestLog(id uint64, testName string) (string, error) {
	if err := checkTestName(testName); err != nil {
		return "", err
	}
	logFilePath := fmt.Sprintf("%s/%d/%s.log", ctx.logPath, id, testName)

	logs, err := os.ReadFile(logFilePath)
	if err != nil {
		return "", fmt.Errorf("failed to read log file for task %d and test %s: %v", id, testName, err)
	}

	return string(logs), nil
}
