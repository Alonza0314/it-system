package processor

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/Alonza0314/it-system/controller/backend/constant"
	"github.com/Alonza0314/it-system/controller/backend/internal/context"
	"github.com/Alonza0314/it-system/controller/backend/model"

	"github.com/free-ran-ue/util"
)

func (p *Processor) RegisterRunner(req *model.RequestRegisterRunner) (*model.ResponseRegisterRunner, *model.ErrorDetail) {
	if p.itContext.RunnerExists(req.Name) {
		return nil, &model.ErrorDetail{
			HttpStatus: http.StatusConflict,
			Detail:     "Runner with the same name already exists",
		}
	}

	registrationID, err := newRegistrationID()
	if err != nil {
		return nil, &model.ErrorDetail{
			HttpStatus: http.StatusInternalServerError,
			Detail:     fmt.Sprintf("Failed to create registration id: %v", err),
		}
	}
	if err := p.itContext.SaveToDb(constant.BUCKET_RUNNER_REGISTRATION, req.Name, registrationID); err != nil {
		return nil, &model.ErrorDetail{
			HttpStatus: http.StatusInternalServerError,
			Detail:     fmt.Sprintf("Failed to register runner: %v", err),
		}
	}

	if err := p.itContext.RegisterRunner(req.Name, req.IP); err != nil {
		_ = p.itContext.RemoveFromDb(constant.BUCKET_RUNNER_REGISTRATION, req.Name)
		return nil, &model.ErrorDetail{
			HttpStatus: http.StatusInternalServerError,
			Detail:     fmt.Sprintf("Failed to register runner: %v", err),
		}
	}

	claims := map[string]interface{}{
		"user":                                 req.Name,
		constant.USER_LEVEL_CLAIM_TAG:          constant.USER_LEVEL_RUNNER,
		constant.RUNNER_REGISTRATION_CLAIM_TAG: registrationID,
	}
	token, err := util.CreateJWT(p.runnerJwtSecret, constant.RUNNER_JWT_SUBJECT_TAG, p.runnerJwtExpiresIn, claims)
	if err != nil {
		return nil, &model.ErrorDetail{
			HttpStatus: http.StatusInternalServerError,
			Detail:     fmt.Sprintf("Failed to create JWT: %v", err),
		}
	}

	return &model.ResponseRegisterRunner{
		Message: "Runner registered successfully",
		Token:   token,
	}, nil
}

func (p *Processor) DeleteRunner(name string) (*model.ResponseDeleteRunner, *model.ErrorDetail) {
	if !p.itContext.RunnerExists(name) {
		return nil, &model.ErrorDetail{
			HttpStatus: http.StatusNotFound,
			Detail:     "Runner not found",
		}
	}

	if err := p.itContext.DeleteRunner(name); err != nil {
		return nil, &model.ErrorDetail{
			HttpStatus: http.StatusInternalServerError,
			Detail:     fmt.Sprintf("Failed to delete runner: %v", err),
		}
	}
	// databases from before registration ids have no such bucket
	_ = p.itContext.RemoveFromDb(constant.BUCKET_RUNNER_REGISTRATION, name)

	return &model.ResponseDeleteRunner{
		Message: "Runner deleted successfully",
	}, nil
}

func (p *Processor) GetRunners() (*model.ResponseGetRunners, *model.ErrorDetail) {
	return &model.ResponseGetRunners{
		Message: "Runners retrieved successfully",
		Runners: p.itContext.GetRunners(),
	}, nil
}

// runnerNotRegistered answers a runner whose token is valid but whose name is
// not registered any more, e.g. one deleted on the Runner page that still runs.
func runnerNotRegistered() *model.ErrorDetail {
	return &model.ErrorDetail{
		HttpStatus: http.StatusForbidden,
		Detail:     "Runner is not registered",
	}
}

func (p *Processor) RunnerHeartbeat(req *model.RequestRunnerHeartbeat, runner string) (*model.ResponseRunnerHeartbeat, *model.ErrorDetail) {
	// Check the runner before taking a task: a task taken for a runner that is
	// not registered would stay running with no runner to finish it.
	if !p.itContext.RunnerExists(runner) {
		return nil, runnerNotRegistered()
	}

	task, err := p.itContext.GetFirstPendingTaskAndMoveToOngoing(runner)
	if err != nil {
		return nil, &model.ErrorDetail{
			HttpStatus: http.StatusInternalServerError,
			Detail:     fmt.Sprintf("Failed to get pending task: %v", err),
		}
	}

	if task == nil {
		if err := p.itContext.HeartbeatWithoutTask(runner); err != nil {
			if errors.Is(err, context.ErrRunnerNotFound) {
				return nil, runnerNotRegistered()
			}
			return nil, &model.ErrorDetail{
				HttpStatus: http.StatusInternalServerError,
				Detail:     fmt.Sprintf("Failed to update runner status: %v", err),
			}
		}
		return nil, nil
	}

	p.ProcLog.Infof("Runner %s took task %d", runner, task.ID())

	// The task is already ongoing, so the runner gets it even if it was
	// deleted since the check above; it can still report the task's output.
	if err := p.itContext.HeartbeatWithTask(runner, task.ID()); err != nil {
		p.ProcLog.Warnf("Runner %s took task %d, but its status was not updated: %v", runner, task.ID(), err)
	}

	nfPrList := make([]model.NfPr, len(task.NFPrList()))
	for i, np := range task.NFPrList() {
		nfPrList[i] = model.NfPr{
			NfName: np.NFName(),
			PR:     np.PR(),
		}
	}

	return &model.ResponseRunnerHeartbeat{
		Message:  "Runner heartbeat successful",
		Id:       task.ID(),
		Tests:    task.Tests(),
		NFPrList: nfPrList,
	}, nil
}

// TtestOutput stores a runner's output for a task. It returns canceled=true
// when the task is not running on the controller any more (a user canceled
// it, or it was lost when the controller restarted): the output is dropped and
// the runner should stop working on the task. The runner is still set idle
// when it reports the end of the task.
func (p *Processor) TtestOutput(req *model.RequestTestOutput, runner string) (bool, *model.ErrorDetail) {
	canceled := false

	if req.TestName != "" {
		if err := p.itContext.TtestOutputTransfer(req.Id, req.TestName, req.Success, req.Status, &req.Log); err != nil {
			if errors.Is(err, context.ErrInvalidTestName) {
				return false, &model.ErrorDetail{
					HttpStatus: http.StatusBadRequest,
					Detail:     fmt.Sprintf("Failed to transfer test output: %v", err),
				}
			}
			if !errors.Is(err, context.ErrTaskNotOngoing) {
				return false, &model.ErrorDetail{
					HttpStatus: http.StatusInternalServerError,
					Detail:     fmt.Sprintf("Failed to transfer test output: %v", err),
				}
			}
			canceled = true
		}
	}

	if !*req.EndFlag {
		return canceled, nil
	}

	if !canceled {
		if err := p.itContext.TtestOutputEnd(req.Id); err != nil {
			if !errors.Is(err, context.ErrTaskNotOngoing) {
				return false, &model.ErrorDetail{
					HttpStatus: http.StatusInternalServerError,
					Detail:     fmt.Sprintf("Failed to end test output: %v", err),
				}
			}
			canceled = true
		}
	}

	if err := p.itContext.HeartbeatWithoutTask(runner); err != nil {
		// a runner deleted while it ran the task has no status to update
		if errors.Is(err, context.ErrRunnerNotFound) {
			return canceled, nil
		}
		return canceled, &model.ErrorDetail{
			HttpStatus: http.StatusInternalServerError,
			Detail:     fmt.Sprintf("Failed to update runner status: %v", err),
		}
	}

	return canceled, nil
}
